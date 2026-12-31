package characters

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

var carnivalThursday = time.Date(2026, 12, 31, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))

func recordCarnival(t *testing.T, s *Store, role int64, e CarnivalEvent, want ...uint32) {
	t.Helper()
	got, err := s.RecordCarnival(t.Context(), role, e)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%+v: got %v, err=%v, want %v", e, got, err, want)
	}
}

func TestCarnivalGoalsReceiptsAndMail(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"你好", "葫芦 1", "/彩莲花 1", "DNFU 嘉年华，我们明年见！ 1"} {
		if IsCarnivalCommand(v) {
			t.Fatalf("unexpected command %s", v)
		}
	}
	if !IsCarnivalCommand(" /彩莲 1 2 ") || !IsCarnivalCommand("嘉年华") || !IsCarnivalCommand(carnivalSlogan) {
		t.Fatal("command not routed")
	}
	e := CarnivalEvent{At: carnivalThursday, Key: "a", Chat: carnivalSlogan, OnlineSeconds: 1799, Fatigue: 155, PrimevalClear: true, ConquestClear: true, WeeklyMissions: 3}
	recordCarnival(t, s, role, e, 490044387)
	recordCarnival(t, s, role, e)
	e.Key = "b"
	e.OnlineSeconds, e.Fatigue, e.WeeklyMissions, e.RaidClear = 1, 1, 1, true
	recordCarnival(t, s, other.ID, e, 490044379, 490044381, 490044382, 490044383, 490044386)
	for i := 3; i <= 5; i++ {
		e.Key = fmt.Sprint(i)
		var want []uint32
		if i == 5 {
			want = []uint32{490044380}
		}
		recordCarnival(t, s, role, e, want...)
	}
	inbox, err := s.PendingCNMail(ctx, other.ID, true)
	if err != nil || len(inbox) != 5 {
		t.Fatal(inbox, err)
	}
	var ids []uint64
	for _, m := range inbox {
		ids = append(ids, m.ID)
	}
	if err = s.ClaimCNMail(ctx, other.ID, ids, true); err != nil {
		t.Fatal(err)
	}
	e.Key = "post-claim"
	recordCarnival(t, s, other.ID, e)
	if got, err := s.PendingCNMail(ctx, other.ID, true); err != nil || len(got) != 0 {
		t.Fatal("reissued rewards", got, err)
	}
	status, err := s.CarnivalStatus(ctx, role, e.At, "/嘉年华")
	if err != nil || !strings.Contains(status, "太初5/5") || !strings.Contains(status, "葫芦首关0/1") {
		t.Fatal(status, err)
	}
}

