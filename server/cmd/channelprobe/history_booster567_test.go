package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestHistoryBoosters567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires CN history shop and permanent scripts")
	}
	testItemLifetimeMode(t, true)
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	if err != nil {
		t.Fatal(err)
	}
	eq, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	products, err := catalog.LoadHistoryShop567(filepath.Join(dir, "history-shop-56715.json"), tickets)
	if err != nil {
		t.Fatal(err)
	}
	h, err := loadHistoryBoosters567(products, tickets, eq)
	if err != nil {
		t.Fatal(err)
	}
	if len(h) != 121 || len(h.choices()) != 66 || !slices.Contains(h.choices(), uint32(490038767)) {
		t.Fatal("incomplete history projection", len(h), len(h.choices()))
	}
	ctx := t.Context()
	var draws, creatures, artifacts, avatars int
	for id, b := range h {
		func() {
			store, e := characters.Open(":memory:")
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			if e = store.OpenGameplay(ctx); e != nil {
				t.Fatal(e)
			}
			job := map[string]byte{"[gunner]": 2, "[mage]": 3, "[at gunner]": 5}[b.Jobs[0]]
			role, e := store.Create(ctx, "History", job, make([]byte, 12))
			if e != nil {
				t.Fatal(id, e)
			}
			box, e := store.GrantBagItem(ctx, role.ID, "box", id, 1, 0, "[booster]")
			if e != nil {
				t.Fatal(id, e)
			}
			if b.NoRaid {
				if _, _, e = h.open(store, role, box.Slot, id, 1, true); e == nil {
					t.Fatal(id, "allowed raid")
				}
			}
			if job != 0 {
				wrong := role
				wrong.Profession = 0
				if _, _, e = h.open(store, wrong, box.Slot, id, 1, false); e == nil {
					t.Fatal(id, "wrong job allowed")
				}
			}
			used, got, e := h.open(store, role, box.Slot, id, 1, false)
			if e != nil || used.Quantity != 0 || len(got) != len(b.Pools) {
				t.Fatal(id, used, got, e)
			}
			if _, _, e = h.open(store, role, box.Slot, id, 1, false); e == nil {
				t.Fatal(id, "duplicate use")
			}
			rows, e := store.Items(ctx, role.ID)
			if e != nil {
				t.Fatal(id, e)
			}
			for n, g := range got {
				j := slices.IndexFunc(b.Pools[n], func(r catalog.BoosterEntry) bool {
					return r.Template == g.Template && r.Count == g.Count && r.Weight > 0
				})
				if j < 0 {
					t.Fatal(id, "unlisted grant", g)
				}
				r := b.rewards[b.Pools[n][j]]
				index := slices.IndexFunc(rows, func(row characters.Item) bool { return row.Template == g.Template && row.Slot == g.Slot })
				if index < 0 {
					t.Fatal(id, "missing reward", g)
				}
				row := rows[index]
				switch {
				case r.CreatureKind == "[creature]":
					creatures++
					if row.Space != characters.CreatureSpace || row.Slot >= 320 {
						t.Fatal("pet misplaced", row)
					}
				case r.CreatureKind != "":
					artifacts++
					if row.Space != characters.CreatureSpace || row.Slot < 320 {
						t.Fatal("artifact misplaced", row)
					}
				case r.Avatar:
					avatars++
					if row.Space == 0 {
						t.Fatal("aura in equipment bag", row)
					}
				}
				draws++
			}
			if b.CheckOwned {
				again, e := store.GrantBagItem(ctx, role.ID, "again", id, 1, 0, "[booster]")
				if e != nil {
					t.Fatal(e)
				}
				if _, _, e = h.open(store, role, again.Slot, id, 1, false); e == nil {
					t.Fatal(id, "duplicated unique reward")
				}
				rows, e = store.Items(ctx, role.ID)
				if e != nil || !slices.ContainsFunc(rows, func(r characters.Item) bool { return r.Template == id && r.Quantity == 1 }) {
					t.Fatal(id, "refusal consumed box", e)
				}
			}
		}()
	}
	t.Logf("%d ordinary boxes / %d draws, %d pets, %d artifacts, %d auras", len(h), draws, creatures, artifacts, avatars)
	if draws != 175 || creatures != 44 || artifacts != 60 || avatars != 30 {
		t.Fatal("historical reward routing changed")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	store, role, slot := ceraPackageBuyer(t, 490718670)
	_, got, err := openCeraPackage(store, db, role, slot, 490718670, tickets.StackableDef)
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	for i, g := range got {
		if g.Template != 490718671+uint32(i) || g.Count != 1 {
			t.Fatal(g)
		}
	}
}

func TestHistoryBooster567BatchRollback(t *testing.T) {
	ctx := t.Context()
	store, err := characters.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := store.Create(ctx, "Atomic", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	const id = uint32(490038568)
	box, err := store.GrantBagItem(ctx, role.ID, "box", id, 2, 2, "[booster]")
	if err != nil {
		t.Fatal(err)
	}
	draw := catalog.BoosterEntry{Template: 400991206, Weight: 1000, Count: 1}
	pet := characters.BoosterReward{Template: draw.Template, Count: 1, CreatureKind: "[creature]", CheckAlreadyOwn: true}
	h := historyBoosters567{id: {
		HistoryBooster567: catalog.HistoryBooster567{Jobs: []string{"[all]"}, Pools: [][]catalog.BoosterEntry{{draw}}},
		rewards:           map[catalog.BoosterEntry]characters.BoosterReward{draw: pet},
	}}
	// The second draw sees the first one inside the same transaction.
	// Failing it must restore both boxes and remove the first pet.
	if _, _, err = h.open(store, role, box.Slot, id, 2, false); err == nil {
		t.Fatal("allowed a duplicate owned reward")
	}
	rows, err := store.Items(ctx, role.ID)
	if err != nil || len(rows) != 1 || rows[0].Template != id || rows[0].Quantity != 2 {
		t.Fatal("failed batch was not rolled back", rows, err)
	}
	pet.CheckAlreadyOwn = false
	h[id].rewards[draw] = pet
	_, got, err := h.open(store, role, box.Slot, id, 2, false)
	if err != nil || len(got) != 2 || got[0].Slot == got[1].Slot {
		t.Fatal("independent pet grants", got, err)
	}
}
