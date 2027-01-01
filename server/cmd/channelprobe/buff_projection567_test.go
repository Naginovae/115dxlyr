package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestBuffProjectionRebuilt567OnlyLocalFullSnapshots(t *testing.T) {
	basic, err := gamewire.UserInfoBasic565(1, "Demo", 0, 0, 115)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := gamewire.UserInfoAddition565(1, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if err != nil {
		t.Fatal(err)
	}
	main := gamewire.MainInventorySnapshot(nil, 100)
	vault := gamewire.PersonalVault(264, []gamewire.ItemRecord{gamewire.EmptyItemRecord(1)})
	avatar := gamewire.AvatarInventoryList(0, []gamewire.SpaceRow{{Record: gamewire.EmptyItemRecord(1), BlockB: []byte{1, 2, 3}}})
	pet, err := gamewire.CreatureInventory([]characters.Item{{Space: 7, Slot: 0, Template: 400991307, Creature: &characters.CreatureState{Key: 1, Level: 27}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		kind byte
		id   uint16
		role int64
		b    []byte
		want bool
	}{
		{"basic", 0, 2, 1, basic, true}, {"detail", 0, 2, 1, detail, true},
		{"other basic", 0, 2, 2, basic, false}, {"other detail", 0, 2, 2, detail, false},
		{"roster", 0, 2, 1, []byte{2, 0, 0}, false},
		{"full bag", 0, 13, 1, main, true}, {"full vault", 0, 13, 1, vault, true},
		{"avatar dye", 0, 13, 1, avatar, true}, {"pets", 0, 13, 1, pet, true},
		{"partial bag", 0, 13, 1, main[:len(main)-1], false}, {"partial avatar", 0, 13, 1, avatar[:len(avatar)-1], false},
		{"bank", 0, 13, 1, []byte{12, 0, 0}, false}, {"delta", 0, 14, 1, vault, false},
		{"reply", 1, 2, 1, basic, false}, {"unselected", 0, 13, 0, main, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := buffProjectionRebuilt567(tc.kind, tc.id, tc.b, tc.role); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}

// Replay the exact captured stage49 request that left the registration UI
// empty, not a synthetic approximation. Fixture N2 mode0 is already expanded
// by writePacket's ActorBasic567, while the central hook receives canonical.
func TestBuffProjectionRebuilt567Stage49(t *testing.T) {
	dir := os.Getenv("DNF_TEST_BUFF_FIXTURE_DIR")
	if dir == "" {
		t.Skip("requires captured stage49 fixtures")
	}
	get := func(seq int, id uint16) []byte {
		t.Helper()
		fs, e := filepath.Glob(filepath.Join(dir, fmt.Sprintf("*-send-%06d-kind-0-id-%d.bin", seq, id)))
		if e != nil || len(fs) != 1 {
			t.Fatalf("stage49 fixture %d/%d unavailable: %v", seq, id, e)
		}
		b, e := os.ReadFile(fs[0])
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	prior := get(572, 1361)
	latest := get(631, 1361)
	if len(prior) != 80 || !bytes.Equal(prior, latest) || binary.LittleEndian.Uint16(prior) != 38 || prior[2] != 15 {
		t.Fatal("fixture does not contain the same 15 live buff bindings")
	}
	foundTitle, foundWeapon := false, false
	for k := 0; k < int(prior[2]); k++ {
		j := 3 + k*5
		if prior[j+1] == 12 && prior[j+2] == 0 && binary.LittleEndian.Uint16(prior[j+3:]) == 18 {
			foundWeapon = true
		}
		if prior[j+1] == 13 && prior[j+2] == 0 && binary.LittleEndian.Uint16(prior[j+3:]) == 19 {
			foundTitle = true
		}
	}
	if !foundTitle || !foundWeapon {
		t.Fatal("actual buff title/weapon binding unavailable")
	}
	invalidated := false
	for _, tc := range []struct {
		seq  int
		id   uint16
		want bool
	}{
		{575, 13, true}, {576, 13, true}, {578, 13, false},
		{579, 2, true}, {580, 2, true}, {581, 14, false}, {582, 13, true},
	} {
		b := get(tc.seq, tc.id)
		if tc.id == 2 && b[0] == 0 {
			if binary.LittleEndian.Uint32(b[183:187]) != 0 || binary.LittleEndian.Uint16(b[187:189]) != 1 {
				t.Fatal("wrong stage49 mode0 actor")
			}
			b = append(bytes.Clone(b[:183]), b[187:]...)
		}
		got := buffProjectionRebuilt567(0, tc.id, b, 1)
		if got != tc.want {
			t.Fatalf("stage49 seq=%d id=%d got %v want %v", tc.seq, tc.id, got, tc.want)
		}
		invalidated = invalidated || got
		if tc.id == 2 && buffProjectionRebuilt567(0, tc.id, b, 2) {
			t.Fatal("other role actor invalidated")
		}
	}
	// Equal bytes must not skip transmission after the object rebuild.
	if !invalidated || !bytes.Equal(prior, latest) {
		t.Fatal("failed to reproduce same-body cache invalidation")
	}
}
