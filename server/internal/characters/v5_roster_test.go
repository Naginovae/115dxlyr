package characters_test

import (
	"encoding/binary"
	"fmt"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Exercise the same roster, standing-order and selection interfaces used by
// channelprobe. No client, saved game or external CN data is needed here.
func TestV5RosterExpansion(t *testing.T) {
	ctx := t.Context()
	s, err := characters.Open(filepath.Join(t.TempDir(), "roster.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	le := binary.LittleEndian
	opts := make([]byte, 12)
	opts[4], opts[6] = 255, 1
	var last characters.Role
	for count := 1; count <= characters.ExpandedCharacterSlots; count++ {
		last, err = s.Create(ctx, fmt.Sprintf("扩展%02d", count), 11, opts)
		if err != nil || int(last.Slot) != count-1 {
			t.Fatalf("create %d: %+v %v", count, last, err)
		}
		switch count {
		case 1, 32, 33, 69, 76:
		default:
			continue
		}
		roles, err := s.List(ctx)
		if err != nil || len(roles) != count {
			t.Fatal(count, len(roles), err)
		}
		// 22 worn rows per role also exercises >64 KiB rosters regardless
		// of the count of starter equipment in a specific gameplay catalog.
		for i := range roles {
			for slot := uint16(1); slot <= 22; slot++ {
				roles[i].Worn = append(roles[i].Worn, characters.Item{
					Space: 3, Slot: slot, Template: uint32(1000*roles[i].ID) + uint32(slot),
				})
			}
		}
		raw, err := characters.ListWithChannelUnlocks(roles, map[int64]characters.ChannelUnlocks{
			last.ID: {91: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		body, err := gamewire.WithActorChannel(raw, 2, 80)
		if err != nil {
			t.Fatal(err)
		}
		total := uint16(32)
		if count > 32 {
			total = 76
		}
		if le.Uint16(body[3:]) != total || le.Uint16(body[5:]) != 32 || int(le.Uint16(body[13:])) != count {
			t.Fatalf("roster %d header %x", count, body[:15])
		}
		if count == 76 && len(body) < 65536 {
			t.Fatal("fixture did not exercise a large roster")
		}
		// The last equipped row, channel flag and accessible slot must refer
		// to the final player, including after crossing the old boundary.
		at := len(body) - 10 - 93
		if body[at+47] != 1 || le.Uint32(body[at-9-35+1:]) != uint32(last.ID*1000+22) {
			t.Fatalf("roster %d lost last role equipment/channel", count)
		}
		if _, _, err := gamewire.PackNotificationCN(0, 2, body); err != nil {
			t.Fatal(err)
		}
		request := make([]byte, 16)
		le.PutUint32(request, uint32(last.Slot))
		got, err := s.Select(ctx, request)
		if err != nil || got.ID != last.ID {
			t.Fatal(got.ID, last.ID, err)
		}
		if _, err = characters.SelectSuccess565Completed(got, true); err != nil {
			t.Fatal(err)
		}
		adventure, err := gamewire.AdventureInfo(uint16(last.ID), roles)
		if err != nil || le.Uint32(adventure[16+(count-1)*52+4:]) != uint32(last.ID) {
			t.Fatal("legacy adventure roster", count, err)
		}
	}
	if _, err := s.Create(ctx, "超出上限", 11, opts); err == nil {
		t.Fatal("created a 77th character")
	}
	if err := s.Reorder(ctx, characters.OrderRequest{From: 75, ToKind: 1, To: 8}); err != nil {
		t.Fatal(err)
	}
	if err := s.Reorder(ctx, characters.OrderRequest{FromKind: 1, From: 8, To: 0}); err != nil {
		t.Fatal(err)
	}
	first, err := s.Select(ctx, make([]byte, 16))
	if err != nil || first.ID != last.ID || first.StandSlot != 0 {
		t.Fatal("reordered selection", first.ID, last.ID, first.StandSlot, err)
	}
}
