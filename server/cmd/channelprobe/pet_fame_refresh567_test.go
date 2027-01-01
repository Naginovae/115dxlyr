package main

import (
	"bytes"
	"encoding/binary"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestPetFameRefresh567KeepsTrueMode1AndDoesNotRecreatePetBodies(t *testing.T) {
	stubWornClassifiers(t)
	classify := itemByTemplate
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		if id == 400991307 || id == 100991114 {
			return catalog.Item{ID: id, Kind: "[creature]"}, true
		}
		if id == 400950045 {
			return catalog.Item{ID: id, Kind: "[artifact red]"}, true
		}
		return classify(id)
	}
	old567 := oddActorDetailEnabled567
	oddActorDetailEnabled567 = true
	t.Cleanup(func() { oddActorDetailEnabled567 = old567 })
	role := characters.Role{ID: 10, Name: "Pet Fame", Level: 115}
	items := []characters.Item{
		{ID: 1, Space: 3, Slot: 26, Template: 400991307, Creature: &characters.CreatureState{Key: 1, Level: 27}},
		{ID: 2, Space: 3, Slot: 33, Template: 100991114, Creature: &characters.CreatureState{Key: 214, Level: 1}},
		{ID: 3, Space: 3, Slot: 27, Template: 400950045},
		{ID: 4, Space: 3, Slot: 12, Template: 1000},
		{ID: 5, Space: 3, Slot: 10, Template: 412600242},
		{ID: 6, Space: 7, Slot: 0, Template: 400991307},
	}
	entry, err := gamewire.UserInfoAddition565(uint16(role.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if err != nil {
		t.Fatal(err)
	}
	packets, err := avatarVisualRefreshPackets(role, items, entry, [2][]gamewire.Skill{}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(packets) != 2 || packets[0].ID != 2 || packets[1].ID != 14 {
		t.Fatal("incorrect native body/registration order")
	}
	if n := packets[0].Body[gamewire.ActorDetail565EquipmentOffset]; n != 5 {
		t.Fatalf("true N2 worn snapshot lost a slot: %d", n)
	}
	wantItems := items[2:5]
	want := gamewire.SpaceItemUpdate(3, spaceRowsFor(wantItems, 3))
	if !bytes.Equal(packets[1].Body, want) {
		t.Fatal("unchanged creature bodies were recreated, or real weapon/artifact slots omitted")
	}
	if len(spaceRowsFor(items, 3)) != 5 {
		t.Fatal("generic worn projection was altered")
	}
	// Real moves still publish the actual changed endpoint before the final
	// mode1 refresh. The filter applies only to redundant post-N2 rows.
	direct := creatureSlotRecord(items, 3, 26)
	if direct.ID != 14 || binary.LittleEndian.Uint16(direct.Body[3:5]) != 26 ||
		binary.LittleEndian.Uint32(direct.Body[5:9]) != 400991307 {
		t.Fatal("real pet endpoint was suppressed")
	}
	oddActorDetailEnabled567 = false
	legacy, err := avatarVisualRefreshPackets(role, items, entry, [2][]gamewire.Skill{}, 0)
	if err != nil || !bytes.Equal(legacy[1].Body, gamewire.SpaceItemUpdate(3, spaceRowsFor(items, 3))) {
		t.Fatal("other client build changed")
	}
}
