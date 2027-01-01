package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestMarriageReferenceBodies(t *testing.T) {
	r := characters.MarriageRelation{ID: 1, First: 2, Second: 3, State: 4, Ring: 1, MarriedAt: 123, Love: 42}
	b := MarriageInfo(r)
	if len(b) != 15 || b[4] != 4 || binary.LittleEndian.Uint32(b[10:]) != 42 || b[14] != 1 {
		t.Fatal(b)
	}
	card, e := MarriagePartnerCard(MarriageContext(r), characters.Role{Name: "Partner", Level: 115, Profession: 1, Growth: 2, Awakening: 3}, []characters.Item{{Space: 3, Slot: 12, Template: 12345}})
	if e != nil || len(card) != 98 || card[45] != 0x32 || binary.LittleEndian.Uint32(card[94:]) != 12345 {
		t.Fatal(card, e)
	}
	h := characters.MarriageHome{Room: []characters.MarriageFurniture{{Position: 7, Item: 12345}}, Tree: characters.MarriageTree{Index: 1, Growth: 10, Waters: 1}}
	if len(MarriageRoomBody(h)) != 23 || len(MarriageStorageBody(h)) != 8 {
		t.Fatal("wedding room layout mismatch")
	}
}
