package tutorial

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func pickupRequest(key uint32) []byte {
	b := make([]byte, 24)
	binary.LittleEndian.PutUint32(b, key)
	return b
}

func TestPickupOrderGroundOrRecoveryAfterClear(t *testing.T) {
	s := lifeTestSession(t)
	ctx := t.Context()
	item := characters.MailAttachment{Template: 10362429, Kind: "[material]", StackLimit: 100000, Count: 14}
	if err := s.Store.RecordOrderDrops(ctx, s.Role, s.Run, 8192, []characters.MailAttachment{item, item}); err != nil {
		t.Fatal(err)
	}
	const capacity = 32 // unexpanded role
	for i := range capacity {
		if _, err := s.Store.GrantBagItem(ctx, s.Role, fmt.Sprint(i), uint32(9000+i), 1, 1, "[material]"); err != nil {
			t.Fatal(err)
		}
	}
	def := &catalog.Item{ID: item.Template, Kind: item.Kind, Stackable: true, StackLimit: item.StackLimit}
	drop := Drop{Map: s.Room.ID, Template: def.ID, Definition: def, Order: true, Count: item.Count}
	s.Drops = map[uint32]Drop{8192: drop, 8193: drop}
	s.Completed, s.ResultPackets = true, []Packet{{ID: 34}}
	expectPickupRefusal(t, s, pickupRequest(8192), 4)
	if _, err := s.Store.ConsumeStackable(ctx, s.Role, 121, 9000); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		p, err := s.Handle(43, pickupRequest(8192))
		if err != nil || len(p) < 2 || p[0].ID != 39 || p[1].ID != 43 || p[1].Body[0] != 1 || !s.Drops[8192].Collected {
			t.Fatal("retry after freeing slot", p, err)
		}
	}
	if sent, pending, err := s.Store.RecoverOrderDrops(ctx, s.Role, s.Run); err != nil || sent != 1 || pending != 0 {
		t.Fatal("unrecovered drop", sent, pending, err)
	}
	expectPickupRefusal(t, s, pickupRequest(8193), 4)
	items, err := s.Store.Items(ctx, s.Role)
	if err != nil || len(items) != capacity || items[0].Slot != 121 || items[0].Template != item.Template || items[0].Quantity != 2*item.Count {
		t.Fatal("recovery/ground double grant", err)
	}
}

func expectPickupRefusal(t *testing.T, s *Session, request []byte, code byte) {
	t.Helper()
	p, err := s.Handle(43, request)
	if err != nil || len(p) != 1 || p[0].ID != 43 || p[0].Kind != 1 ||
		!bytes.Equal(p[0].Body, []byte{0, code, 0, 0, 0, 0, 0, 0}) {
		t.Fatalf("pickup not released, want refusal %d, got %+v err %v", code, p, err)
	}
}

func TestPickupAfterClearCanRetryAndRepeat(t *testing.T) {
	s := lifeTestSession(t)
	ctx := t.Context()
	s.Gameplay = &catalog.Gameplay{Items: map[uint32]catalog.Item{8001: {ID: 8001, Kind: "[material]", Stackable: true, StackLimit: 5}}}
	s.Drops = map[uint32]Drop{
		8192: {Map: s.Room.ID, Template: 8001, Count: 7},
		8193: {Map: s.Room.ID, Template: 8001},
	}
	s.Completed, s.ResultPackets = true, []Packet{{ID: 34}}
	for i, id := range []uint32{2660296, 2660297, 2683675} {
		ticket, err := s.Store.GrantBagItem(ctx, s.Role, fmt.Sprintf("tier-%d", i), id, 1, 1, "[etc]")
		if err != nil {
			t.Fatal(err)
		}
		if _, level, err := s.Store.UpgradeInventory(ctx, s.Role, ticket.Slot); err != nil || int(level) != i+1 {
			t.Fatal(level, err)
		}
	}
	// All 56 slots are occupied. Even partial merging must roll back.
	if _, err := s.Store.GrantBagItem(ctx, s.Role, "partial", 8001, 3, 5, "[material]"); err != nil {
		t.Fatal(err)
	}
	for i := range 55 {
		if _, err := s.Store.GrantBagItem(ctx, s.Role, fmt.Sprint(i), uint32(9000+i), 1, 1, "[material]"); err != nil {
			t.Fatal(err)
		}
	}
	request := pickupRequest(8192)
	binary.LittleEndian.PutUint32(request[4:], 999999)
	expectPickupRefusal(t, s, request, 4)
	before, err := s.Store.Items(ctx, s.Role)
	if err != nil || len(before) != 56 || before[0].Quantity != 3 || s.Drops[8192].Collected {
		t.Fatal("failed pickup changed the stack or consumed the ground item", err)
	}
	if _, err := s.Store.ConsumeStackable(ctx, s.Role, 122, 9000); err != nil {
		t.Fatal(err)
	}
	p, err := s.Handle(43, request)
	if err != nil || len(p) != 3 || p[0].ID != 43 || p[1].ID != 14 || p[2].ID != 39 ||
		binary.LittleEndian.Uint16(p[1].Body[1:]) != 2 || binary.LittleEndian.Uint16(p[2].Body[16:]) != 121 {
		t.Fatal("failed retry after making space", p, err)
	}
	for i := range 2 {
		row := p[1].Body[3+212*i:]
		if binary.LittleEndian.Uint16(row) != uint16(121+i) || binary.LittleEndian.Uint32(row[6:]) != 5 {
			t.Fatalf("invalid partial row %x", row[:10])
		}
	}
	for range 4 {
		p, err = s.Handle(43, request)
		if err != nil || len(p) != 2 || p[0].ID != 43 || p[1].ID != 39 {
			t.Fatal("replay should only confirm a committed pickup", p, err)
		}
	}
	expectPickupRefusal(t, s, pickupRequest(8193), 4)
	after, err := s.Store.Items(ctx, s.Role)
	if err != nil || len(after) != 56 || after[0].Quantity != 5 || after[1].Quantity != 5 || s.Drops[8193].Collected {
		t.Fatal("duplicate pickup or lost second drop", err)
	}
}

