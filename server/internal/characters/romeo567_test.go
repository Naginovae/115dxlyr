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
)

func TestRomeo567ScopesMilestonesAndRollback(t *testing.T) {
	ctx := t.Context()
	s, id := cnMailStore(t)
	other, err := s.Create(ctx, "Romeo", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	reset := time.Date(2026, 12, 17, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))
	before := reset.Add(-time.Second)
	road := MiracleNoteEvent{Dungeon: catalog.PrimevalRoadDungeonID, CarnivalEvent: CarnivalEvent{PrimevalClear: true}}
	conquest := MiracleNoteEvent{Conquest: 37, CarnivalEvent: CarnivalEvent{ConquestClear: true}}
	raid := MiracleNoteEvent{Raid: 15, CarnivalEvent: CarnivalEvent{RaidClear: true}}
	legion := MiracleNoteEvent{Legion: 106, CarnivalEvent: CarnivalEvent{LegionClear: true, RaidClear: true}}
	record := func(role int64, at time.Time, e MiracleNoteEvent, key string, want ...uint32) {
		t.Helper()
		e.Key, e.At = key, at
		sent, err := s.RecordRomeo567(ctx, role, e)
		if err != nil || !slices.Equal(sent, want) {
			t.Fatalf("role %d %s got %v want %v err %v", role, key, sent, want, err)
		}
		if sent, err = s.RecordRomeo567(ctx, role, e); err != nil || len(sent) != 0 {
			t.Fatalf("replayed %s: %v %v", key, sent, err)
		}
	}
	status := func(role int64, at time.Time, parts ...string) {
		t.Helper()
		text, err := s.Romeo567Status(ctx, role, at)
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range parts {
			if !strings.Contains(text, part) {
				t.Fatal("missing", part, text)
			}
		}
	}
	record(id, romeo567Start.Add(-time.Second), raid, "before-open")
	record(id, romeo567Start.Add(28*24*time.Hour), raid, "after-close")
	status(id, before, "太初之路0/50", "累计0/12")
	for i := 0; i < 49; i++ {
		record(id, before, road, fmt.Sprint("road", i))
	}
	status(other.ID, before, "太初之路49/50")
	record(other.ID, before, road, "50", 490044465)
	record(id, before, road, "51")
	record(id, before, conquest, "higher1")
	status(other.ID, before, "征讨0/2", "太初之路50/50", "计入1/4")
	conquest.Conquest = 24
	record(id, before, conquest, "higher2", 490044467)
	record(id, before, legion, "legion", 10421371)
	status(id, before, "军团1/1", "攻坚0/1", "计入3/4")
	// Reject failure on the milestone mail after the primary was inserted.
	if _, err = s.db.Exec(`CREATE TRIGGER fail_romeo BEFORE INSERT ON mail_assets_v109
    WHEN CAST(NEW.payload AS TEXT) LIKE '%490044468%' BEGIN SELECT RAISE(ABORT,'retry'); END`); err != nil {
		t.Fatal(err)
	}
	raid.At = before
	raid.Key = "raid"
	if _, err = s.RecordRomeo567(ctx, id, raid); err == nil {
		t.Fatal("milestone was not atomic")
	}
	status(id, before, "攻坚0/1", "计入3/4", "累计3/12")
	if _, err = s.db.Exec("DROP TRIGGER fail_romeo"); err != nil {
		t.Fatal(err)
	}
	record(id, before, raid, "raid", 10413522, 490044468)
	record(other.ID, before, raid, "raid", 10413522)
	status(other.ID, before, "攻坚1/1", "军团0/1", "计入4/4", "累计4/12")
	letters, err := s.PendingCNMail(ctx, id, true)
	if err != nil || len(letters) != 4 || letters[0].Attachment.Count != 15 || letters[1].Attachment.Count != 30 || letters[2].Attachment.Count != 5 || letters[3].Attachment.Count != 1 {
		t.Fatal(letters, err)
	}
	if err = s.ClaimCNMail(ctx, id, []uint64{letters[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	status(id, reset, "攻坚0/1", "太初之路0/50", "计入0/4", "累计4/12")
	record(id, reset, raid, "raid")
	raid.Raid, legion.Legion = 14, 107
	for week := 1; week <= 3; week++ {
		at := reset.AddDate(0, 0, 7*(week-1))
		key := fmt.Sprint(week)
		record(id, at, raid, "attack"+key, 10413522)
		record(id, at, legion, "legion"+key, 10421371)
		record(other.ID, at, raid, "attack"+key, 10413522)
		want := []uint32{10421371}
		if week == 1 {
			want = append(want, 490044487)
		}
		if week == 2 {
			want = append(want, 490044488)
		}
		record(other.ID, at, legion, "legion"+key, want...)
	}
	status(id, reset.AddDate(0, 0, 14), "计入4/4", "累计12/12")
	letters, err = s.PendingCNMail(ctx, other.ID, true)
	if err != nil || len(letters) != 10 || letters[4].Attachment.Template != 490044487 || letters[4].Attachment.Count != 3 || letters[7].Attachment.Template != 490044488 {
		t.Fatal(letters, err)
	}
}

func TestRomeo567RejectsNonSettlements(t *testing.T) {
	for _, e := range []MiracleNoteEvent{
		{Dungeon: catalog.PrimevalRoadDungeonID},
		{Dungeon: catalog.PrimevalRoadDungeonID, Acquired: []catalog.Item{{ID: 1}}, CarnivalEvent: CarnivalEvent{PrimevalClear: true}},
		{Conquest: 32, CarnivalEvent: CarnivalEvent{ConquestClear: true}},
		{Legion: 105, CarnivalEvent: CarnivalEvent{LegionClear: true}},
		{Raid: 13, CarnivalEvent: CarnivalEvent{RaidClear: true}},
		{Raid: 15, CarnivalEvent: CarnivalEvent{LegionClear: true, RaidClear: true}},
		{Raid: 15, CarnivalEvent: CarnivalEvent{Chat: "罗米奥", RaidClear: true}},
	} {
		if romeo567Mission(e) >= 0 {
			t.Fatal(e)
		}
	}
}

func TestRomeo567Script(t *testing.T) {
	p := os.Getenv("DNF_TEST_567_CACHE")
	if p == "" {
		p = "../../catalogs/cn-permanent/local-activities-56715.db"
	}
	a, err := pvf.OpenInspectionCache(p)
	if os.IsNotExist(err) {
		t.Skip("set DNF_TEST_567_CACHE to the local CN 56.7.15 activity cache")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ts, err := a.Tokens("live/event/chn/2026/1210_romeospec/lightspecevent.evt")
	if err != nil {
		t.Fatal(err)
	}
	var index int
	var weekly, account bool
	var kind string
	var conditions []int32
	var goal, limit int
	var gift, count uint32
	for i, v := range ts {
		switch v.Text {
		case "[spec info]":
			weekly, account = false, false
			kind, goal, limit, gift, count = "", 0, 0, 0, 0
			conditions = nil
		case "[id]":
			if int(ts[i+1].Value) != index {
				t.Fatal("bad order")
			}
		case "[weekly reset spec]":
			weekly = true
		case "[account spec]":
			account = true
		case "[type]":
			kind = ts[i+1].Text
		case "[condition]":
			if ts[i+1].Text != "==" {
				t.Fatal("condition changed")
			}
			conditions = append(conditions, ts[i+2].Value)
		case "[goal]":
			goal = int(ts[i+1].Value)
		case "[weekly limit count]":
			limit = int(ts[i+1].Value)
		case "[reward]":
			gift, count = uint32(ts[i+1].Value), uint32(ts[i+2].Value)
		case "[/spec info]":
			wantKind := "Clear Mission"
			wantLimit := 4
			wantConditions := []int32{0, 1, 2, 3}
			if index < 4 {
				wantKind = []string{"Clear Dungeon", "Clear JoongCheon Higher Dungeon", "Clear Legion Dungeon", "Clear Raid"}[index]
				wantLimit = 0
				wantConditions = [][]int32{{400002340}, nil, {106, 107}, {14, 15}}[index]
			}
			r := romeo567Rewards[index]
			if weekly != (index < 4) || account != (index == 0 || index >= 4) || limit != wantLimit || kind != wantKind || !slices.Equal(conditions, wantConditions) || goal != romeo567Goals[index] || gift != r.Template || count != r.Count {
				t.Fatal("unexpected script mission", index)
			}
			path := fmt.Sprintf("stackable/490044001/chn_%d.stk", gift)
			if gift < 490000000 {
				path = fmt.Sprintf("stackable/%d/%d.stk", gift/1000*1000+1, gift)
			}
			item, err := catalog.ReadScript(a, path)
			if err != nil {
				t.Fatal(err)
			}
			if tokens := catalog.SectionTokens(item, "[stackable type]"); len(tokens) != 2 || tokens[0].Text != r.Kind {
				t.Fatal("reward kind", index)
			}
			if tokens := catalog.SectionTokens(item, "[stack limit]"); len(tokens) > 0 && uint32(tokens[0].Value) != r.StackLimit {
				t.Fatal("stack limit", index)
			}
			index++
		}
	}
	if index != len(romeo567Rewards) {
		t.Fatal(index)
	}
}
