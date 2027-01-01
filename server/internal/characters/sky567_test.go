package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestSkyActualAtomic567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SKY_567")
	if p == "" {
		t.Skip("actual source bundle required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.LoadSkyFeature567(a)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("source CTP", r.Rules.Source)
	ctx, s, x, y, z := guildFixture(t)
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,121,10401346,800),(?,122,10422828,1),(?,123,10422826,1)", x.ID, x.ID, x.ID); e != nil {
		t.Fatal(e)
	}
	run := func(role Role, cmd uint16, route byte, count uint32, key string, tm time.Time, fame uint32) (SkyResult567, error) {
		return s.SkyAction567(ctx, role.ID, r, cmd, route, count, key, tm, fame, true, false)
	}
	if _, e = run(x, 2425, 2, 0, "bad", now, 58949); e == nil {
		t.Fatal("fame bypass")
	}
	res, e := run(x, 2425, 2, 0, "start", now, 58950)
	if e != nil || !res.Free || res.State.Remaining != 72000 {
		t.Fatal(res, e)
	}
	replay, e := run(x, 2425, 2, 0, "start", now, 58950)
	if e != nil || !replay.Replay {
		t.Fatal(replay, e)
	}
	if _, e = run(y, 2425, 0, 0, "other", now, 58950); e == nil {
		t.Fatal("account active isolation")
	}
	if st, e := s.SkyState567(ctx, z.ID, r, now); e != nil || st.State != 0 {
		t.Fatal(st, e)
	}
	if _, e = run(y, 2427, 255, 0, "early", now, 0); e == nil {
		t.Fatal("early claim")
	}
	res, e = run(x, 2426, 255, 1, "accel", now, 0)
	if e != nil || res.Used != 1 || res.Reduced != 120 {
		t.Fatal(res, e)
	}
	replay, e = run(x, 2426, 255, 1, "accel", now, 0)
	if e != nil || !replay.Replay {
		t.Fatal(replay, e)
	}
	res, e = run(y, 2427, 255, 0, "claim", now.Add(20*time.Hour), 0)
	if e != nil || len(res.Rewards) < 4 || res.State.State != 0 {
		t.Fatal(res, e)
	}
	replay, e = run(y, 2427, 255, 0, "claim", now.Add(20*time.Hour), 0)
	if e != nil || !replay.Replay {
		t.Fatal(replay, e)
	}
	rows, _, e := s.EventAccountInventory567(ctx, x.ID)
	if e != nil || len(rows) != 1 || rows[0].Template != 10415190 {
		t.Fatal(rows, e)
	}
	res, e = run(x, 2425, 2, 0, "paid", now.Add(20*time.Hour), 58950)
	if e != nil || res.Free {
		t.Fatal(res, e)
	}
	var q uint32
	if e = s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND template=10401346", x.ID).Scan(&q); e != nil || q != 199 {
		t.Fatal(q, e)
	}
	if _, e = run(x, 2426, 255, 9999, "all", now.Add(40*time.Hour-time.Second), 0); e != nil {
		t.Fatal(e)
	}
	res, e = run(x, 2427, 255, 0, "claim2", now.Add(40*time.Hour), 0)
	if e != nil || res.State.State != 0 {
		t.Fatal(res, e)
	}
	res, e = run(x, 2425, 2, 0, "week", now.Add(7*24*time.Hour), 58950)
	if e != nil || !res.Free {
		t.Fatal(res, e)
	}
}
func TestSkyMailboxFallback567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SKY_567")
	if p == "" {
		t.Skip("actual source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.LoadSkyFeature567(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx, s, x, _, _ := guildFixture(t)
	if e = s.OpenMail(ctx); e != nil {
		t.Fatal(e)
	}
	for slot := 65; slot <= 120; slot++ {
		if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,123456,1)", x.ID, slot); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	if _, e = s.SkyAction567(ctx, x.ID, r, 2425, 2, 0, "start", now, 58950, true, false); e != nil {
		t.Fatal(e)
	}
	got, e := s.SkyAction567(ctx, x.ID, r, 2427, 255, 0, "claim", now.Add(20*time.Hour), 0, true, false)
	if e != nil || !got.Mailed || got.State.State != 0 {
		t.Fatal(got, e)
	}
	mails, e := s.Mails(ctx, x.ID)
	if e != nil || len(mails) != 1 || mails[0].Assets.Items[0].Template != 10407640 {
		t.Fatal(mails, e)
	}
	again, e := s.SkyAction567(ctx, x.ID, r, 2427, 255, 0, "claim", now.Add(20*time.Hour), 0, true, false)
	if e != nil || !again.Replay || !again.Mailed {
		t.Fatal(again, e)
	}
	if mails, e = s.Mails(ctx, x.ID); e != nil || len(mails) != 1 {
		t.Fatal(mails, e)
	}
}
func TestSkyMailboxFullKeepsReward567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SKY_567")
	if p == "" {
		t.Skip("actual source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.LoadSkyFeature567(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx, s, x, _, _ := guildFixture(t)
	if e = s.OpenMail(ctx); e != nil {
		t.Fatal(e)
	}
	for slot := 65; slot <= 120; slot++ {
		if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,123456,1)", x.ID, slot); e != nil {
			t.Fatal(e)
		}
	}
	for i := 0; i < 255; i++ {
		if _, e = s.db.Exec("INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'fixture','full',1,1,?)", x.ID, i); e != nil {
			t.Fatal(e)
		}
	}
	now := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	if _, e = s.SkyAction567(ctx, x.ID, r, 2425, 2, 0, "start", now, 58950, true, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.SkyAction567(ctx, x.ID, r, 2427, 255, 0, "claim", now.Add(20*time.Hour), 0, true, false); e == nil {
		t.Fatal("mailbox full accepted")
	}
	st, e := s.SkyState567(ctx, x.ID, r, now.Add(20*time.Hour))
	if e != nil || st.State != 2 {
		t.Fatal(st, e)
	}
	rows, _, e := s.EventAccountInventory567(ctx, x.ID)
	if e != nil || len(rows) != 0 {
		t.Fatal("partial grant", rows, e)
	}
	if _, e = s.db.Exec("UPDATE mail_text_v106 SET state=0 WHERE request_key='0'"); e != nil {
		t.Fatal(e)
	}
	if out, e := s.SkyAction567(ctx, x.ID, r, 2427, 255, 0, "claim", now.Add(20*time.Hour), 0, true, false); e != nil || !out.Mailed || out.State.State != 0 {
		t.Fatal(out, e)
	}
}
