package main

import (
	"encoding/binary"
	"encoding/hex"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
)

func TestLegionVenusRetryFromCamp(t *testing.T) {
	// Reproduce the second encounter with a paid run and one acquired relic.
	rule := catalog.LegionSolo{Content: 106, Town: 204, RetryLimit: -1,
		Maps: []catalog.Dungeon{{ID: 1}, {ID: 100003922}, {ID: 3}}, Timeouts: []uint32{0, 80, 0}}
	all := map[uint16]catalog.LegionSolo{106: rule}
	role := characters.Role{ID: 2, Level: 115, Fame: 120760}
	town := &world.Session{Role: role, Transient: true, Position: characters.Position{Town: 204, Area: 2}}
	now := time.Now()
	l := legionSession{key: gamewire.RaidKey(2, 0, 0), content: 106, step: legionFighting, inScene: true, paid: true, last: 2,
		view: gamewire.LegionState{Content: 106, Status: 2, Phase: 1, Submode: 1, RelicMask: 2, Stages: []gamewire.LegionStage{
			{Status: 1, Dungeon: 1}, {Index: 1, Dungeon: 100003922}, {Index: 2, Status: 2, Dungeon: 3},
		}},
	}
	var camps, exits, enters int
	ops := legionOps{
		camp: func() []gamewire.RaidPacket { camps++; return michaelaTownPackets(role, town.Position, false) },
		exit: func() []gamewire.RaidPacket { exits++; return nil },
		enter: func(_ catalog.LegionSolo, d catalog.Dungeon, first bool) ([]gamewire.RaidPacket, error) {
			if first || d.ID != 100003922 {
				t.Fatal("charged or switched room during retry")
			}
			enters++
			return nil, nil
		},
	}
	send := func(id uint16, b []byte, reject bool) []gamewire.RaidPacket {
		t.Helper()
		if id != 0 && !l.handles(id) {
			t.Fatalf("missing dispatch C%d", id)
		}
		out, err := l.handle(now, all, role, town, id, b, ops)
		if (err != nil) != reject {
			t.Fatalf("C%d reject=%t err=%v", id, reject, err)
		}
		return out
	}
	ret := make([]byte, 16)
	ret[0], ret[1], ret[2], ret[15] = 1, 2, 1, 1
	send(72, ret, true)
	if l.step != legionFighting || camps != 0 {
		t.Fatal("malformed navigation closed the fight")
	}
	ret[15] = 0
	out := send(72, ret, false)
	var ids []uint16
	for _, p := range out {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []uint16{72, 23, 24, 36, 3, 2655, 12}) {
		t.Fatal("navigation return", ids)
	}
	b := out[5].Body
	u32 := binary.LittleEndian.Uint32
	if u32(b[3:]) != 2 || u32(b[7:]) != 0 || u32(b[11:]) != 1 || u32(b[77:]) != 2 {
		t.Fatal("incorrect camp state")
	}
	if len(send(72, ret, false)) != 1 || camps != 1 || exits != 0 || l.view.Retries != 1 {
		t.Fatal("duplicate return consumed another retry")
	}
	send(2045, legionReq(16, 106, 0), true)
	send(2045, legionReq(16, 106, 2), true)
	send(2062, legionReq(48, 3, 0), true)
	send(2291, legionReq(16, 4, -1), true)
	cross, err := hex.DecodeString("0052f0f505000000000000000000000000c1040000340400006400000064000000000000000000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	out = send(2062, cross, false)
	if len(out) != 2 || out[0].ID != 2045 || out[1].ID != 2062 || len(send(2062, cross, false)) != 1 || enters != 1 || !l.readyAt.Equal(now.Add(80*time.Second)) {
		t.Fatal("crossing did not install the same room exactly once")
	}
	now = l.readyAt
	send(0, nil, false)
	if l.inScene || !l.retryPending || !l.paid || l.view.Retries != 2 || camps != 2 || exits != 0 {
		t.Fatal("timeout discarded paid state")
	}
	send(2045, legionReq(16, 106, 1), false)
	out = send(42, nil, false)
	if len(out) != 7 || out[0].ID != 36 || out[1].ID != 42 || out[5].ID != 2655 || len(send(42, nil, false)) != 1 || camps != 3 || !l.readyAt.IsZero() || !l.enteredAt.IsZero() {
		t.Fatal("direct retreat failed")
	}
	send(2044, legionReq(16, 106, 0), false)
	if l.step != legionLobby || l.paid || l.retryPending || exits != 1 || l.handles(2062) {
		t.Fatal("explicit abandon retained an admission")
	}
	send(2045, legionReq(16, 106, 1), true)
	send(13, nil, false)
	if l.key != 0 || exits != 1 {
		t.Fatal("leave after abandonment closed twice")
	}
}
