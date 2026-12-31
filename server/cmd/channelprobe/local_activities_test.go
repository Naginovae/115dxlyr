package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"golang.org/x/text/encoding/simplifiedchinese"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLocalActivityCalendar565(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires the V5 activity and script catalogs")
	}
	base, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	updated, err := pvf.OpenScriptCache(filepath.Join(filepath.Dir(path), "local-activities-56515.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer updated.Close()
	base.SetPermanentItems(true)
	updated.SetPermanentItems(true)
	a, err := localActivityCalendar(base, updated)
	if err != nil {
		t.Fatal(err)
	}
	old := []uint16{689, 2636, 2797, 4171}
	for _, ch := range []uint32{8, 137, 13, 138} {
		ids, entries := a.loginList(ch, old)
		if len(ids) != len(old)+1 || len(entries) != 1 || entries[2666].Title == "" {
			t.Fatal("unexpected duel calendar", ch)
		}
	}
	for _, ch := range []uint32{0, 121, 120, 99} {
		ids, windows := a.loginList(ch, old)
		if !slices.Equal(ids, old) || len(windows) > 0 {
			t.Fatal("activity leaked onto special channel", ch)
		}
	}
	ids, windows := a.loginList(22, old)
	if len(ids) != len(old)+len(a.ids) || !slices.IsSorted(ids) || len(old) != 4 || slices.Contains(ids, uint16(2816)) {
		t.Fatal(ids)
	}
	for _, id := range []uint16{313, 331, 387, 388, 389, 510, 662, 754, 801, 878, 885, 960, 2532, 2666, 2719, 2788, 2798, 2833, 2942, 2966, 2971, 4171} {
		if !slices.Contains(ids, id) {
			t.Fatal("missing activity", id)
		}
	}
	if windows[801].Window != "higher dungeon challenge event window/0/0" || windows[510].Window != "" || windows[2666].Title != "决斗场第9季：荣誉之战" {
		t.Fatal("stale 56.0 calendar entry")
	}
	wire, err := gamewire.CalendarEvents565(ids, windows)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("N108 IDs=%v calendar=%d bytes=%d", a.ids, len(windows), len(wire))
	baseIDs := channelOpenEvents565(localRaidSeed(t).Script())
	baseIDs = destiny3TownEvents(true, roadTownEvents(&catalog.PrimevalRoad{}, danjinOpenEvents(baseIDs)))
	all, calendar := a.loginList(22, baseIDs)
	body, err := gamewire.CalendarEvents565(all, calendar)
	if err != nil || len(a.ids) != 44 || len(calendar) != 37 || len(all) != len(baseIDs)+len(a.ids) ||
		!slices.Contains(all, uint16(4171)) || !slices.Contains(all, uint16(2797)) || binary.LittleEndian.Uint16(body) != uint16(len(all)) {
		t.Fatalf("combined 56.5.15 calendar %v, %v", all, err)
	}
	t.Logf("base=%d combined=%d calendar=%d bytes=%d", len(baseIDs), len(all), len(calendar), len(body))
	tickets, err := catalog.ImportUpgradeTicketCatalog(base)
	if err != nil {
		t.Fatal(err)
	}
	eq, err := catalog.NewPVFEquipmentLookup(base)
	if err != nil {
		t.Fatal(err)
	}
	g := catalog.Gameplay{Items: map[uint32]catalog.Item{}}
	a.boxes, err = catalog.BindLocalActivityItems(updated, &g, tickets, eq)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.miracle.BindBoxes(a.boxes); err != nil {
		t.Fatal(err)
	}
	if _, err := tickets.EquipmentScript(400330860); err != nil {
		t.Fatal("missing exploration title", err)
	}
	for _, id := range []uint32{490041097, 490041098, 490041099, 490041777, 490041778, 490041779, 490041780, 490044318, 490044423, 490044424, 490044425, 490044426, 490044427, 490044428, 490044429, 490044430, 490044431, 490044432, 490044433, 490044442, 490044443, 490044379, 490044447, 490044456} {
		groups, err := catalog.ActivityBoosterGroups(a.boxes[id].Source)
		if err != nil {
			t.Errorf("box %d: %v", id, err)
			continue
		}
		for _, group := range groups {
			for _, item := range group {
				if _, err := storeBoosterReward(tickets, id, item); err != nil {
					t.Error(id, err)
				}
			}
		}
	}
	if _, err := storeBoosterReward(tickets, 490041098, catalog.BoosterEntry{Template: 2, Count: 20}); err == nil {
		t.Fatal("medal outside of the Arena S9 box")
	}
	for _, id := range []uint32{400331131, 400331132} {
		if it, ok := eq.Item(id); !ok || it.Kind != "[title name]" {
			t.Error("missing activity title", id)
		}
	}
}

func TestLocalActivityChatAndDiscount(t *testing.T) {
	text, err := simplifiedchinese.GBK.NewEncoder().String("彩莲 1 3")
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]byte, 32)
	binary.LittleEndian.PutUint16(raw[1:], 214)
	binary.LittleEndian.PutUint32(raw[7:], uint32(len(text)))
	copy(raw[11:], text)
	if activityChat(raw, 214) != "彩莲 1 3" || activityChat(raw, 213) != "" || activityChat(raw[:15], 214) != "" {
		t.Fatal("chat validation")
	}
	if activityChat(append(bytes.Clone(raw), bytes.Repeat([]byte{1}, 16)...), 214) != "" {
		t.Fatal("unvalidated trailing data")
	}
	raw[0] = gamewire.ServerMegaphoneChat
	if activityChat(raw, 214) != "" {
		t.Fatal("paid chat consumed")
	}
	a := armoryCatalog{}
	for _, tc := range []struct{ id, count, want uint32 }{{0, 40000, 28000}, {10401346, 8, 5}, {10401346, 1, 1}, {10361514, 10, 10}} {
		c := armoryCost{tc.id, tc.count}
		if a.transformPrice(c) != c {
			t.Fatal("disabled discount changed the cost")
		}
		a.eventDiscount = true
		if got := a.transformPrice(c); got.amount != tc.want || got.item != tc.id {
			t.Fatal(tc, got)
		}
		a.eventDiscount = false
	}
}
