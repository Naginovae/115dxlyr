package characters

import (
	"testing"
	"time"
)

func TestDestiny3MissionReceipts(t *testing.T) {
	s, a, b, r := destiny3SettlementStore(t)
	now := time.Date(2026, 12, 30, 21, 59, 59, 0, time.UTC)
	ctx := t.Context()
	act := func(role int64, e Destiny3MissionStep) Destiny3Missions {
		t.Helper()
		p, err := s.ProgressDestiny3Missions(ctx, role, now, e)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	claim := func(role int64, id uint32, want int) {
		t.Helper()
		got, err := s.ClaimDestiny3Mission(ctx, role, now, id)
		if err != nil || !got.Claimed[id] || got.Mailed != want {
			t.Fatal(id, got, err)
		}
	}
	if p := act(a, Destiny3MissionStep{}); p.Mailed != 0 || p.Claimed[0] || p.Progress[4] != 1 {
		t.Fatal(p)
	}
	claim(a, 0, 1)
	claim(b, 0, 0)
	if p, err := s.ClaimDestiny3Mission(ctx, b, now, 1); err != nil || p.Mailed != 0 || p.Claimed[1] {
		t.Fatal("incomplete mission", p, err)
	}
	if p := act(b, Destiny3MissionStep{}); p.Mailed != 0 || !p.Claimed[0] {
		t.Fatal("login repeated", p)
	}
	if _, err := s.SettleDestiny3(ctx, a, "recorded", 1, 600, now, r); err != nil {
		t.Fatal(err)
	}
	act(a, Destiny3MissionStep{Run: "recorded", Choice: true})
	act(a, Destiny3MissionStep{Run: "recorded", Node: 3, Shop: 108, Hell: true})
	act(a, Destiny3MissionStep{Run: "recorded", Node: 3, Choice: true})
	if p := act(a, Destiny3MissionStep{Run: "recorded", Node: 3, Shop: 216, Hell: true}); p.Progress[3] != 108 || p.Progress[2] != 2 || p.Progress[6] != 1 || p.Progress[8] != 600 {
		t.Fatal(p)
	}
	act(a, Destiny3MissionStep{Run: "recorded", Node: 5, Shop: 216, Chest: true})
	last := Destiny3MissionStep{Run: "recorded", Node: 5, Choice: true}
	if p := act(a, last); p.Mailed != 0 || p.Progress != [10]uint16{1, 1, 3, 200, 4, 1, 1, 0, 600, 0} {
		t.Fatal(p)
	}
	for id := uint32(1); id <= 4; id++ {
		claim(a, id, 1)
		claim(b, id, 0)
	}
	if p := act(a, last); p.Mailed != 0 || !p.Claimed[4] {
		t.Fatal(p)
	}
	now = now.Add(time.Second)
	if p := act(b, last); p.Mailed != 0 || p.Progress != [10]uint16{1, 0, 0, 0, 1, 1, 1, 0, 600, 0} {
		t.Fatal("reset or replay", p)
	}
	claim(b, 0, 1)
	var count int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM mail_text_v106 WHERE request_key LIKE 'attendance:%:destiny3-mission:%'").Scan(&count); err != nil || count != 6 {
		t.Fatal(count, err)
	}
	for _, v := range destiny3Prizes {
		if !(CNMail{Attachment: v}).Supported() {
			t.Fatal("uncollectable", v)
		}
	}
}
