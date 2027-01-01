package main

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacySkillPageAuditCN(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	src := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if dir == "" || src == "" {
		t.Skip("catalog and migration checkpoint needed")
	}
	ck := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const sha = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), sha)
	ck(e)
	c, e = c.WithSkillRules567()
	ck(e)
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), sha)
	ck(e)
	h, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), sha)
	ck(e)
	path := filepath.Join(t.TempDir(), "skill-audit.sqlite")
	in, e := os.Open(src)
	ck(e)
	out, e := os.Create(path)
	ck(e)
	_, e = io.Copy(out, in)
	ck(e)
	ck(in.Close())
	ck(out.Close())
	raw, e := sql.Open("sqlite", path)
	ck(e)
	rs, e := raw.Query("SELECT character_id,state FROM legacy_character_skill_state")
	ck(e)
	old := map[int64][2]struct{ Skills []gamewire.Skill }{}
	for rs.Next() {
		var id int64
		var body string
		ck(rs.Scan(&id, &body))
		var pp [2]struct{ Skills []gamewire.Skill }
		ck(json.Unmarshal([]byte(body), &pp))
		old[id] = pp
	}
	ck(rs.Err())
	ck(rs.Close())
	ck(raw.Close())
	db, e := characters.Open(path)
	ck(e)
	defer db.Close()
	db.EnableSkillEnhancement567()
	archive, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	ck(err)
	defer archive.Close()
	rules, err := catalog.ImportShopContracts(archive)
	ck(err)
	if rules.SkillLevels != 5 {
		t.Fatal("unexpected native skillmaster bonus", rules.SkillLevels)
	}
	ck(db.OpenShopContracts(t.Context(), rules))
	active, err := db.ShopContracts(t.Context(), 1)
	ck(err)
	found := false
	for _, contract := range active {
		if contract.Type == catalog.ContractSkill {
			found = true
		}
	}
	if !found {
		t.Fatal("original contract not effective")
	}
	imported, err := migrateLegacySkillLayoutsCN(db, c, g, h)
	ck(err)
	t.Logf("imported %d original positions", imported)
	if imported != 280 {
		t.Fatalf("unexpected migrated positions: %d", imported)
	}
	imported, err = migrateLegacySkillLayoutsCN(db, c, g, h)
	ck(err)
	if imported != 0 {
		t.Fatal("position replay", imported)
	}

	roles, e := db.List(t.Context())
	ck(e)
	var total, missing, rank, slot, extra int
	type diff struct {
		Role             int64
		Page             int
		ID               uint16
		Old, New         byte
		OldSlot, NewSlot uint16
		Kind             string
	}
	var differences []diff
	for _, r := range roles {
		trees, _, e := loadRoleSkillTrees(db, r, c, g, h)
		if e != nil {
			t.Fatalf("role %d: %v", r.ID, e)
		}
		if pp, ok := old[r.ID]; ok {
			for i, page := range pp {
				prev := map[uint16]gamewire.Skill{}
				now := map[uint16]gamewire.Skill{}
				for _, s := range page.Skills {
					prev[s.ID] = s
				}
				for _, s := range trees[i] {
					now[s.ID] = s
				}
				for id, s := range prev {
					total++
					n, ok := now[id]
					if !ok {
						missing++
						differences = append(differences, diff{r.ID, i, id, s.Level, 0, s.Slot, 0, "missing"})
						continue
					}
					if s.Level != n.Level {
						rank++
						differences = append(differences, diff{r.ID, i, id, s.Level, n.Level, s.Slot, n.Slot, "rank"})
					}
					if s.Slot != n.Slot {
						slot++
						differences = append(differences, diff{r.ID, i, id, s.Level, n.Level, s.Slot, n.Slot, "slot"})
					}
				}
				for id, s := range now {
					if _, ok := prev[id]; !ok {
						extra++
						differences = append(differences, diff{r.ID, i, id, 0, s.Level, 0, s.Slot, "extra"})
					}
				}
			}
		}
	}
	t.Logf("roles=%d oldRows=%d missing=%d rank=%d slot=%d extra=%d", len(roles), total, missing, rank, slot, extra)
	if len(roles) != 71 || missing != 6 || rank != 4 || slot != 3 || extra != 3 {
		t.Fatalf("unexpected remaining skill migration differences")
	}

	if dest := os.Getenv("DNF_TEST_SKILL_AUDIT_OUT"); dest != "" {
		body, e := json.MarshalIndent(differences, "", "  ")
		ck(e)
		ck(os.WriteFile(dest, body, 0600))
	}
}
