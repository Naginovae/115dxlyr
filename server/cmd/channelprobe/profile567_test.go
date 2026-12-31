package main

import (
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func checkProfile567(t *testing.T, a *localActivities, tickets *catalog.UpgradeTicketCatalog) {
	t.Helper()
	base := roadTownEvents(&catalog.PrimevalRoad{}, danjinOpenEvents(channelOpenEvents565(localRaidSeed(t).Script())))
	ids, calendar := a.loginList(22, base)
	wire, err := gamewire.CalendarEvents565(ids, calendar)
	if err != nil || int(binary.LittleEndian.Uint16(wire)) != len(ids) || len(a.ids) != 23 || len(calendar) != 18 || calendar[2666].Title != "罗米奥的同行冒险记录" {
		t.Fatalf("unexpected 56.7.15 calendar %v entries=%d %v", ids, len(calendar), err)
	}
	for _, id := range []uint16{365, 2666, 2787, 2799, 2877, 2911, 2797, 801, 2719, 802, 2698, 388, 2833, 878, 313, 387, 2532, 2966} {
		if !slices.Contains(ids, id) {
			t.Fatal("missing event", id)
		}
	}
	for _, id := range []uint16{510, 877, 2788, 2942, 4171, 4163, 807, 389, 885, 374, 2791, 2662, 754, 2906} {
		if slices.Contains(ids, id) {
			t.Fatal("obsolete entrance", id)
		}
	}
	for id, d := range calendar {
		if !slices.Contains(ids, id) || a.retired567[uint32(id)] ||
			time.Unix(int64(d.Start), 0).In(cnTime567).Format("2006-01-02") < "2026-08-01" && !slices.Contains([]uint16{802, 2698, 388, 2833}, id) {
			t.Fatal("unfiltered activity", id)
		}
	}
	if !a.retired567[4163] || a.retired567[4171] || a.miracle != nil || a.attendance.Band == nil {
		t.Fatal("incorrect activity handlers")
	}
	for _, ch := range []uint32{8, 13, 137, 138} {
		special, w := a.loginList(ch, base)
		if !slices.Equal(special, base) || len(w) != 0 {
			t.Fatal("leaked new calendar", ch)
		}
	}
	for _, day := range []int{26, 29} {
		for _, hour := range []int{5, 6} {
			now := time.Date(2026, 12, day, hour, 0, 0, 0, cnTime567)
			ids := a.special567(121, base, now)
			want := day == 26 && hour == 6 || day == 29 && hour == 5
			if slices.Contains(ids, uint16(2787)) != want || slices.Contains(base, uint16(2787)) || !slices.Equal(ids, a.special567(121, ids, now)) {
				t.Fatal("incorrect weekend window", now, ids)
			}
		}
	}
	for _, id := range []uint32{490044465, 490044468, 490044488, 490044727, 490044729, 490044732, 490044733, 490044734, 490044739, 490044742} {
		store, role, slot := ceraPackageBuyer(t, id)
		r := characters.Role{ID: role, Level: 115}
		if id == 490044734 {
			banned := r
			banned.Profession = 17
			if _, _, err := openActivityBox(store, banned, slot, 1, a.boxes[id], tickets); err == nil {
				t.Fatal("imperial knight outfit")
			}
		}
		_, grants, err := openActivityBox(store, r, slot, 1, a.boxes[id], tickets)
		if err != nil || len(grants) == 0 {
			t.Fatalf("box %d: %v %v", id, grants, err)
		}
		if _, _, err := openActivityBox(store, r, slot, 1, a.boxes[id], tickets); err == nil {
			t.Fatal("repeated box", id)
		}
	}
	for id, first := range map[uint32]uint32{490044469: 490044472, 490044470: 490044474, 490044471: 490044476, 490044478: 490044479} {
		for _, orb := range []uint32{first, first + 1} {
			store, role, slot := ceraPackageBuyer(t, id)
			r := characters.Role{ID: role, Level: 115}
			box, ok := tickets.StackableDef(id)
			if !ok {
				t.Fatal("missing", id)
			}
			req := make([]byte, 16)
			binary.LittleEndian.PutUint16(req, slot)
			req[2] = 1
			binary.LittleEndian.PutUint32(req[8:], 490044481)
			if _, _, err := openOrb567(store, r, req, box, tickets); err == nil {
				t.Fatal("wrong selection", id)
			}
			binary.LittleEndian.PutUint32(req[8:], orb)
			_, got, err := openOrb567(store, r, req, box, tickets)
			if err != nil || len(got) != 1 || got[0].Template != orb || got[0].Count != 1 {
				t.Fatal(id, orb, got, err)
			}
		}
	}
}

func TestChampionship567Schedule(t *testing.T) {
	for _, tc := range []struct {
		h, m int
		want string
	}{
		{11, 59, "每天12点"}, {12, 0, "第1场16强，投票"}, {12, 45, "锁票"}, {12, 55, "比赛阶段"}, {15, 58, "第1场决赛"}, {16, 0, "第2场16强"}, {23, 59, "第3场决赛"},
	} {
		if got := championship567(time.Date(2026, 12, 25, tc.h, tc.m, 0, 0, cnTime567).UTC()); !strings.Contains(got, tc.want) {
			t.Error(got, tc.want)
		}
	}
}

func TestRehome567(t *testing.T) {
	spawn := characters.Position{Town: 38, Area: 0}
	seria := characters.Position{Town: 38, Area: 1, Return: &spawn}
	old := characters.Position{Town: catalog.Destiny3Town, Return: &seria}
	if rehome567(old, spawn) != seria || rehome567(seria, spawn) != seria || old.Return != &seria {
		t.Fatal("invalid town return")
	}
	old.Return = nil
	if rehome567(old, spawn) != spawn {
		t.Fatal("missing return anchor")
	}
}
