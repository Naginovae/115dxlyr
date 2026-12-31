package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"os"
	"testing"
)

func TestOwnedBoxes567(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	if err != nil {
		t.Fatal(err)
	}
	eq, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	c := catalog.AvatarBoxes{Boxes: map[uint32]catalog.AvatarBox{}, Items: map[uint32]catalog.AvatarChoiceItem{}}
	if err = bindCloneBoxes567(c, tickets, eq); err != nil {
		t.Fatal(err)
	}
	for id, data := range map[uint32]string{
		490720304: "4100010000000000792bef174452ef173779ef17f4b5ee170768ee17fedcee17fc8eee172904ef1708792bef17044452ef17043779ef1702f4b5ee17020768ee170ffedcee1706fc8eee17002904ef170000000000000000",
		490719909: "420001000000000018a1ef170118a1ef1700000000000000",
		490719908: "43000100000000007769ee17017769ee1700000000000000",
	} {
		s, r, slot := ceraPackageBuyer(t, id)
		role := characters.Role{ID: r, Level: 115}
		b, err := hex.DecodeString(data)
		if err != nil {
			t.Fatal(err)
		}
		binary.LittleEndian.PutUint16(b, slot)
		b[8] ^= 1
		if _, _, err = openAvatarBox(s, role, id, b, c); err == nil {
			t.Fatal("foreign avatar accepted")
		}
		b[8] ^= 1
		_, grants, err := openAvatarBox(s, role, id, b, c)
		if err != nil || len(grants) != len(cloneBoxes567[id]) {
			t.Fatal(id, grants, err)
		}
		if _, _, err = openAvatarBox(s, role, id, b, c); err == nil {
			t.Fatal("duplicate grant")
		}
	}
	s, r, slot := ceraPackageBuyer(t, 490720446)
	_, grants, err := openStarBox567(s, characters.Role{ID: r, Level: 115}, slot, 1, tickets)
	if err != nil || len(grants) != 1 || grants[0].Template != 490718835 || grants[0].Count != 500 {
		t.Fatal(grants, err)
	}
}
