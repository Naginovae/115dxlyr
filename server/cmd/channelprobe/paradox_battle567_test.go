package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParadoxBattle567ActualPrizes(t *testing.T) {
	d := os.Getenv("DNF_TEST_567_BASE")
	if d == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(filepath.Join(d, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	cat, e := catalog.LoadParadoxBattles567(a.Snapshot().Checksum)
	if e != nil {
		t.Fatal(e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	lookup, e := catalog.ParadoxRewardLookup567(tickets)
	if e != nil {
		t.Fatal(e)
	}
	dg, it, e := catalog.ValidateParadoxBattleSources567(a, cat, lookup)
	if e != nil || dg != 36 || it != 55 {
		t.Fatal(dg, it, e)
	}
	n := 0
	for r := byte(0); r < 50; r++ {
		for p := byte(0); p < 5; p++ {
			for a := byte(0); a < 5; a++ {
				for c := byte(0); c < 7; c++ {
					ty, _ := cat.Board.Node(r, p, a, c)
					pr, e := cat.Plan(r, p, a, c)
					if ty != 0 {
						if e != nil || pr.Dungeon == 0 {
							t.Fatal("missing actual prize")
						}
						n++
					} else if e == nil {
						t.Fatal("empty node can battle")
					}
				}
			}
		}
	}
	if n != 6565 {
		t.Fatal(n)
	}
	// Exercise real item definition on ephemeral DB; synthetic clear is a
	// unit-test invocation only, not evidence of a client gameplay clear.
	st, e := characters.Open(filepath.Join(t.TempDir(), "battle.sqlite"), characters.Policy{InitialFatigue: 156, InitialVaultSlots: 264})
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	ctx := context.Background()
	if e = st.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	role, e := st.Create(ctx, "ParadoxActual", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	// Advance via the source-backed XP API to level 115 on isolated data.
	if _, _, e = st.AddExperience(ctx, role.ID, "fixture-level", 1, func(uint64) byte { return 115 }); e != nil {
		t.Fatal(e)
	}
	if _, e = st.ParadoxBoard567(ctx, role.ID, cat.Board, nil, time.Now(), nil); e != nil {
		t.Fatal(e)
	}
	paid, e := st.AdmitParadoxBattle567(ctx, role.ID, cat, 0, 3, func(p catalog.ParadoxPrize567) error { return nil })
	if e != nil {
		t.Fatal(e)
	}
	settled, e := st.SettleParadoxBattle567(ctx, role.ID, cat, paid.Token, true, true, 100005015, time.Now(), lookup)
	if e != nil || settled.Battle.Prize.Item != 10417853 || settled.Battle.Prize.Quantity != 1 {
		t.Fatal(settled, e)
	}
	items, e := st.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	found := false
	for _, it := range items {
		if it.Template == 10417853 && it.Quantity == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("actual reward not present")
	}

}
