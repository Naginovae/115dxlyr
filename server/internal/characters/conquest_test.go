package characters

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestConquestEntryAtomicAndReplay(t *testing.T) {
	s, role := dungeonEntryStore(t, 40)
	ctx := t.Context()
	now := time.Date(2026, 12, 30, 21, 59, 59, 0, time.UTC)
	a := ConquestAdmission{Content: 31, CounterDungeon: 100004520, Fatigue: 30, WeeklyEntries: 1,
		Costs: []DungeonEntryCost{{Amount: 2, Alternatives: []DungeonEntryMaterial{{Template: 10362432}}}}}
	var denied *DungeonEntryDenied
	if _, err := s.ChargeConquestEntry(ctx, role, "first", a, now); !errors.As(err, &denied) {
		t.Fatal(err)
	}
	if n, r, err := s.ConquestRemaining(ctx, role, a, now); err != nil || n != 1 || r != 2 {
		t.Fatal(n, r, err)
	}
	if _, err := s.db.Exec("INSERT INTO stackable_items VALUES(?,121,10362432,8)", role); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckConquestEntry(ctx, role, a, now); err != nil {
		t.Fatal(err)
	}
	if receipt, err := s.ChargeConquestEntry(ctx, role, "first", a, now); err != nil || !receipt.Charged || receipt.Spent != 30 || len(receipt.Items) != 1 || receipt.Items[0].Quantity != 6 {
		t.Fatal(receipt, err)
	}
	b := a
	b.CounterDungeon++
	if _, err := s.ChargeConquestEntry(ctx, role, "first", b, now); err == nil {
		t.Fatal("reused a paid run for another dungeon")
	}
	if n, _, err := s.ConquestRemaining(ctx, role, b, now); err != nil || n != 0 {
		t.Fatal("weekly rotation entry count", n, err)
	}
	later := now.Add(time.Second)
	if n, _, err := s.ConquestRemaining(ctx, role, a, later); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if r, err := s.ChargeConquestEntry(ctx, role, "first", a, later); err != nil || r.Charged || r.Used != 30 || len(r.Items) != 0 {
		t.Fatal(r, err)
	}
	if _, err := s.ChargeConquestEntry(ctx, role, "second", a, later); !errors.As(err, &denied) {
		t.Fatal("partial fatigue accepted", err)
	}
	if n, _, err := s.ConquestRemaining(ctx, role, a, later); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	b.Fatigue = 10
	if r, err := s.ChargeConquestEntry(ctx, role, "second", b, later); err != nil || r.Spent != 10 || r.Items[0].Quantity != 4 {
		t.Fatal(r, err)
	}
}

