package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/characters"
)

func ordinaryPetForWire(slot uint16, key uint32) characters.Item {
	return characters.Item{Space: 7, Slot: slot, Template: 400991307, Creature: &characters.CreatureState{Key: key, Satiety: 99, Level: 5, Experience: 0x11223344, Name: "宠物"}}
}

func TestCreatureInventoryAndGrowthListCN(t *testing.T) {
	pet := ordinaryPetForWire(1, 0x01020304)
	pet.State = make([]byte, 212)
	items := []characters.Item{
		{Space: 0, Slot: 20, Template: 1234}, pet,
		{Space: 7, Slot: 320, Template: 400970050},
	}
	inventory, err := CreatureInventory(items)
	if err != nil || len(inventory) != 3+212*2 || !bytes.Equal(inventory[:5], []byte{7, 2, 0, 1, 0}) {
		t.Fatalf("space7 header: %x %v", inventory, err)
	}
	le := binary.LittleEndian
	if le.Uint32(inventory[3+2:]) != 400991307 || le.Uint32(inventory[3+6:]) != 0x01020304 || le.Uint16(inventory[215:]) != 320 || le.Uint32(inventory[215+6:]) != 0 {
		t.Fatal("pet/gear delivery mismatch")
	}
	if !bytes.Equal(pet.State, make([]byte, 212)) {
		t.Fatal("mutated saved item record")
	}
	delta := SpaceItemUpdate(7, []SpaceRow{{Record: StoredItemRecord(pet)}, {Record: StoredItemRecord(items[2])}})
	if !bytes.Equal(inventory, delta) {
		t.Fatal("space7 snapshot and delta must have identical shape")
	}
	lists, err := CreatureLists(items)
	// 1 x (key, fullness, zero, xp, level, GBK-encoded name, opaque tail),
	// padded up to 8-byte alignment.
	want := []byte{1, 4, 3, 2, 1, 99, 0, 0x44, 0x33, 0x22, 0x11, 5, 4, 0, 0, 0, 0xb3, 0xe8, 0xce, 0xef, 0, 0, 0, 0}
	if err != nil || len(lists) != 1 || !bytes.Equal(lists[0], want) {
		t.Fatalf("NOTI105 got %x %v", lists, err)
	}
	if b, err := CreatureGrowth(items); err != nil || b != nil {
		t.Fatal("inactive pet sent growth", err)
	}
}

func TestCreatureListsValidationAndChunkingCN(t *testing.T) {
	items := make([]characters.Item, 320)
	for i := range items {
		items[i] = ordinaryPetForWire(uint16(i), uint32(len(items)-i))
	}
	got, err := CreatureLists(items)
	if err != nil || len(got) != 2 || got[0][0] != 255 || got[1][0] != 65 || binary.LittleEndian.Uint32(got[1][1:]) != 256 {
		t.Fatal("invalid list chunks", err)
	}
	items[0].Creature.Key = 1
	if _, err := CreatureLists(items); err == nil {
		t.Fatal("duplicate key")
	}
	items[0].Creature = nil
	if _, err := CreatureLists(items); err == nil {
		t.Fatal("missing pet accepted")
	}
	for _, name := range []string{"命\x00运", "一二三四五六七八九十一二三四五"} {
		pet := ordinaryPetForWire(0, 1)
		pet.Creature.Name = name
		if _, err := CreatureLists([]characters.Item{pet}); err == nil {
			t.Fatal("invalid name accepted")
		}
	}
	pet := ordinaryPetForWire(0, 1)
	for _, bad := range [][]characters.Item{{pet, pet}, {{Space: 7, Slot: 376, Template: 9}}, {{Space: 7, Slot: 0, Template: 8}}, {ordinaryPetForWire(320, 4)}} {
		if _, err := CreatureInventory(bad); err == nil {
			t.Fatal("invalid bag accepted", bad)
		}
	}
}

