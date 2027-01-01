package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Sweep every native model in the installed CN archive. Use the independent
// item index for the expected job list. All writes go to a scratch save.
func TestArtifactAvatar567AllSets(t *testing.T) {
	itemsPath, cache := os.Getenv("DNF_TEST_ITEMS"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if itemsPath == "" || cache == "" {
		t.Skip("requires CN catalogs")
	}
	// An optional read-only export from the client may omit catalog metadata.
	a, err := pvf.OpenInspectionCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	gear, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	cloneScript, err := catalog.ResolveScript(a, "stackable/cash/chn_490720304.stk")
	if err != nil {
		t.Fatal(err)
	}
	cloneGroups, err := catalog.InspectBoxChoices(cloneScript)
	if err != nil || len(cloneGroups) != 18 {
		t.Fatal("clone outfit selector", len(cloneGroups), err)
	}
	var cloneModels [18][8]uint32
	for _, group := range cloneGroups {
		if int(group.Category) >= len(cloneModels) {
			t.Fatal("clone job", group.Category)
		}
		for _, row := range group.Rows {
			def, ok := gear.Item(uint32(row[0]))
			if !ok {
				t.Fatal("missing clone definition", row[0])
			}
			part, ok := avatarPartKinds[def.Kind]
			if !ok || part >= 8 {
				t.Fatal("clone part", def.Kind)
			}
			cloneModels[group.Category][part] = def.ID
		}
	}
	jobsRaw, err := a.Tokens("list/character.lst")
	if err != nil {
		t.Fatal(err)
	}
	jobs, err := catalog.ParseIndex(jobsRaw)
	if err != nil {
		t.Fatal(err)
	}
	// The client export contains the job index but only the avatar .equ
	// records. Read the job tags for these paths from the server catalog.
	jobDefs := a
	if dir := os.Getenv("DNF_TEST_CATALOG_DIR"); dir != "" {
		source := os.Getenv("DNF_TEST_SCRIPT_CACHE")
		if source == "" {
			source = filepath.Join(dir, "scripts.db")
		}
		jobDefs, err = pvf.OpenInspectionCache(source)
		if err != nil {
			t.Fatal(err)
		}
		defer jobDefs.Close()
	}
	jobIDs := map[string]byte{}
	for _, j := range jobs {
		tokens, e := jobDefs.Tokens(j.Path)
		if e != nil {
			t.Fatal(e)
		}
		for i, k := range tokens {
			if k.Type == 3 && k.Text == "[job]" {
				jobIDs[tokens[i+1].Text] = byte(j.ID)
				break
			}
		}
	}
	index, err := sql.Open("sqlite", "file:"+filepath.ToSlash(itemsPath)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	rows, err := index.Query("select id,type,jobs,name from item where rarity=3 and type like '% avatar]' order by id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	type outfit struct {
		parts      [8]uint32
		jobs, name string
	}
	sets := map[byte]*outfit{}
	for rows.Next() {
		var id uint32
		var kind, jobs, name string
		if err := rows.Scan(&id, &kind, &jobs, &name); err != nil {
			t.Fatal(err)
		}
		part, ok := avatarPartKinds[kind]
		if !ok || part >= 8 {
			continue
		}
		def, ok := gear.Item(id)
		if !ok {
			continue
		}
		for i, tag := range def.Source.Cells {
			if tag.Type != 3 || tag.Text != "[unique avatar type]" {
				continue
			}
			model := byte(def.Source.Cells[i+1].Value)
			if sets[model] == nil {
				sets[model] = &outfit{jobs: jobs}
			}
			o := sets[model]
			if o.parts[part] != 0 || o.jobs != jobs {
				t.Fatalf("inconsistent model %d slot %d id %d", model, part, id)
			}
			o.parts[part] = id
			if part == 3 {
				o.name = name
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if len(sets) != 61 || len(jobIDs) != 18 {
		t.Fatal("unexpected data revision", len(sets), len(jobIDs))
	}
	tmp := filepath.Join(t.TempDir(), "outfits.sqlite")
	store, err := characters.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	if err = store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	actors := map[byte]characters.Role{}
	for job := byte(0); job < 18; job++ {
		r, e := store.Create(ctx, fmt.Sprintf("Set%02d", job), job, make([]byte, 10))
		if e != nil {
			t.Fatal(e)
		}
		r.Level = 115
		actors[job] = r
	}
	// The test connection hook uses a different journal mode. Populate
	// the private bag fixture before reopening the gameplay store.
	if err = store.Close(); err != nil {
		t.Fatal(err)
	}
	scratch, err := sql.Open("sqlite", tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer scratch.Close()
	tx, err := scratch.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	bags := map[byte]uint16{}
	for n := 0; n < len(sets); n++ {
		o := sets[byte(n)]
		if o == nil || o.name == "" {
			t.Fatal("missing model", n)
		}
		for _, job := range strings.Split(o.jobs, ",") {
			j, ok := jobIDs[job]
			if !ok {
				t.Fatal(job)
			}
			for _, id := range o.parts {
				if id == 0 {
					t.Fatal("missing slot", n)
				}
				if _, err = tx.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,1,?,?,0,?)", actors[j].ID, bags[j], id, fmt.Sprintf("job-%d-item-%d", j, id)); err != nil {
					t.Fatal(err)
				}
				bags[j]++
			}
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = scratch.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = characters.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	clear(bags)
	checks := 0
	for n := 0; n < len(sets); n++ {
		model := byte(n)
		o := sets[model]
		if o == nil || o.name == "" {
			t.Fatal("missing model", model)
		}
		for _, j := range strings.Split(o.jobs, ",") {
			job, ok := jobIDs[j]
			if !ok {
				t.Fatal("unknown profession", j)
			}
			r := actors[job]
			for slot, id := range o.parts {
				if _, err = store.SwapEquipmentSlots(ctx, r.ID, 1, bags[job], 3, uint16(slot), id, 0); err != nil {
					t.Fatal(err)
				}
				bags[job]++
			}
			items, e := store.Items(ctx, r.ID)
			if e != nil {
				t.Fatal(e)
			}
			var s artifactSession567
			s.syncOutfit(gear, r, items)
			if s.form != 1 || s.outfit.role != r.ID || s.outfit.kind != model {
				t.Fatalf("set %d %s job %d unavailable %+v", n, o.name, job, s)
			}
			// Make a private snapshot consisting of actual clone templates
			// and independently owned, real artifact source instances.
			cloned := append([]characters.Item(nil), items...)
			for i, it := range cloned {
				if it.Space != 3 || it.Slot >= 8 {
					continue
				}
				look := it
				look.Space = 1
				look.Slot = uint16(500 + it.Slot)
				cloned = append(cloned, look)
				it.ID += 10000000
				it.Template = cloneModels[job][it.Slot]
				it.AvatarLook = &characters.AvatarLook{Instance: look.ID, Template: look.Template, Slot: look.Slot}
				cloned[i] = it
			}
			var cs artifactSession567
			cs.syncOutfit(gear, r, cloned)
			if cs.form != 1 || cs.outfit.kind != model || cs.outfit.role != r.ID {
				t.Fatal("owned clone artifact set rejected", model, job)
			}
			// Replace only town visual row data; authentic clone item remains
			// in the ordinary dungeon row and original snapshot.
			base, err := gamewire.UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, cloned)
			if err != nil {
				t.Fatal(err)
			}
			town, err := cs.project(base, true)
			if err != nil {
				t.Fatal(err)
			}
			dungeon, err := cs.project(base, false)
			if err != nil {
				t.Fatal(err)
			}
			count := 195 + int(binary.LittleEndian.Uint32(base[185:189]))
			for slot := 0; slot < 8; slot++ {
				pos := count + 1 + 35*slot
				if binary.LittleEndian.Uint32(town[pos+1:]) != o.parts[slot] || binary.LittleEndian.Uint32(town[pos+22:]) != o.parts[slot] || binary.LittleEndian.Uint32(dungeon[pos+1:]) != cloneModels[job][slot] || binary.LittleEndian.Uint32(dungeon[pos+22:]) != o.parts[slot] {
					t.Fatalf("town clone visual or dungeon identity incorrect model %d job %d slot %d town=%d/%d dungeon=%d/%d want %d/%d", model, job, slot, binary.LittleEndian.Uint32(town[pos+1:]), binary.LittleEndian.Uint32(town[pos+22:]), binary.LittleEndian.Uint32(dungeon[pos+1:]), binary.LittleEndian.Uint32(dungeon[pos+22:]), o.parts[slot], cloneModels[job][slot])
				}
			}
			// Missing/forged actual source must never enable a native model.
			var invalid []characters.Item
			for _, it := range cloned {
				if it.ID != cs.outfit.lookInstances[3] {
					invalid = append(invalid, it)
				}
			}
			if equippedArtifact567(gear, r, invalid).role != 0 {
				t.Fatal("missing owned source accepted")
			}

			for i := range items {
				if items[i].Space != 3 || items[i].Slot >= 8 {
					continue
				}
				temp := items[i]
				items[i].Space = 1
				if equippedArtifact567(gear, r, items).role != 0 {
					t.Fatal("unworn part counted", n, i)
				}
				items[i] = temp
				items[i].Template = sets[byte((n+1)%len(sets))].parts[temp.Slot]
				if equippedArtifact567(gear, r, items).role != 0 {
					t.Fatal("mixed outfit counted", n, i)
				}
				items[i] = temp
			}
			for seq, form := range []byte{2, 3, 1} {
				request := make([]byte, 16)
				request[4] = form
				var count int
				send := func(k byte, id uint16, p []byte) error {
					count++
					if count == 1 && k == 0 && id == 2 {
						basic, e := s.project(p)
						if e != nil {
							t.Fatal(e)
						}
						b, e := gamewire.ActorBasic567(basic)
						if e != nil || b[138] != form || b[139] != model || int64(binary.LittleEndian.Uint16(b[187:])) != r.ID {
							t.Fatalf("wrong appearance %d/%d/%d", n, form, r.ID)
						}
						return nil
					}
					if count != 2 || k != 1 || id != 1787 || !bytes.Equal(p, gamewire.ArtifactAvatarAck567(true)) {
						t.Fatalf("model %d form %d reply %d/%d", model, form, k, id)
					}
					return nil
				}
				if !s.handle(store, gear, r, request, uint16(seq), true, send, func(map[string]any) {}) || count != 2 {
					t.Fatal("no appearance", n, form)
				}
			}
			checks++
			t.Logf("model=%d job=%d coat=%s", model, job, o.name)
		}
	}
	if len(actors) != 18 || checks != 69 {
		t.Fatal(len(actors), checks)
	}
	t.Logf("models=%d professions=%d sets-by-job=%d actions=%d", len(sets), len(actors), checks, checks*3)
}