func TestPickupUnknownStaleAndSpecialDefinition(t *testing.T) {
	s := lifeTestSession(t)
	def := &catalog.Item{ID: 18368, Kind: "[weapon]", Durability: 41}
	s.Drops = map[uint32]Drop{8192: {Map: s.Room.ID, Template: def.ID, Definition: def}, 8193: {Map: s.Room.ID + 1, Template: def.ID, Definition: def},
		8194: {Map: s.Room.ID, Template: def.ID + 1, Definition: def}, 8195: {Map: s.Room.ID, Template: def.ID, Definition: def, Count: 2}}
	for _, b := range [][]byte{nil, make([]byte, 12), pickupRequest(0), pickupRequest(8193), pickupRequest(5000)} {
		expectPickupRefusal(t, s, b, 21)
	}
	expectPickupRefusal(t, s, pickupRequest(8194), 4)
	expectPickupRefusal(t, s, pickupRequest(8195), 4)
	request := pickupRequest(8192)
	s.Loaded = false
	expectPickupRefusal(t, s, request, 21)
	s.Loaded = true
	s.Role++
	expectPickupRefusal(t, s, request, 21)
	s.Role--
	for range 2 {
		p, err := s.Handle(43, request)
		if err != nil || p[0].ID != 43 || p[0].Body[0] != 1 {
			t.Fatal(p, err)
		}
	}
	items, err := s.Store.Items(t.Context(), s.Role)
	if err != nil || len(items) != 1 || items[0].Template != def.ID || items[0].Durability != 41 || items[0].Slot != 9 {
		t.Fatal(items, err)
	}
	s.Exit()
	expectPickupRefusal(t, s, request, 21)
}

func TestPickupGoldDeltaOnlyOnce(t *testing.T) {
	s := lifeTestSession(t)
	if err := s.Store.OpenQuests(t.Context()); err != nil {
		t.Fatal(err)
	}
	s.Drops = map[uint32]Drop{8192: {Map: s.Room.ID, Gold: 13}, 8193: {Map: s.Room.ID, Gold: 81}}
	for i, key := range []uint32{8192, 8192, 8192, 8193} {
		if i == 2 {
			// Restoring old scene data must not pay an already committed delta.
			s.Drops[8192] = Drop{Map: s.Room.ID, Gold: 13}
		}
		p, err := s.Handle(43, pickupRequest(key))
		want := 2
		if i == 1 || i == 2 {
			want = 1
		}
		if err != nil || len(p) != want || p[0].ID != 43 || p[0].Body[0] != 1 || want == 2 && p[1].ID != 39 {
			t.Fatal(i, p, err)
		}
	}
	if n, err := s.Store.Gold(t.Context(), s.Role); err != nil || n != 94 {
		t.Fatal(n, err)
	}
}

func TestPickupConsecutiveSceneObjects(t *testing.T) {
	s := lifeTestSession(t)
	def := &catalog.Item{ID: 10362429, Stackable: true, Kind: "[material]", StackLimit: 100000}
	s.Drops = make(map[uint32]Drop)
	const count = 128
	for i := range uint32(count) {
		key := 8192 + i
		s.Drops[key] = Drop{Map: s.Room.ID, Template: def.ID, Definition: def}
		p, err := s.Handle(43, pickupRequest(key))
		if err != nil || len(p) != 3 || p[0].ID != 43 || p[1].ID != 14 || p[2].ID != 39 || binary.LittleEndian.Uint32(p[2].Body) != key || binary.LittleEndian.Uint32(p[1].Body[9:]) != i+1 {
			t.Fatal(i, p, err)
		}
		if i > 0 {
			if p, err = s.Handle(43, pickupRequest(key-1)); err != nil || len(p) != 2 || p[0].ID != 43 || p[1].ID != 39 {
				t.Fatal("stale retry lost acknowledgment", i, p, err)
			}
		}
	}
	if items, err := s.Store.Items(t.Context(), s.Role); err != nil || len(items) != 1 || items[0].Quantity != count {
		t.Fatal(items, err)
	}
}