func TestCreatureWornProjectionCN(t *testing.T) {
	pet, skin := ordinaryPetForWire(26, 71), ordinaryPetForWire(33, 41)
	pet.Space, skin.Space = 3, 3
	skin.Template = 400990817
	skin.Creature.Name = "外观"
	skin.Creature.Level = 10
	items := []characters.Item{pet, {Space: 3, Slot: 27, Template: 400950045}, {Space: 3, Slot: 28, Template: 400960049}, {Space: 3, Slot: 29, Template: 400970050}, skin}
	var rows []SpaceRow
	for _, i := range items {
		rows = append(rows, SpaceRow{Record: StoredItemRecord(i), CreatureLevel: CreatureLevel(i)})
	}
	le := binary.LittleEndian
	b, err := CreatureGrowth(items)
	if err != nil || len(b) != 16 || b[0] != 5 || le.Uint32(b[2:]) != 0x11223344 {
		t.Fatalf("NOTI102 %x %v", b, err)
	}
	section, err := EquipmentDetailSection(rows)
	if err != nil || len(section) != 1+139*2+134*3+14 || section[0] != 5 {
		t.Fatalf("detail len %d err %v", len(section), err)
	}
	for i, pos := range []int{1, 140, 274, 408, 542} {
		if section[pos] != byte(items[i].Slot) || le.Uint32(section[pos+1:]) != items[i].Template {
			t.Fatal("equipment row mismatch", i)
		}
	}
	if le.Uint32(section[6:]) != 71 || le.Uint32(section[547:]) != 41 {
		t.Fatal("lost pet keys")
	}
	base, err := UserInfoAddition565(1, map[string]float32{"[hp max]": 100, "[mp max]": 100})
	if err != nil {
		t.Fatal(err)
	}
	trees := [2][]Skill{{{ID: 3, Level: 5}}, {{ID: 4, Level: 1}, {ID: 6, Level: 2}}}
	detail, err := RefreshActorDetail565(base, 1, 0, rows, trees)
	if err != nil {
		t.Fatal(err)
	}
	tail := detail[ActorDetail565EquipmentOffset+len(section):]
	if tail[20+54+3+54+6] != 5 {
		t.Fatal("wrong level after variable skill pages")
	}
	legacy, err := UserInfoAddition(1, make([]byte, 91), trees)
	if err != nil {
		t.Fatal(err)
	}
	if err = SetLegacyCreatureLevel(legacy, items); err != nil || legacy[len(legacy)-21] != 5 {
		t.Fatal("legacy pet level", err)
	}
	modern, err := UserInfoBasic565WithEquipment(1, "214", 11, 0x31, 115, items)
	if err != nil {
		t.Fatal(err)
	}
	old, err := UserInfoBasic(1, "214", 11, 0x31, 115, 0)
	if err != nil {
		t.Fatal(err)
	}
	old, err = BasicWithEquipment(old, "214", items)
	if err != nil {
		t.Fatal(err)
	}
	for countAt, body := range map[int][]byte{183: old, 198: modern} {
		if body[countAt] != 3 || body[countAt+1] != 27 {
			t.Fatalf("creature leaked to visual gear: %x", body[countAt:countAt+5])
		}
		world := body[countAt+1+35*3:]
		if le.Uint32(world[31:]) != skin.Template || le.Uint32(world[35:]) != 4 || !bytes.Equal(world[39:44], []byte{0xb3, 0xe8, 0xce, 0xef, 1}) {
			t.Fatalf("appearance %x", world[31:44])
		}
	}
	if _, err = EquipmentDetailSection([]SpaceRow{{Record: StoredItemRecord(pet)}}); err == nil {
		t.Fatal("missing level")
	}
	if growth, e := CreatureGrowth([]characters.Item{skin}); e != nil || growth != nil {
		t.Fatal("cosmetic-only growth", e)
	}
}

func TestCreatureEntity565LongNamesAndSuffix(t *testing.T) {
	pet := ordinaryPetForWire(26, 81)
	pet.Space = 3
	pet.Creature.Name = "一二三四五六七八九十一二三四A"
	rawPet, err := characters.EncodeName(pet.Creature.Name)
	if err != nil || len(rawPet) != 29 {
		t.Fatalf("pet name len=%d %v", len(rawPet), err)
	}
	worn := []characters.Item{pet, {Space: 3, Slot: 12, Template: 401040095}}
	for _, roleName := range []string{"214", "驭剑士", "一二三四五六七八九十一二三四五A"} {
		raw, err := characters.EncodeName(roleName)
		if err != nil {
			t.Fatal(err)
		}
		base, err := UserInfoBasic565(1, roleName, 11, 0x31, 115)
		if err != nil {
			t.Fatal(err)
		}
		// The 56.5 mode-0 prefix has an extra byte relative to 55.9.
		countAt := 185 + 4 + len(raw) + 6
		base[countAt+1+99] = 17
		after, err := AttachActorBasic565Equipment(base, worn)
		if err != nil || !IsEntry565ActorBasic(after) || len(after) != len(base)+35+len(rawPet) {
			t.Fatalf("name=%q len=%d error=%v", roleName, len(after), err)
		}
		if after[countAt] != 1 || after[countAt+1] != 12 || !bytes.Equal(after[:countAt], base[:countAt]) {
			t.Fatalf("changed prefix for %q", roleName)
		}
		tail := after[countAt+1+35:]
		if binary.LittleEndian.Uint32(tail[31:]) != pet.Template || binary.LittleEndian.Uint32(tail[35:]) != uint32(len(rawPet)) || !bytes.Equal(tail[39:39+len(rawPet)], rawPet) || tail[39+len(rawPet)] != 1 || !bytes.Equal(tail[40+len(rawPet):], base[countAt+1+40:]) {
			t.Fatalf("invalid variable tail for %q", roleName)
		}
	}
}

func TestCreatureAbsentDoesNotChangeActorCN(t *testing.T) {
	// Old characters still transmit the original two actor packets.
	items := []characters.Item{{Space: 0, Slot: 1, Template: 19}}
	if lists, err := CreatureLists(items); err != nil || len(lists) != 0 {
		t.Fatal("unexpected pet registration", err)
	}
	empty, err := CreatureInventory(items)
	if err != nil || !bytes.Equal(empty, []byte{7, 0, 0}) {
		t.Fatal("invalid empty pet bag", err)
	}
	legacy, err := UserInfoAddition(1, make([]byte, 91), [2][]Skill{})
	if err != nil {
		t.Fatal(err)
	}
	original := bytes.Clone(legacy)
	if err = SetLegacyCreatureLevel(legacy, items); err != nil || !bytes.Equal(legacy, original) {
		t.Fatal("legacy detail changed", err)
	}
	base, err := UserInfoAddition565(1, map[string]float32{"[hp max]": 100, "[mp max]": 100})
	if err != nil {
		t.Fatal(err)
	}
	if err = SetLegacyCreatureLevel(base, items); err == nil {
		t.Fatal("accepted padded 56.5 envelope in legacy builder")
	}
	fresh, err := RefreshActorDetail565(base, 1, 0, nil)
	if err != nil || !bytes.Equal(base, fresh) {
		t.Fatal("empty 56.5 detail changed", err)
	}
}
