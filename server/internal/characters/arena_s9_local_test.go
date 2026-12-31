package characters

import (
	"os"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

func TestArenaS9ChannelWeeklyAndReceipt(t *testing.T) {
	ctx := t.Context()
	s, role := cnMailStore(t)
	other, err := s.Create(ctx, "Arena", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	reset := time.Date(2026, 12, 31, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))
	prev := reset.Add(-time.Second)
	check := func(id int64, channel uint32, at time.Time, want bool) {
		t.Helper()
		if ok, err := s.ArenaS9Login(ctx, id, channel, at); ok != want || err != nil {
			t.Fatal(id, channel, at, ok, err)
		}
	}
	check(role, 22, prev, false)
	check(role, 121, prev, false)
	check(role, 8, prev, true)
	mail, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(mail) != 1 || mail[0].Attachment.Template != 490044318 || mail[0].Attachment.Count != 1 || mail[0].Attachment.Kind != "[booster]" {
		t.Fatal(mail, err)
	}
	if err = s.ClaimCNMail(ctx, role, []uint64{mail[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = s.db.QueryRow(`SELECT quantity FROM stackable_items WHERE character_id=? AND template=?`, role, arenaS9Gift).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
	check(other.ID, 137, prev, false)
	check(role, 13, prev, false)
	check(other.ID, 138, reset, true)
	check(role, 8, prev, false)
	check(role, 8, reset, false)
	if mail, err = s.PendingCNMail(ctx, other.ID, true); err != nil || len(mail) != 1 {
		t.Fatal(mail, err)
	}
	if mail, err = s.PendingCNMail(ctx, role, true); err != nil || len(mail) != 0 {
		t.Fatal(mail, err)
	}
}

func TestArenaS9RollbackBeforeRetry(t *testing.T) {
	ctx := t.Context()
	s, role := cnMailStore(t)
	now := time.Now()
	if _, err := s.db.Exec(`CREATE TRIGGER fail_arena BEFORE INSERT ON mail_assets_v109 BEGIN SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ArenaS9Login(ctx, role, 137, now); ok || err == nil {
		t.Fatal(ok, err)
	}
	if mails, err := s.Mails(ctx, role); err != nil || len(mails) != 0 {
		t.Fatal(mails, err)
	}
	if _, err := s.db.Exec(`DROP TRIGGER fail_arena`); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.ArenaS9Login(ctx, role, 13, now); !ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestArenaS9LocalScript(t *testing.T) {
	a, err := pvf.OpenScriptCache("../../catalogs/cn-permanent/local-activities-56515.db")
	if os.IsNotExist(err) {
		t.Skip("requires 56.5.15 activity export")
	}
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	ts, err := a.Tokens("live/event/chn/2026/1126_arena_s9_event/arena_s9_event.evt")
	if err != nil {
		t.Fatal(err)
	}
	var weekly, account, move, goal, reward bool
	var channels = make(map[uint32]bool)
	for i, tok := range ts {
		if tok.Text == "[/spec info]" {
			break
		}
		switch tok.Text {
		case "[account spec]":
			account = true
		case "[weekly reset spec]":
			weekly = true
		case "[type]":
			move = ts[i+1].Text == "Move Channel"
		case "[condition]":
			channel := uint32(ts[i+2].Value)
			if ts[i+1].Text != "==" || !arenaS9Channel(channel) {
				t.Fatal("unexpected arena channel", channel)
			}
			channels[channel] = true
		case "[goal]":
			goal = ts[i+1].Value == 1
		case "[reward]":
			reward = uint32(ts[i+1].Value) == arenaS9Gift && ts[i+2].Value == 1
		}
	}
	if !weekly || !account || !move || !goal || !reward || len(channels) != 4 {
		t.Fatal("unexpected arena spec")
	}
	items, err := a.Tokens("stackable/490044001/chn_490044318.stk")
	if err != nil {
		t.Fatal(err)
	}
	for i, tok := range items {
		if tok.Text == "[stackable type]" && items[i+1].Text == "[booster]" {
			return
		}
	}
	t.Fatal("arena reward kind mismatch")
}
