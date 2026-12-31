package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestEntryEquipmentCNBeforeLoginChecks(t *testing.T) {
	// Equipment and slot order from the 214 login. The old entry only
	// published these on the delayed 2.5s refresh, after N124.
	gear := []uint32{101031211, 100331747, 100051414, 100151233, 100101294, 100251245, 100201207, 100301875, 100313578, 100323468}
	var items []characters.Item
	for i, id := range gear {
		items = append(items, characters.Item{Space: 3, Slot: uint16(i + 12), Template: id, Durability: []uint16{48, 0, 60, 48, 50, 40, 40, 0, 0, 0}[i]})
	}
	old := itemByTemplate
	itemByTemplate = func(id uint32) (catalog.Item, bool) { return catalog.Item{ID: id}, true }
	t.Cleanup(func() { itemByTemplate = old })
	trees := [2][]gamewire.Skill{{{ID: 169, Level: 7}}, {{ID: 179, Level: 5}}}
	entry, err := gamewire.UserInfoAddition565(2, map[string]float32{"[hp max]": 520, "[mp max]": 480}, trees)
	if err != nil {
		t.Fatal(err)
	}
	var options [2]gamewire.SkillOptions
	options[0].Evolution = bytes.Repeat([]byte{7}, 40)
	options[1].Enhancement = bytes.Repeat([]byte{11}, 21)
	if err := gamewire.SetActorDetailSkillOptions565(entry, options); err != nil {
		t.Fatal(err)
	}
	before := bytes.Clone(entry)
	plan := []entryPacket{
		{Name: "actor_basic", ID: 2},
		{Name: "actor_detail", ID: 2, Body: entry},
		{Name: "initial_skills", ID: 19},
		{Name: "world_initialization_complete", ID: 124},
	}
	const xp = 0x40c64e555
	base, err := withEntryEquipmentCN(plan, 2, items, trees, xp)
	if err != nil {
		t.Fatal(err)
	}
	const off = gamewire.ActorDetail565EquipmentOffset
	body := plan[1].Body
	if !bytes.Equal(base, before) || !gamewire.IsEntry565ActorDetail(body) || len(body) != 2369 || body[off] != 10 {
		t.Fatalf("entry detail or reusable template damaged, lengths %d/%d", len(body), len(base))
	}
	if binary.LittleEndian.Uint64(body[259:]) != xp || !bytes.Equal(body[off+15+134*10:], before[off+15:]) {
		t.Fatal("XP or saved skill choices changed during entry")
	}
	for i, id := range gear {
		row := body[off+1+134*i:]
		if row[0] != byte(i+12) || binary.LittleEndian.Uint32(row[1:]) != id {
			t.Fatalf("missing worn template %d from body slot %d", id, i+12)
		}
	}
	// Removing the weapon or logging in with it only in the bag must keep
	// slot 12 empty. No fallback or fake weapon should be injected.
	items[0].Space, items[0].Slot = 0, 9
	after, err := equipmentDetailBody(base, 2, items, trees, xp)
	if err != nil {
		t.Fatal(err)
	}
	plan[1].Body = base
	if _, err := withEntryEquipmentCN(plan, 2, items, trees, xp); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(plan[1].Body, after) || after[off] != 9 || after[off+1] != 13 {
		t.Fatal("unequipped weapon appeared during login or later refresh")
	}
}

func TestEntryEquipmentCNRejectsLateOrWrongActor(t *testing.T) {
	detail, err := gamewire.UserInfoAddition565(2, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if err != nil {
		t.Fatal(err)
	}
	p := entryPacket{Name: "actor_detail", ID: 2, Body: detail}
	if _, err := withEntryEquipmentCN([]entryPacket{{ID: 124}, p}, 2, nil, [2][]gamewire.Skill{}, 0); err == nil {
		t.Fatal("accepted actor detail after login checks")
	}
	if _, err := withEntryEquipmentCN([]entryPacket{p, {ID: 124}}, 1, nil, [2][]gamewire.Skill{}, 0); err == nil {
		t.Fatal("accepted wrong actor")
	}
}
