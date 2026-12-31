package gamewire

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func oathSeasonFixture567(t *testing.T) catalog.OathSeason567 {
	t.Helper()
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE for the CN season chart")
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	s, err := catalog.LoadOathSeason567(a)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestOathSeason567ActorAndEntry(t *testing.T) {
	season := oathSeasonFixture567(t)
	if len(OathSeasonEntry567(season, 114)) != 0 {
		t.Fatal("early season unlock")
	}
	packets := OathSeasonEntry567(season, 115)
	if len(packets) != 2 || packets[0].ID != 2852 || packets[0].Kind != 0 || !bytes.Equal(packets[0].Body, make([]byte, 8)) ||
		packets[1].ID != 2798 || packets[1].Kind != 0 || !bytes.Equal(packets[1].Body, make([]byte, 12)) {
		t.Fatalf("invalid season initialization: %v", packets)
	}
	var gear []characters.Item
	for slot := uint16(38); slot <= 49; slot++ {
		id := uint32(100401606)
		if slot >= 46 {
			id = 100401607
		}
		if slot == 49 {
			id = 100610079
		}
		gear = append(gear, characters.Item{Space: 3, Slot: slot, Template: id})
	}
	pet := ordinaryPetForWire(26, 7)
	pet.Space = 3
	for _, tc := range []struct {
		level          byte
		items          []characters.Item
		rows, variable int
		want           uint32
	}{
		{114, nil, 0, 0, 0},
		{115, nil, 0, 0, 1},
		{115, gear[:11], 11, 0, 1},
		{115, gear, 12, 0, 1},
		{115, append(gear, pet), 12, 4, 1},
	} {
		base, err := UserInfoBasic565WithEquipment(3, "极诣·狂战士", 0, 0x33, tc.level, tc.items)
		if err != nil {
			t.Fatal(err)
		}
		// Six GBK double-byte characters in the recorded name. Keep a
		// nonzero marker in the first byte of the adjacent star block.
		offset := 196 + 12 + 35*tc.rows + 261 + tc.variable - 128
		base[offset+4] = 77
		before := bytes.Clone(base)
		got, err := WithOathSeason567(base, season)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(base, before) {
			t.Fatal("modified source template")
		}
		binary.LittleEndian.PutUint32(before[offset:], tc.want)
		if !bytes.Equal(got, before) {
			t.Fatalf("unexpected season write for level %d rows %d", tc.level, tc.rows)
		}
		wire, err := ActorBasic567(got)
		if err != nil || binary.LittleEndian.Uint32(wire[offset+4:]) != tc.want || wire[offset+8] != 77 {
			t.Fatalf("expansion damaged adjacent fields: %v", err)
		}
	}
	if _, err := WithOathSeason567(nil, season); err == nil {
		t.Fatal("accepted truncated actor")
	}
}

// Optional replay of the before/after slot-49 exchange from a local packet
// log. Only the mode-0 season field can change; no save or server is needed.
func TestOathSeason567Replay(t *testing.T) {
	paths := os.Getenv("DNF_TEST_OATH_ACTORS")
	if paths == "" {
		t.Skip("set DNF_TEST_OATH_ACTORS to the observed 56.7 mode-0 packet paths")
	}
	season := oathSeasonFixture567(t)
	for _, path := range filepath.SplitList(paths) {
		wire, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(wire) < 889 || wire[0] != 0 || binary.LittleEndian.Uint16(wire[187:]) != 3 {
			t.Fatal("wrong fixture")
		}
		old := append(bytes.Clone(wire[:183]), wire[187:]...)
		base, err := WithOathSeason567(old, season)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ActorBasic567(base)
		if err != nil {
			t.Fatal(err)
		}
		n := int(wire[211])
		if n != 24 && n != 25 {
			t.Fatal("wrong equipment fixture")
		}
		offset := 200 + 12 + n*35 + 133
		if binary.LittleEndian.Uint32(wire[offset:]) != 0 {
			t.Fatal("expected original empty season field")
		}
		wire[offset] = 1
		if !bytes.Equal(got, wire) {
			t.Fatalf("changed bytes outside season field for %d rows", n)
		}
	}
}
