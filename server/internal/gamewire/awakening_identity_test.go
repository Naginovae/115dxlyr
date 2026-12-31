package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/characters"
)

// Exercise the same identity in the roster, both entry layouts and the
// equipment refresh. Changing stage should affect only the packed job byte.
func TestAwakeningIdentityCN(t *testing.T) {
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"214", "觉醒测试"} {
		raw, err := characters.EncodeName(name)
		check(err)
		r := characters.Role{ID: 2, Name: name, Profession: 11, Growth: 1, Level: 115, Fame: 28,
			Worn: []characters.Item{{Slot: 12, Space: 3, Template: 101010373}}}
		var original [][]byte
		for stage, expected := range []byte{1, 0x11, 0x21, 0x31} {
			r.Awakening = byte(stage)
			flags := map[int64]characters.ChannelUnlocks{2: {82: true}}
			roster, err := characters.ListWithChannelUnlocks([]characters.Role{r}, flags)
			check(err)
			roster, err = WithActorChannel(roster, 2, 33)
			check(err)
			legacy, err := UserInfoBasic(2, r.Name, r.Profession, r.PackedGrowth(), r.Level, r.Mode)
			check(err)
			entry, err := UserInfoBasic565(2, r.Name, r.Profession, r.PackedGrowth(), r.Level)
			check(err)
			live, err := UserInfoBasic565WithEquipment(2, r.Name, r.Profession, r.PackedGrowth(), r.Level, r.Worn)
			check(err)
			live, err = WithActorChannel565(live, 2, 33)
			check(err)
			if live[195+len(raw)] != 1 || live[196+len(raw)] != 12 || live[3] != 2 || live[4] != 33 {
				t.Fatal("equipment or channel missing after awakening")
			}
			bodies := [][]byte{roster, legacy, entry, live}
			if stage == 0 {
				original = bodies
			}
			for idx, offset := range []int{15 + 2 + 4 + 2, 175, 189, 189} {
				off := offset + len(raw)
				got := bodies[idx]
				if !bytes.Equal(got[off:off+3], []byte{11, expected, 115}) {
					t.Fatalf("stage %d body %d: job/growth/level %x", stage, idx, got[off:off+3])
				}
				want := bytes.Clone(original[idx])
				want[off+1] = expected
				if !bytes.Equal(got, want) {
					t.Fatalf("stage %d body %d: altered unrelated fields", stage, idx)
				}
			}
		}
		r.Awakening = 4
		if _, err := characters.List([]characters.Role{r}); err == nil {
			t.Fatal("accepted unsupported awakening")
		}
		r.Growth, r.Awakening = 16, 0
		if _, err := characters.List([]characters.Role{r}); err == nil {
			t.Fatal("accepted invalid growth")
		}
	}
	if _, err := UserInfoBasic565(2, "214", 11, 0x41, 115); err == nil {
		t.Fatal("accepted invalid identity stage")
	}
}

func TestAwakeningRefresh565SkillPages(t *testing.T) {
	base, err := UserInfoAddition565(2, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if err != nil {
		t.Fatal(err)
	}
	if err = SetActorDetailFame565(base, 28); err != nil {
		t.Fatal(err)
	}
	rows := []SpaceRow{{Record: EquipmentRecord(12, 101010373, 20)}}
	section, err := EquipmentDetailSection(rows)
	if err != nil {
		t.Fatal(err)
	}
	pages := [2][]Skill{{{ID: 312, Level: 1}}, {{ID: 319, Level: 2}}}
	detail, err := RefreshActorDetail565(base, 2, 12345, rows, pages)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint32(detail[actorDetail565FameOffset:]) != 28 || binary.LittleEndian.Uint64(detail[actorDetail565XPOffset:]) != 12345 {
		t.Fatal("fame or experience changed during awakening refresh")
	}
	pos := ActorDetail565EquipmentOffset + len(section) + 19
	if detail[pos] != 255 {
		t.Fatal("missing current page marker")
	}
	pos++
	for _, page := range pages {
		if detail[pos] != 1 || binary.LittleEndian.Uint16(detail[pos+1:]) != page[0].ID || detail[pos+3] != page[0].Level {
			t.Fatal("learned skill page lost during awakening refresh")
		}
		pos += 1 + 3 + 53
	}
}