func TestCalabashChoiceRetriesAndLevel(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	at := carnivalThursday
	deny := func(key, text string) {
		t.Helper()
		_, err := s.RecordCarnival(ctx, role, CarnivalEvent{At: at, Key: key, Chat: text})
		var input *CarnivalInputError
		if !errors.As(err, &input) {
			t.Fatalf("%s: %v", text, err)
		}
	}
	level := func(n int) {
		t.Helper()
		if _, err := s.db.Exec("UPDATE characters SET level=? WHERE id=?", n, role); err != nil {
			t.Fatal(err)
		}
	}
	level(14)
	low := CarnivalEvent{At: at, Key: "1", ProperClear: true}
	recordCarnival(t, s, role, low)
	deny("2", "/彩莲 1")
	level(15)
	recordCarnival(t, s, role, low)
	recordCarnival(t, s, role, CarnivalEvent{At: at, Key: "3", ProperClear: true})
	deny("4", "彩莲 1")
	recordCarnival(t, s, role, CarnivalEvent{At: at, Key: "5", ProperClear: true})
	for _, bad := range []string{"彩莲 3 3", "/彩莲 1 8", "/彩莲 0", "/彩莲 abc", "/彩莲 1 2 3", "/嘉年华 1"} {
		deny("bad", bad)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER carnival_stop BEFORE INSERT ON mail_assets_v109 WHEN (SELECT count(*) FROM mail_assets_v109)=1 BEGIN SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatal(err)
	}
	pick := CarnivalEvent{At: at, Key: "6", Chat: "/彩莲 3 1"}
	if _, err := s.RecordCarnival(ctx, role, pick); err == nil {
		t.Fatal("missing second attachment accepted")
	}
	if got, err := s.Mails(ctx, role); err != nil || len(got) > 0 {
		t.Fatal(got, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER carnival_stop"); err != nil {
		t.Fatal(err)
	}
	recordCarnival(t, s, role, pick, 490044425, 490044423)
	recordCarnival(t, s, role, pick)
	deny("7", "/彩莲 2")
	at = at.Add(24 * time.Hour)
	deny("8", "/彩莲 2")
	for _, key := range []string{"9", "10"} {
		recordCarnival(t, s, role, CarnivalEvent{Key: key, At: at, ProperClear: true})
	}
	deny("11", "/彩莲 2 1")
	recordCarnival(t, s, role, CarnivalEvent{At: at, Key: "12", Chat: "彩莲 2"}, 490044424)
}

func TestCalabashWeeklyCycleAndCarnivalMilestone(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	if _, err := s.db.Exec("UPDATE characters SET level=115"); err != nil {
		t.Fatal(err)
	}
	for week := 0; week < 5; week++ {
		start := carnivalThursday.AddDate(0, 0, week*7)
		for day, cmd := range []string{"彩莲 1 2", "彩莲 3 4", "彩莲 5 6", "彩莲 7"} {
			at := start.AddDate(0, 0, day)
			for _, op := range []string{"a", "b"} {
				recordCarnival(t, s, role, CarnivalEvent{At: at, Key: at.String() + op, ProperClear: true})
			}
			id := uint32(490044423 + day*2)
			want := []uint32{id, id + 1}
			if day == 3 {
				want[1] = 490044430 + uint32(week%4)
				if week == 1 {
					want = append(want, 490044378)
				}
			}
			recordCarnival(t, s, role, CarnivalEvent{At: at, Key: at.String() + "c", Chat: cmd}, want...)
		}
		before := start.AddDate(0, 0, 7).Add(-time.Second)
		status, err := s.CarnivalStatus(ctx, role, before, "彩莲")
		if err != nil || !strings.Contains(status, "已集齐") {
			t.Fatal(status, err)
		}
		status, err = s.CarnivalStatus(ctx, role, before.Add(time.Second), "彩莲")
		if err != nil || !strings.Contains(status, "1红") || !strings.Contains(status, "0/2") {
			t.Fatal(status, err)
		}
	}
}

func TestCalabashStageRequiresOrderedTrustedVictories(t *testing.T) {
	s, role := cnMailStore(t)
	e := CarnivalEvent{At: carnivalThursday, Key: "stage", CalabashStage: 2}
	if _, err := s.RecordCarnival(t.Context(), role, e); err == nil {
		t.Fatal("skipped first stage")
	}
	e.CalabashStage = 1
	recordCarnival(t, s, role, e, 490044447, 490044383)
	recordCarnival(t, s, role, e)
	e.Key = "another"
	recordCarnival(t, s, role, e)
	for i := 2; i <= 16; i++ {
		e.CalabashStage, e.Key = i, fmt.Sprintf("stage:%d", i)
		recordCarnival(t, s, role, e, calabashStagePrize(i).item)
	}
	mail, err := s.PendingCNMail(t.Context(), role, true)
	if err != nil || len(mail) != 17 || mail[3].Attachment.Count != 2 || mail[16].Attachment.Template != 490044456 {
		t.Fatal(mail, err)
	}
}

func TestCarnivalWeeklyAccountCalendar(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	other, err := s.Create(ctx, "Partner", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec("UPDATE characters SET level=100"); err != nil {
		t.Fatal(err)
	}
	// Only two distinct tasks complete this week. Finishing either one
	// again, even on another role, must not count as a third completion.
	start := carnivalThursday
	recordCarnival(t, s, role, CarnivalEvent{At: start, Key: "a", LegionClear: true, RaidClear: true, Fame: 15538}, 490044383)
	recordCarnival(t, s, other.ID, CarnivalEvent{At: start, Key: "b", LegionClear: true, Fame: 27666})
	recordCarnival(t, s, other.ID, CarnivalEvent{At: start, Key: "c", Fatigue: 80, ConquestClear: true})
	recordCarnival(t, s, role, CarnivalEvent{At: start, Key: "d", Fatigue: 76}, 490044381)
	check := func(at time.Time, cmd, want string) {
		t.Helper()
		got, err := s.CarnivalStatus(ctx, other.ID, at, cmd)
		if err != nil || !strings.Contains(got, want) {
			t.Fatalf("got %s, %v want %s", got, err, want)
		}
	}
	next := start.AddDate(0, 0, 7)
	check(next.Add(-time.Second), "嘉年华 周常", "征讨1/2")
	check(next.Add(-time.Second), "嘉年华 周常", "攻坚未完成")
	check(next, "/嘉年华 周常", "征讨0/2")
	check(next, "嘉年华", "每周畅玩2/4")
	recordCarnival(t, s, role, CarnivalEvent{At: next, Key: "a", LegionClear: true, Fame: 30000})
	check(next, "嘉年华", "每周畅玩2/4")
	recordCarnival(t, s, other.ID, CarnivalEvent{At: next, Key: "e", RaidClear: true, Fame: 27666})
	recordCarnival(t, s, role, CarnivalEvent{At: next, Key: "f", ConquestClear: true}, 490044382)
	recordCarnival(t, s, other.ID, CarnivalEvent{At: next, Key: "g", ConquestClear: true}, 490044386)
	recordCarnival(t, s, role, CarnivalEvent{At: next, Key: "h", LegionClear: true, Fame: 30000})
	check(next, "嘉年华", "每周畅玩4/4")
}

func TestCarnivalWeeklyFameAndLevel(t *testing.T) {
	var w carnivalWeek
	if n := w.advance(CarnivalEvent{Fame: 100000, LegionClear: true, Fatigue: 156}, 99); n != 0 || w != (carnivalWeek{}) {
		t.Fatal(w)
	}
	if n := w.advance(CarnivalEvent{Fame: 15537, LegionClear: true}, 100); n != 0 || w.Legion {
		t.Fatal(w)
	}
	if n := w.advance(CarnivalEvent{Fame: 27665, LegionClear: true, ConquestClear: true}, 100); n != 1 || w.Conquests != 0 {
		t.Fatal(w)
	}
	if n := w.advance(CarnivalEvent{Fame: 27666, ConquestClear: true}, 100); n != 0 || w.Conquests != 1 {
		t.Fatal(w)
	}
}

func TestCarnivalLocalScriptParity(t *testing.T) {
	a, err := pvf.OpenScriptCache("../../catalogs/cn-permanent/local-activities-56515.db")
	if os.IsNotExist(err) {
		t.Skip("local 56.5.15 event catalog unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	const base = "live/event/chn/2026/1126_"
	table := func(path string) map[string][]uint32 {
		t.Helper()
		c, err := a.CachedCompiledTable(base + path)
		if err != nil {
			t.Fatal(err)
		}
		out := make(map[string][]uint32)
		for _, r := range c.Records {
			for _, cell := range r.Cells {
				if cell.Type == 3 {
					out[r.Name] = append(out[r.Name], uint32(cell.Byte))
				} else if cell.Type == 4 || cell.Type == 5 {
					out[r.Name] = append(out[r.Name], uint32(cell.Number))
				}
			}
		}
		return out
	}
	att := table("calabash_attendance/chn_calabashattendance.ctp")
	for k, v := range map[string]uint32{"[level limit]": calabashMinLevel, "[proper dungeon clear count]": calabashProperGoal, "[daily select count]": calabashDailyLimit, "[attendance max]": calabashSlots, "[cycle repeat]": 1, "[complete reward claim]": 1} {
		if !slices.Equal(att[k], []uint32{v}) {
			t.Errorf("%s: %v", k, att[k])
		}
	}
	var slots, weeks []uint32
	for i := uint32(0); i < calabashSlots; i++ {
		slots = append(slots, i, calabashFirstSlot+i, 1)
	}
	for i := uint32(0); i < calabashWeeks; i++ {
		weeks = append(weeks, i+1, calabashFirstWeekly+i, 1)
	}
	if !slices.Equal(att["[attendance reward by slot]"], slots) || !slices.Equal(att["[weekly complete reward]"], weeks) {
		t.Fatal("attendance reward mismatch")
	}
	game := table("calabash_minigame/chn_calabashminigame.ctp")
	stages := game["[stage list]"]
	if len(stages) != len(calabashStages)*12 || !slices.Equal(game["[reward]"], []uint32{490044456, 1}) {
		t.Fatal("stage list mismatch")
	}
	for i, p := range calabashStages {
		if stages[12*i] != uint32(i+1) || stages[12*i+8] != p.item || stages[12*i+9] != p.count {
			t.Fatalf("stage %d mismatch", i+1)
		}
	}
	tokens, err := a.Tokens(base + "specialmission/specialmission.evt")
	if err != nil {
		t.Fatal(err)
	}
	idx := -1
	for i, tok := range tokens {
		switch tok.Text {
		case "[index]":
			idx++
			if idx >= len(carnivalMissions) || int(tokens[i+1].Value) != idx {
				t.Fatal("mission index mismatch")
			}
		case "[goal count]":
			if int(tokens[i+1].Value) != carnivalMissions[idx].goal {
				t.Fatalf("goal %d mismatch", idx)
			}
		case "[reward]":
			if uint32(tokens[i+1].Value) != carnivalMissions[idx].item || tokens[i+2].Value != 1 {
				t.Fatalf("reward %d mismatch", idx)
			}
		}
	}
	if idx != len(carnivalMissions)-1 {
		t.Fatal("incomplete missions")
	}
}
