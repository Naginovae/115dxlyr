package characters

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func miracleTestPlan(t *testing.T) *catalog.MiracleNote {
	t.Helper()
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires CN script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	plan, err := catalog.ImportMiracleNote(a)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestMiracleNoteMailAndProgress(t *testing.T) {
	plan := miracleTestPlan(t)
	s, role := dungeonEntryStore(t, 500)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	alt, err := s.Create(ctx, "Other", 0, make([]byte, 12))
	check(err)
	_, err = s.db.Exec("UPDATE characters SET level=115")
	check(err)
	when := time.Date(2026, 12, 30, 21, 59, 59, 0, time.UTC)
	state := func() miracleNoteState {
		t.Helper()
		_, _, v, err := readMiracleNote(s.db.QueryRowContext(ctx, miracleNoteSelect, role), when)
		check(err)
		return v
	}
	send := func(id int64, key string, e MiracleNoteEvent) []uint32 {
		t.Helper()
		e.Key, e.At = key, when
		ids, err := s.RecordMiracleNote(ctx, id, plan, e)
		check(err)
		return ids
	}
	checkMessage := func(msg string) {
		t.Helper()
		wire, err := simplifiedchinese.GBK.NewEncoder().String(msg)
		check(err)
		if len(wire) > 255 {
			t.Fatalf("chat too long %d: %s", len(wire), msg)
		}
	}
	login := MiracleNoteEvent{Login: true}
	if len(send(role, "first", login)) != 1 || len(send(alt.ID, "first", login)) != 0 || state().Power != 60 {
		t.Fatal("account login", state())
	}
	for i := 1; i <= 5; i++ {
		text := fmt.Sprintf("/米拉蔻 %d", i)
		guide, ok := MiracleNoteGuide(text)
		if !ok {
			t.Fatal("guide", text)
		}
		checkMessage(guide)
		e := MiracleNoteEvent{CarnivalEvent: CarnivalEvent{Chat: text}}
		if len(send(role, text, e)) != 1 || len(send(role, text, e)) != 0 || len(send(alt.ID, "探索笔记"+text, e)) != 0 {
			t.Fatal("guide replay", i)
		}
	}
	for _, bad := range []string{"/米拉蔻 0", "米拉蔻 6", "探索笔记 1 2", "其他 1", "米拉蔻 01"} {
		if _, ok := MiracleNoteGuide(bad); ok {
			t.Fatal("invalid guide", bad)
		}
	}
	for i := range 3 {
		run := fmt.Sprintf("clear:%d", i)
		e := MiracleNoteEvent{Dungeon: 100005014, ProperKills: 20, CarnivalEvent: CarnivalEvent{ProperClear: true, Fatigue: 8}}
		send(role, run, e)
		send(role, run, e)
	}
	if v := state(); v.Power != 140 || v.Tasks[7] != 3 || v.Tasks[12] != 3 || v.Tasks[15] != 3 {
		t.Fatal("daily", v)
	}
	// Invalid milestone after the two daily rewards must roll back both mail and progress.
	finish := MiracleNoteEvent{Disjoint: 3, Disjoint115: 1}
	gift := plan.Items[490041969]
	delete(plan.Items, gift.ID)
	if _, err := s.RecordMiracleNote(ctx, role, plan, MiracleNoteEvent{Disjoint: 3, Disjoint115: 1, CarnivalEvent: CarnivalEvent{At: when, Key: "finish"}}); err == nil || state().Power != 140 {
		t.Fatal("bad reward committed", state())
	}
	plan.Items[gift.ID] = gift
	if got := send(role, "finish", finish); !slices.Equal(got, []uint32{490041969, 490041641, 490041969}) {
		t.Fatal("milestone", got)
	}
	if v := state(); v.Power != 220 || v.Tasks[7] != 4 || v.Tasks[12] != 4 || v.Tasks[13] != 3 || v.Discoveries[4] != 1 {
		t.Fatal("daily completed", v)
	}
	msg, err := s.MiracleNoteStatus(ctx, alt.ID, when)
	check(err)
	checkMessage(msg)
	if !strings.Contains(msg, "探索力220") || !strings.Contains(msg, "畅玩4/4") {
		t.Fatal(msg)
	}
	mail, err := s.PendingCNMail(ctx, role, true)
	check(err)
	var ids []uint64
	var count uint32
	for _, m := range mail {
		ids = append(ids, m.ID)
		if m.Attachment.Template == 490041969 {
			count += m.Attachment.Count
		}
	}
	if len(mail) != 10 || count != 1800 {
		t.Fatal("mail", len(mail), count)
	}
	check(s.ClaimCNMail(ctx, role, ids, true))
	if err := s.ClaimCNMail(ctx, role, ids, true); err == nil {
		t.Fatal("double claim")
	}
	if len(send(role, "finish-again", finish)) != 0 || state().Power != 220 {
		t.Fatal("repeat rewards")
	}
	when = when.Add(time.Second) // Thursday 06:00 CN
	send(alt.ID, "second", login)
	if v := state(); v.Tasks[7] != 4 || v.Tasks[10] != 1 || v.Tasks[12] != 0 || v.Tasks[14] != 1 || v.Tasks[15] != 0 || v.Discoveries[0] != 2 || v.Daily != [4]int{} || v.Week.Fatigue != 0 {
		t.Fatal("wrong reset", v)
	}
	when = when.Add(24 * time.Hour)
	send(role, "third", login)
	if v := state(); v.Tasks[14] != 2 || v.Discoveries[0] != 3 {
		t.Fatal("day reset weekly progress", v)
	}
}

func TestMiracleNoteLimitsAndLoot(t *testing.T) {
	plan := miracleTestPlan(t)
	var s miracleNoteState
	apply := func(e MiracleNoteEvent) []catalog.MiracleStep { return s.apply(plan, e, 115) }
	dungeon := MiracleNoteEvent{Dungeon: 100005014}
	apply(dungeon)
	if s.Tasks[6] != 0 || s.Tasks[15] != 1 {
		t.Fatal("missing guide", s)
	}
	for i := range 5 {
		apply(MiracleNoteEvent{CarnivalEvent: CarnivalEvent{Chat: fmt.Sprintf("探索笔记 %d", i+1)}})
	}
	apply(dungeon)
	gear := func(kind string, rarity int32) catalog.Item {
		return catalog.Item{ID: 1, Kind: kind, Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[rarity]"}, {Type: 0, Value: rarity}}}}
	}
	apply(MiracleNoteEvent{Dungeon: 100005014, Acquired: []catalog.Item{gear("[oath]", 8), gear("[primer]", 4), gear("[weapon]", 6), gear("[weapon]", 1)}})
	if s.Tasks[6] != 1 || s.Tasks[15] != 2 || s.Discoveries[5] != 4 || s.Discoveries[6] != 24 {
		t.Fatal("double counted pickup", s)
	}
	for range 35 {
		apply(MiracleNoteEvent{Dungeon: 100005065})
		apply(MiracleNoteEvent{Conquest: 24, CarnivalEvent: CarnivalEvent{ConquestClear: true, Fame: 70000}})
		apply(MiracleNoteEvent{Legion: 106, CarnivalEvent: CarnivalEvent{LegionClear: true, RaidClear: true, Fame: 70000}})
		apply(MiracleNoteEvent{Raid: 14, CarnivalEvent: CarnivalEvent{RaidClear: true}})
	}
	apply(MiracleNoteEvent{CarnivalEvent: CarnivalEvent{Fatigue: 156, OnlineSeconds: 14400}})
	if s.Tasks[5] != 4 || s.Tasks[8] != 15 || s.Tasks[9] != 15 || s.Tasks[17] != 4 || s.Discoveries[7] != 30 || s.Discoveries[8] != 15 || s.Discoveries[9] != 15 || s.Discoveries[3] != 14400 {
		t.Fatal("caps", s)
	}
	s = miracleNoteState{Power: 2095}
	gifts := apply(MiracleNoteEvent{Login: true})
	if len(gifts) != 2 || gifts[1].Item != 490041701 || gifts[1].Count != 1 || plan.Items[gifts[1].Item].Kind != "[booster selection]" {
		t.Fatal("selection gift", gifts)
	}
}
