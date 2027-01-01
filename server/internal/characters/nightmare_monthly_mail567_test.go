package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestNightmareMonthlyMail567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("requires current PVF")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ReadNightmareMonthlyRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	rr, e := catalog.ImportConquest(a)
	if e != nil {
		t.Fatal(e)
	}
	rule := rr[32]
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	cn := time.FixedZone("CN", 8*3600)
	at := time.Date(2026, 12, 31, 12, 0, 0, 0, cn)
	boundary := time.Date(2027, 1, 1, 6, 0, 0, 0, cn)
	mk := func(key string, elapsed int64) NightmareScoreRecord {
		t.Helper()
		if _, e = s.ChargeConquestEntry(ctx, role, key, ConquestAdmission{Content: 32, CounterDungeon: 100004530}, at); e != nil {
			t.Fatal(e)
		}
		n, e := s.BeginNightmareAttempt(ctx, role, key, 100004531, at)
		if e != nil {
			t.Fatal(e)
		}
		v, e := s.SettleNightmareKnown(ctx, role, NightmareRecoveryUse{Run: key, Attempt: n}, rule, 100004531, 1, elapsed, 0, at.Add(time.Duration(elapsed)*time.Millisecond))
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	first := mk("known-unverified", 12953)
	better := mk("verified-fixture", 20000)
	resolve := func(id uint32) (MailAttachment, error) {
		switch id {
		case 10407666:
			return MailAttachment{Template: id, Kind: "[material]", StackLimit: 1000}, nil
		case 10407670, 10407669:
			return MailAttachment{Template: id, Kind: "[waste]", StackLimit: 1}, nil
		case 10407725:
			return MailAttachment{Template: id, Kind: "[booster]", StackLimit: 1}, nil
		}
		return MailAttachment{}, fmt.Errorf("missing authored reward")
	}
	deliver := func(now time.Time, town bool) NightmareMonthlyResult567 {
		t.Helper()
		v, e := s.DeliverNightmareMonthlyRoleMail567(ctx, rule, rules, role, now, town, resolve)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	if v := deliver(boundary.Add(-time.Second), true); v.Delivered != 0 {
		t.Fatal("early reward", v)
	}
	if v := deliver(boundary, false); v.Delivered != 0 {
		t.Fatal("outside Seria reward", v)
	}
	if v := deliver(boundary, true); !v.Blocked || v.Delivered != 0 {
		t.Fatal("unverified scores qualified", v)
	}
	// Test fixtures explicitly seed future independently-authenticated evidence.
	// Production known-score path cannot write this table.
	if _, e = s.db.ExecContext(ctx, `INSERT INTO nightmare_rank_evidence567 VALUES(?,?,?,?,1,1)`, role, better.Run, 1, -40); e != nil {
		t.Fatal(e)
	}
	if v := deliver(boundary, true); !v.Blocked || v.Delivered != 0 {
		t.Fatal("unverified competitor silently omitted", v)
	}
	wrong := first
	wrong.Time--
	if e = s.ExcludeNightmareScore567(ctx, wrong, 1, "reviewed anomaly"); e == nil {
		t.Fatal("wrong anomaly identity accepted")
	}
	if e = s.ExcludeNightmareScore567(ctx, first, 1, "reviewed anomaly"); e != nil {
		t.Fatal(e)
	}
	if e = s.ExcludeNightmareScore567(ctx, first, 1, "reviewed anomaly"); e != nil {
		t.Fatal(e)
	}
	rank, e := s.NightmareKnownScores(ctx, first.Period, 100004531)
	if e != nil || len(rank) != 1 || rank[0] != better {
		t.Fatal("excluded score still projected", rank, e)
	}
	if v := deliver(boundary, true); v.Blocked || v.Rank != 1 || v.Population != 1 || v.Delivered != 3 {
		t.Fatal("verified closed-month reward", v)
	}
	if v := deliver(boundary.Add(time.Second), true); v.Delivered != 0 {
		t.Fatal("duplicate reward", v)
	}
	mail, e := s.PendingCNMail(ctx, role, true)
	if e != nil || len(mail) != 3 {
		t.Fatal("expected three distinct rewards", len(mail), e)
	}
	for _, v := range []struct {
		rank, pop, count int
		extra            bool
	}{{1, 99, 70, true}, {2, 99, 40, true}, {10, 99, 40, true}, {11, 99, 30, false}, {31, 99, 25, false}, {1, 100, 70, true}, {2, 100, 40, true}, {11, 100, 30, false}, {31, 100, 25, false}, {2, 200, 70, true}, {3, 200, 40, true}} {
		p, e := nightmareAwardItems567(rules, 100004530, v.rank, v.pop)
		if e != nil || int(p[0].Count) != v.count || (len(p) == 3) != v.extra {
			t.Fatalf("tier %v rewards=%v error=%v", v, p, e)
		}
	}
}
