package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"testing"
)

func TestBlackfangCurrentPVF567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("actual PVF cache required")
	}
	ar, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer ar.Close()
	a := openArmoryTestCatalog(t)
	tickets, e := catalog.ImportUpgradeTicketCatalog(ar)
	if e != nil {
		t.Fatal(e)
	}
	c, e := loadBlackfang567()
	if e != nil {
		t.Fatal(e)
	}
	rec := c.Tickets[10402871].Recipes[100301826]
	if rec.Output != 100301875 || rec.Costs[0] != 12000000 || rec.Costs[10361516] != 1 || rec.Costs[10401346] != 4000 {
		t.Fatal(rec)
	}
	n := 0
	for ticket, tbl := range c.Tickets {
		if _, ok := tickets.StackableDef(ticket); !ok {
			t.Fatal("ticket not in cache", ticket)
		}
		for src, rec := range tbl.Recipes {
			if !a.ordinary[src] || a.ordinary[rec.Output] || !a.holy[rec.Output] || a.baseSet[rec.Output] != 0 {
				t.Fatal("invalid actual recipe", ticket, src)
			}
			n++
		}
	}
	if n != 144 {
		t.Fatal(n)
	}
	s, r := soloStore(t)
	ctx := t.Context()
	it, e := s.Collect(ctx, r.ID, "target", 100301826, 37)
	if e != nil {
		t.Fatal(e)
	}
	td, _ := tickets.StackableDef(10402871)
	lo, hi, ok := characters.StackableSlotRange(td.Kind)
	if !ok {
		t.Fatal(td.Kind)
	}
	rows, e := s.CollectStackableCount(ctx, r.ID, "ticket", 10402871, 2, 9999, [2]uint16{lo, hi})
	if e != nil || len(rows) != 1 {
		t.Fatal(rows, e)
	}
	slot := rows[0].Slot
	b := make([]byte, 24)
	binary.LittleEndian.PutUint16(b, slot)
	binary.LittleEndian.PutUint32(b[2:], 10402871)
	binary.LittleEndian.PutUint16(b[6:], it.Slot)
	binary.LittleEndian.PutUint32(b[8:], it.Template)
	if _, e = s.CollectGold(ctx, r.ID, "gold", 12000000); e != nil {
		t.Fatal(e)
	}
	if _, e = c.apply(ctx, s, r, "short", b, a, tickets, false); e == nil {
		t.Fatal("shortage charged")
	}
	for _, id := range []uint32{10361516, 10401346} {
		if _, e = s.CollectStackableCount(ctx, r.ID, fmt.Sprintf("material:%d", id), id, rec.Costs[id], 9999, [2]uint16{121, 184}); e != nil {
			t.Fatal(e)
		}
	}
	if out, e := c.apply(ctx, s, r, "success", b, a, tickets, false); e != nil || out.After != 100301875 || len(out.Response) != 8 {
		t.Fatal(out, e)
	}
	if out, e := c.apply(ctx, s, r, "success", b, a, tickets, false); e != nil || !out.Replayed {
		t.Fatal(out, e)
	}
	if _, e := c.apply(ctx, s, r, "duplicate-new", b, a, tickets, false); e == nil {
		t.Fatal("stale duplicate charged")
	}
	if gold, e := s.Gold(ctx, r.ID); e != nil || gold != 0 {
		t.Fatal(gold, e)
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, x := range items {
		if x.ID == it.ID {
			if x.Template != 100301875 || x.Durability != 37 {
				t.Fatal(x)
			}
		} else if x.Template == 10402871 {
			if x.Quantity != 1 || x.Slot != slot {
				t.Fatal(x)
			}
		} else {
			t.Fatal("unexpected remaining material", x.Template)
		}
	}
}
