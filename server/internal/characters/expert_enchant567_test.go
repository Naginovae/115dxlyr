package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/json"
	"os"
	"testing"
)

func TestExpertEnchant567Transaction(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires actual CN cards")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	eq, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := catalog.ImportOrdinaryEnchant(a, eq)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, r := openVaultStore(t, 8)
	if err = s.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE characters SET level=115 WHERE id=?`, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(expertStateTable); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(catalog.ExpertInitial{Type: 1, Level: 1, Endurance: 300, Skills: []catalog.Skill{{ID: 191, Level: 1}}})
	if _, err = s.db.Exec(`INSERT INTO expert_job_v121 VALUES(?,?,?,?)`, r.ID, 1, "source", string(b)); err != nil {
		t.Fatal(err)
	}
	// Exact quest training card and supported target from the native PVF.
	item, err := s.Collect(ctx, r.ID, "fixture-target", 18400, 20)
	if err != nil {
		t.Fatal(err)
	}
	card, err := s.GrantBagItem(ctx, r.ID, "fixture-card", 3619, 1, 100, "[material expert job]")
	if err != nil {
		t.Fatal(err)
	}
	req := make([]byte, 16)
	binary.LittleEndian.PutUint16(req, uint16(r.ID))
	binary.LittleEndian.PutUint32(req[2:], 10015129)
	req[6] = 2
	binary.LittleEndian.PutUint16(req[8:], item.Slot)
	binary.LittleEndian.PutUint16(req[11:], card.Slot)
	draw := func(int) int { return 0 }
	if _, err = s.ExpertEnchant567(ctx, r.ID, "missing", req, rules, "[priest]", "source", draw); err == nil {
		t.Fatal("missing materials accepted")
	}
	if _, err = s.GrantBagItem(ctx, r.ID, "fixture-3227", 3227, 5, 100, "[material]"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.GrantBagItem(ctx, r.ID, "fixture-3166", 3166, 20, 100, "[material]"); err != nil {
		t.Fatal(err)
	}
	if err = s.AcceptQuest(ctx, r.ID, 11019, "source", 0); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`UPDATE quests SET status='completed' WHERE character_id=? AND quest_id=11019`, r.ID); err != nil {
		t.Fatal(err)
	}
	if err = s.AcceptQuest(ctx, r.ID, 11009, "source", 1); err != nil {
		t.Fatal(err)
	}
	got, err := s.ExpertEnchant567(ctx, r.ID, "success", req, rules, "[priest]", "source", draw)
	if err != nil || !got.Outcome.Success || got.Outcome.State.Experience != 3 {
		t.Fatal(got, err)
	}
	got, err = s.ExpertEnchant567(ctx, r.ID, "success", req, rules, "[priest]", "source", nil)
	if err != nil || got.Outcome.State.Experience != 3 {
		t.Fatal(got, err)
	}
	var remaining uint32
	if err = s.db.QueryRow(`SELECT remaining FROM quests WHERE character_id=? AND quest_id=11009`, r.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatal(remaining, err)
	}
	items, err := s.Items(ctx, r.ID)
	if err != nil || len(items) != 1 || binary.LittleEndian.Uint32(items[0].State[14:]) != 3619 {
		t.Fatal(items, err)
	}
}
