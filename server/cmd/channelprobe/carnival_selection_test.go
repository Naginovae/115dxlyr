package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestCarnivalOutfitsAndChangeBox(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires CN avatar and activity catalog")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(path)
	must(err)
	defer a.Close()
	a.SetPermanentItems(true)
	extra, err := pvf.OpenScriptCache(filepath.Join(filepath.Dir(path), "local-activities-56515.db"))
	must(err)
	defer extra.Close()
	extra.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	must(err)
	eq, err := catalog.NewPVFEquipmentLookup(a)
	must(err)
	_, err = catalog.BindLocalActivityItems(extra, &catalog.Gameplay{Items: map[uint32]catalog.Item{}}, tickets, eq)
	must(err)
	for _, choice := range []uint32{490044384, 490044385} {
		s, r, slot := ceraPackageBuyer(t, carnivalChangeBox)
		p := make([]byte, 16)
		binary.LittleEndian.PutUint16(p, slot)
		p[2] = 1
		open := func(id uint32) ([]characters.BoosterGranted, error) {
			binary.LittleEndian.PutUint32(p[8:], id)
			_, got, err := openCarnivalChange(s, characters.Role{ID: r, Level: 115}, p, tickets)
			return got, err
		}
		if _, err := open(490044387); err == nil {
			t.Fatal("accepted title")
		}
		got, err := open(choice)
		must(err)
		if len(got) != 1 || got[0].Template != choice {
			t.Fatal(got)
		}
		if _, err := open(choice); err == nil {
			t.Fatal("duplicate change box")
		}
	}
	avatars, err := catalog.LoadAvatarBoxes(filepath.Join(filepath.Dir(path), "avatar-boxes.json"), tickets.Source.Checksum)
	must(err)
	must(bindCarnivalOutfit(avatars, tickets))
	for _, box := range []uint32{490041771, carnivalOutfitBox} {
		def, ok := avatars.Boxes[box]
		if !ok {
			t.Fatal("missing outfit", box)
		}
		for _, g := range def.Categories {
			s, r, slot := ceraPackageBuyer(t, box)
			p := make([]byte, (11+9*len(g.Rows)+7)&^7)
			binary.LittleEndian.PutUint16(p, slot)
			p[2], p[6], p[7] = 1, g.Category, g.Subcategory
			at := 8 + 4*len(g.Rows)
			p[at] = byte(len(g.Rows))
			for i, row := range g.Rows {
				id := uint32(row[0])
				binary.LittleEndian.PutUint32(p[8+4*i:], id)
				binary.LittleEndian.PutUint32(p[at+1+5*i:], id)
				p[at+5+5*i] = byte(avatars.Items[id].Options[0])
			}
			_, got, err := openAvatarBox(s, characters.Role{ID: r, Level: 115}, box, p, avatars)
			if err != nil || len(got) != 8 {
				t.Fatal(box, g.Category, err, len(got))
			}
		}
	}
}
