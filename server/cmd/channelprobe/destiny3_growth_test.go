package main

import (
	"encoding/binary"
	"testing"
	"time"

	"dnflocal/internal/gamewire"
)

func TestDestiny3Build567(t *testing.T) {
	at := time.Date(2026, 12, 30, 5, 0, 0, 0, time.UTC)
	r := destiny3Trial567(t, at)
	for i, b := range r.rules.rewards.Blessing {
		if b.MaxRank != [8]uint32{5, 2, 3, 5, 5, 5, 5, 3}[i] || b.Cost != [8]uint32{1000, 6000, 2800, 1800, 1400, 1400, 1000, 3200}[i] {
			t.Fatal(i, b)
		}
	}
	total := clearDestiny3Board(t, r, at, 0)
	total += clearDestiny3Board(t, r, at, 1)
	var status, ack []byte
	var op uint16
	log := func(map[string]any) {}
	send := func(kind byte, id uint16, b []byte) error {
		if kind == 0 && id == 2047 && len(b) == 278 && status == nil {
			status = b
			return nil
		}
		if kind == 1 && id == op && status != nil && ack == nil {
			ack = b
			return nil
		}
		t.Fatalf("unexpected packet %d/%d", kind, id)
		return nil
	}
	change := func(cmd uint16, b []byte, town, success bool) {
		t.Helper()
		op, status, ack = cmd, nil, nil
		ok := r.rules.changeGrowth(r.scene.Store, r.scene.Role, at, op, b, town, send, log)
		if !ok || status == nil || ack == nil || (ack[0] == 1) != success {
			t.Fatalf("unexpected change reply %d %x, success=%v", cmd, ack, success)
		}
	}
	if !r.rules.syncGrowth(r.scene.Store, r.scene.Role, at, send, log) {
		t.Fatal("no snapshot")
	}
	read, put := binary.LittleEndian.Uint32, binary.LittleEndian.PutUint32
	if read(status[1:]) != total || read(status[270:]) != total || read(status[182:]) != 0 {
		t.Fatal("wrong balances or extra relic", status)
	}
	effect := r.rules.rewards.Relics[read(status[174:])]
	if effect == 0 || read(status[178:]) == 0 {
		t.Fatal("two verified boss clears did not grant two items")
	}
	body := make([]byte, 16)
	put(body, effect)
	put(body[4:], 1)
	change(1896, body, false, false)
	change(1896, body, true, true)
	if read(status[146:]) != effect || len(ack) != 1 {
		t.Fatal("wrong equipped id or slot", ack)
	}
	ranks := append([]byte(nil), status[17:81]...)
	for i := 0; i < 8; i++ {
		if read(ranks[i*8:]) != uint32(i+1) {
			t.Fatal("missing blessing key", i)
		}
	}
	put(ranks[4:], 1)
	change(2504, ranks, true, true)
	if read(status[21:]) != 1 || read(status[1:]) != total || len(ack) != 5 {
		t.Fatal("rank purchase charged twice or missing rank")
	}
	change(2504, ranks, true, true) // absolute ranks, never increment on retries
	put(ranks[8:], 1)
	change(2504, ranks, true, false)
	change(2504, ranks[:16], true, false)
	if read(status[21:]) != 1 || read(status[146:]) != effect {
		t.Fatal("invalid request changed saved build")
	}
	put(body, gamewire.DestinyEvent)
	put(body[4:], 3)
	change(681, body, true, true)
	if read(status[21:]) != 0 || read(status[146:]) != effect || read(status[1:]) != total {
		t.Fatal("bad reset")
	}
	put(body[4:], 9)
	if gamewire.IsDestiny3Change(681, body) {
		t.Fatal("unrelated actions intercepted")
	}
}