func TestConquestSharedRewardAndChallenge(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	now := time.Date(2026, 12, 31, 21, 59, 59, 0, time.UTC)
	rules := []ConquestAdmission{
		{Content: 24, CounterDungeon: 100004137, WeeklyEntries: 1, WeeklyRewards: 1},
		{Content: 25, CounterDungeon: 100004131, WeeklyEntries: 1, WeeklyRewards: 1},
		{Content: 36, CounterDungeon: 100003630, WeeklyEntries: 1, WeeklyRewards: 1},
		{Content: 32, CounterDungeon: 100004530},
		{Content: 32, CounterDungeon: 100004531},
	}
	items := []MailAttachment{{Template: 10362432, Kind: "[material]", Count: 140}, {Template: 100051304, Kind: "[coat]", Count: 1, Equipment: true}}
	if _, _, err := s.SettleConquest(ctx, role, "unknown", items); err == nil {
		t.Fatal("settled without admission")
	}
	for i, a := range rules {
		run := fmt.Sprintf("run-%d", i)
		want := []byte{2, 1, 0, 1, 1}[i]
		if _, r, err := s.ConquestRemaining(ctx, role, a, now); err != nil || r != want {
			t.Fatal(i, r, err)
		}
		if err := s.CheckConquestEntry(ctx, role, a, now); err != nil {
			t.Fatal(i, err)
		}
		if _, err := s.ChargeConquestEntry(ctx, role, run, a, now); err != nil {
			t.Fatal(i, err)
		}
		if i == 0 {
			bad := append(append([]MailAttachment{}, items...), MailAttachment{Template: 10362480, Count: 1, Kind: "[virtual]"})
			if _, _, err := s.SettleConquest(ctx, role, run, bad); err == nil {
				t.Fatal("accepted a carrier")
			}
			if mail, err := s.PendingCNMail(ctx, role, true); err != nil || len(mail) != 0 {
				t.Fatal("partial mail commit", mail, err)
			}
		}
		got, replay, err := s.SettleConquest(ctx, role, run, items)
		if err != nil || replay || (a.Content == 32 || want == 0) && got != nil || a.Content != 32 && want > 0 && !reflect.DeepEqual(got, items) {
			t.Fatal(i, got, replay, err)
		}
		again, replay, err := s.SettleConquest(ctx, role, run, nil)
		if err != nil || !replay || !reflect.DeepEqual(again, got) {
			t.Fatal(i, again, replay, err)
		}
	}
	if n, r, err := s.ConquestRemaining(ctx, role, rules[3], now.Add(time.Second)); err != nil || r != 1 || n != 99 {
		t.Fatal(n, r, err)
	}
	if n, r, err := s.ConquestRemaining(ctx, role, rules[1], now.Add(time.Second)); err != nil || r != 0 || n != 0 {
		t.Fatal(n, r, err)
	}
	mail, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(mail) != 4 {
		t.Fatal(mail, err)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{mail[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	if result, replay, err := s.SettleConquest(ctx, role, "run-0", nil); err != nil || !replay || !reflect.DeepEqual(items, result) {
		t.Fatal(result, replay, err)
	}
	if pending, err := s.PendingCNMail(ctx, role, true); err != nil || len(pending) != 3 {
		t.Fatal(pending, err)
	}
}

func TestConquestConcurrentLimits(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	now := time.Now()
	rule := ConquestAdmission{Content: 24, CounterDungeon: 100004137, WeeklyEntries: 3, Fatigue: 8}
	items := []MailAttachment{{Template: 10362432, Count: 2, Kind: "[material]"}}
	var wg sync.WaitGroup
	for i := 0; i < 9; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			run := fmt.Sprintf("parallel-%d", i)
			_, err := s.ChargeConquestEntry(ctx, role, run, rule, now)
			var denied *DungeonEntryDenied
			if errors.As(err, &denied) {
				return
			}
			if err != nil {
				t.Error(err)
				return
			}
			if _, _, err := s.SettleConquest(ctx, role, run, items); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if used, _, err := s.FatigueState(ctx, role); err != nil || used != 24 {
		t.Fatal(used, err)
	}
	if pending, err := s.PendingCNMail(ctx, role, true); err != nil || len(pending) != 2 {
		t.Fatal(pending, err)
	}
}

func TestConquestZeroCostReopenAndEscrowRollback(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "conquest.db")
	open := func() *Store {
		s, err := Open(path, Policy{InitialFatigue: 8})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		if err = s.OpenGameplay(ctx); err != nil {
			t.Fatal(err)
		}
		if err = s.OpenMail(ctx); err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	role, err := s.Create(ctx, "Free", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	other, err := s.Create(ctx, "Second", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	rule := ConquestAdmission{Content: 31, CounterDungeon: 100004520, WeeklyEntries: 1, WeeklyRewards: 2}
	if _, _, _, err := s.SpendFatigue(ctx, role.ID, "other", 8); err != nil {
		t.Fatal(err)
	}
	if receipt, err := s.ChargeConquestEntry(ctx, role.ID, "free", rule, now); err != nil || receipt.Used != 8 || receipt.Spent != 0 || !receipt.Charged {
		t.Fatal(receipt, err)
	}
	if receipt, err := s.ChargeConquestEntry(ctx, role.ID, "free", rule, now); err != nil || receipt.Used != 8 || receipt.Charged {
		t.Fatal(receipt, err)
	}
	input := []MailAttachment{{Template: 10362432, Count: 5, StackLimit: 2, Kind: "[material]"}, {Template: 100051304, Count: 2, Kind: "[coat]", Equipment: true}}
	if _, _, err = s.SettleConquest(ctx, other.ID, "free", input); err == nil {
		t.Fatal("cross-role settlement succeeded")
	}
	if _, err = s.db.Exec(`CREATE TRIGGER conquest_test_reject BEFORE INSERT ON mail_assets_v109
		WHEN (SELECT count(*) FROM mail_assets_v109)=1 BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.SettleConquest(ctx, role.ID, "free", input); err == nil {
		t.Fatal("failure on second attachment did not abort")
	}
	if _, r, err := s.ConquestRemaining(ctx, role.ID, rule, now); err != nil || r != 2 {
		t.Fatal("quota lost", r, err)
	}
	if pending, err := s.Mails(ctx, role.ID); err != nil || len(pending) != 0 {
		t.Fatal("partial mail commit", pending, err)
	}
	if _, err = s.db.Exec("DROP TRIGGER conquest_test_reject"); err != nil {
		t.Fatal(err)
	}
	// All live sessions use the same Store. The test binary also changes
	// journal mode when a file is opened, so reopen only after Close.
	var wg sync.WaitGroup
	type settlement struct {
		items  []MailAttachment
		replay bool
		err    error
	}
	receipts := make([]settlement, 2)
	for i := range receipts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			receipts[i].items, receipts[i].replay, receipts[i].err = s.SettleConquest(ctx, role.ID, "free", input)
		}()
	}
	wg.Wait()
	if receipts[0].err != nil || receipts[1].err != nil || receipts[0].replay == receipts[1].replay || !reflect.DeepEqual(receipts[0].items, receipts[1].items) {
		t.Fatalf("concurrent duplicate %+v", receipts)
	}
	s.Close()
	s = open()
	items, replay, err := s.SettleConquest(ctx, role.ID, "free", nil)
	if err != nil || !replay || len(items) != 5 || !reflect.DeepEqual(items, receipts[0].items) {
		t.Fatal(items, replay, err)
	}
	pending, err := s.PendingCNMail(ctx, role.ID, true)
	if err != nil || len(pending) != 5 {
		t.Fatal(pending, err)
	}
	var ids []uint64
	for i, count := range []uint32{2, 2, 1, 1, 1} {
		if pending[i].Attachment != items[i] || items[i].Count != count {
			t.Fatal(i, pending[i], items[i])
		}
		ids = append(ids, pending[i].ID)
	}
	if err = s.ClaimCNMail(ctx, role.ID, ids, true); err != nil {
		t.Fatal(err)
	}
	if _, r, err := s.ConquestRemaining(ctx, other.ID, rule, now); err != nil || r != 2 {
		t.Fatal("quota crossed characters", r, err)
	}
}

func TestConquestRealScriptMailRoundTrip(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_CONQUEST_CACHE to the CN conquest script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	courses, err := catalog.ImportConquest(a)
	if err != nil {
		t.Fatal(err)
	}
	pools, err := catalog.ImportConquestLoot(a, courses)
	if err != nil {
		t.Fatal(err)
	}
	for content, c := range courses {
		t.Run(c.Name, func(t *testing.T) {
			s, role := dungeonEntryStore(t, 156)
			ctx := t.Context()
			rule := ConquestAdmission{Content: content, CounterDungeon: c.CounterDungeon, WeeklyEntries: c.WeeklyEntries, WeeklyRewards: c.WeeklyRewards, Fatigue: c.Fatigue}
			if receipt, err := s.ChargeConquestEntry(ctx, role, "cn", rule, time.Now()); err != nil || !receipt.Charged || receipt.Spent != rule.Fatigue {
				t.Fatal(receipt, err)
			}
			pool := pools[content]
			drops, err := pool.RollFor(conquestFirst{}, false, c.Stages[0].DungeonID, 11, 1)
			if err != nil {
				t.Fatal(err)
			}
			var items []MailAttachment
			for _, d := range drops {
				r, ok := pool.Reward(d.Item)
				if !ok {
					t.Fatal(d)
				}
				items = append(items, MailAttachment{Template: d.Item, Count: d.Count, StackLimit: r.StackLimit, Equipment: !r.Stackable, Kind: r.Kind, Durability: r.Durability})
			}
			got, replay, err := s.SettleConquest(ctx, role, "cn", items)
			if err != nil || replay || content != 32 && len(got) == 0 || content == 32 && len(got) != 0 {
				t.Fatal(got, replay, err)
			}
			pending, err := s.PendingCNMail(ctx, role, true)
			if err != nil || len(pending) != len(got) {
				t.Fatal(pending, err)
			}
			var ids []uint64
			for i, m := range pending {
				if m.Attachment != got[i] {
					t.Fatal(i, m, got[i])
				}
				ids = append(ids, m.ID)
			}
			if len(ids) > 0 {
				if err := s.ClaimCNMail(ctx, role, ids, true); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

type conquestFirst struct{}

func (conquestFirst) NextInt(max int64) (int64, error) { return 0, nil }
