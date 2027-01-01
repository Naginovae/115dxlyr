package tutorial

import (
	"bytes"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestPartyCohortSharedRoomAndDeath(t *testing.T) {
	d := catalog.Dungeon{ID: 500, MinimumLevel: 30, ClearMap: 12, Start: [2]byte{0, 0}, Boss: [2]byte{1, 0}, NoFatigue: true, Rooms: []catalog.Room{{ID: 11, Monsters: []catalog.Monster{{Template: 2, Level: 30}}}, {ID: 12, X: 1, Monsters: []catalog.Monster{{Template: 3, Level: 30, Rank: 3}}}}}
	b := make([]byte, 32)
	binary.LittleEndian.PutUint32(b, d.ID)
	b[9], b[10] = 255, 255
	a, peer := PartyMember{1, 11, 115}, PartyMember{2, 12, 115}
	alien := PartyMember{2, 99, 115}
	c, e := NewPartyCohort("run", d, a, []PartyMember{a, peer}, 11, b)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	charge := func() error { n++; return nil }
	if _, e = c.Start(a, func() error { return fmt.Errorf("no tickets") }); e == nil || c.Snapshot().Started {
		t.Fatal("partial start")
	}
	p, e := c.Start(a, charge)
	if e != nil {
		t.Fatal(e)
	}
	q, e := c.Start(a, charge)
	if e != nil || n != 1 || !bytes.Equal(p[1].Body, q[1].Body) {
		t.Fatal("duplicate charge")
	}
	if c.Loaded(alien, 1) == nil || c.Loaded(a, 1) != nil {
		t.Fatal("owner")
	}
	if _, _, e = c.Retire(a, 1, 4096); e == nil {
		t.Fatal("one connected load cannot advance")
	}
	if e = c.Loaded(peer, 1); e != nil {
		t.Fatal(e)
	}
	if first, _, e := c.Retire(a, 1, 4096); e != nil || !first {
		t.Fatal(first, e)
	}
	if first, _, e := c.Retire(peer, 1, 4096); e != nil || first {
		t.Fatal("duplicate death", e)
	}
	if _, e = c.Move(peer, 1, [2]byte{1, 0}, 12); e == nil {
		t.Fatal("nonleader move")
	}
	if _, e = c.Move(a, 1, [2]byte{1, 0}, 12); e != nil {
		t.Fatal(e)
	}
	if c.Loaded(peer, 1) == nil || c.Loaded(peer, 2) != nil || c.Loaded(a, 2) != nil {
		t.Fatal("epoch barrier")
	}
	if e = c.PlayerDeath(peer, 2); e != nil {
		t.Fatal(e)
	}
	if _, _, e = c.Retire(peer, 2, 4096); e == nil {
		t.Fatal("dead player kill")
	}
	if c.PlayerRevive(peer, 2, func() error { return fmt.Errorf("no coin") }) == nil || c.Snapshot().Alive != 1 {
		t.Fatal("revive rollback")
	}
	if e = c.PlayerRevive(peer, 2, func() error { return nil }); e != nil {
		t.Fatal(e)
	}
	if first, clear, e := c.Retire(peer, 2, 4096); e != nil || !first || !clear {
		t.Fatal(first, clear, e)
	}
	if _, e = c.Retry(peer, "new", 22, b); e == nil {
		t.Fatal("nonleader retry")
	}
	c2, e := c.Retry(a, "new", 22, b)
	if e != nil || c2.Snapshot().Started {
		t.Fatal(e)
	}
	c2.Disconnect(peer)
	if _, e = c2.Start(a, charge); e == nil {
		t.Fatal("disconnected member entry")
	}
}
