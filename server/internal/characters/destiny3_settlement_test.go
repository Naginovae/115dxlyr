package characters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func destiny3SettlementStore(t *testing.T) (*Store, int64, int64, *catalog.Destiny3Rewards) {
	t.Helper()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.OpenGameplay(t.Context()); err != nil {
		t.Fatal(err)
	}
	create := func(name string) int64 {
		r, err := s.Create(t.Context(), name, 0, make([]byte, 12))
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	return s, create("Dawn"), create("Twilight"), destiny3SettlementRewards()
}

func destiny3SettlementRewards() *catalog.Destiny3Rewards {
	rewards := &catalog.Destiny3Rewards{MaxAngel: 50000}
	for i := range rewards.Phases {
		rewards.Phases[i] = catalog.RaidReward{Item: 490043860, Count: 2, Stackable: true, StackLimit: 100, Kind: "[waste]"}
	}
	return rewards
}

func TestDestiny3SettlementProgress(t *testing.T) {
	s, first, second, rewards := destiny3SettlementStore(t)
	ctx := t.Context()
	// 05:59:59 and 06:00:00 at UTC+8, regardless of host timezone.
	now := time.Date(2026, 12, 29, 21, 59, 59, 0, time.UTC)
	tomorrow := now.Add(time.Second)
	settle := func(role int64, run string, stages int, score uint32, at time.Time, want Destiny3Settlement) {
		t.Helper()
		got, err := s.SettleDestiny3(ctx, role, run, stages, score, at, rewards)
		if err != nil || got != want {
			t.Fatalf("run %s stage %d: %+v, want %+v, %v", run, stages, got, want, err)
		}
	}
	settle(first, "a", 1, 600, now, Destiny3Settlement{Paid: [5]bool{true}, Points: 600, Total: 600})
	settle(first, "a", 1, 600, now, Destiny3Settlement{Duplicate: true, Total: 600})
	if _, err := s.SettleDestiny3(ctx, first, "a", 1, 650, now, rewards); err == nil {
		t.Fatal("credited points without new stage")
	}
	if _, err := s.SettleDestiny3(ctx, second, "a", 2, 1500, now, rewards); err == nil {
		t.Fatal("second role took over the first run")
	}
	settle(first, "a", 2, 1500, now, Destiny3Settlement{Paid: [5]bool{1: true}, Points: 900, Total: 1500})
	settle(second, "b", 2, 1400, now, Destiny3Settlement{Points: 1400, Total: 2900})
	if status, err := s.Destiny3Status(ctx, second, now); err != nil || status != (Destiny3Settlement{Paid: [5]bool{true, true}, Total: 2900}) {
		t.Fatal(status, err)
	}
	if status, err := s.Destiny3Status(ctx, first, tomorrow); err != nil || status != (Destiny3Settlement{Total: 2900}) {
		t.Fatal(status, err)
	}
	settle(first, "a", 2, 1500, tomorrow, Destiny3Settlement{Duplicate: true, Total: 2900})
	settle(first, "a", 5, 5000, tomorrow, Destiny3Settlement{Paid: [5]bool{2: true, 3: true, 4: true}, Points: 3500, Total: 6400})
	settle(second, "c", 1, 700, tomorrow, Destiny3Settlement{Paid: [5]bool{true}, Points: 700, Total: 7100})
	if _, err := s.SettleDestiny3(ctx, first, "back", 2, 1500, now, rewards); err == nil {
		t.Fatal("old game day reopened")
	}
	mails, err := s.PendingCNMail(ctx, first, true)
	if err != nil || len(mails) != 5 {
		t.Fatal(mails, err)
	}
	var ids []uint64
	for _, m := range mails {
		a := m.Attachment
		if a.Template != 490043860 || a.Count != 2 || a.Kind != "[waste]" || a.StackLimit != 100 {
			t.Fatalf("wrong mail attachment %+v", a)
		}
		ids = append(ids, m.ID)
	}
	if err := s.ClaimCNMail(ctx, first, ids, true); err != nil {
		t.Fatal(err)
	}
	settle(first, "a", 5, 5000, tomorrow, Destiny3Settlement{Duplicate: true, Total: 7100})
	if pending, err := s.PendingCNMail(ctx, first, true); err != nil || len(pending) != 0 {
		t.Fatal("resent claimed attachment", pending, err)
	}
	if pending, err := s.PendingCNMail(ctx, second, true); err != nil || len(pending) != 1 {
		t.Fatal("wrong reward recipient", pending, err)
	}
}

func TestDestiny3SettlementAtomic(t *testing.T) {
	s, role, other, rewards := destiny3SettlementStore(t)
	ctx := t.Context()
	now := time.Now()
	if err := s.OpenMail(ctx); err != nil {
		t.Fatal(err)
	}
	_, err := s.db.Exec(`CREATE TRIGGER fail_second BEFORE INSERT ON mail_assets_v109
		WHEN (SELECT count(*) FROM mail_assets_v109)=1 BEGIN SELECT RAISE(IGNORE); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.SettleDestiny3(ctx, role, "one", 2, 1300, now, rewards); err == nil {
		t.Fatal("committed missing attachment")
	}
	if pending, err := s.Mails(ctx, role); err != nil || len(pending) != 0 {
		t.Fatal(pending, err)
	}
	if got, err := s.Destiny3Status(ctx, role, now); err != nil || got != (Destiny3Settlement{}) {
		t.Fatal(got, err)
	}
	if _, err = s.db.Exec("DROP TRIGGER fail_second"); err != nil {
		t.Fatal(err)
	}
	legacy := *rewards
	legacy.Phases[0].Item = 490023499
	if _, err := s.SettleDestiny3(ctx, role, "one", 2, 1300, now, &legacy); err == nil {
		t.Fatal("accepted old event chest")
	}
	rewards.MaxAngel = 1400
	got, err := s.SettleDestiny3(ctx, role, "one", 2, 1300, now, rewards)
	if err != nil || got != (Destiny3Settlement{Paid: [5]bool{true, true}, Points: 1300, Total: 1300}) {
		t.Fatal(got, err)
	}
	got, err = s.SettleDestiny3(ctx, role, "one", 3, 2300, now, rewards)
	if err != nil || got.Total != 1400 || got.Points != 100 || !got.Paid[2] {
		t.Fatal(got, err)
	}
	got, err = s.SettleDestiny3(ctx, role, "one", 4, 3500, now, rewards)
	if err != nil || got.Total != 1400 || got.Points != 0 || !got.Paid[3] {
		t.Fatal(got, err)
	}
	if _, err = s.db.Exec("UPDATE characters SET account='other' WHERE id=?", other); err != nil {
		t.Fatal(err)
	}
	if status, err := s.Destiny3Status(ctx, other, now); err != nil || status != (Destiny3Settlement{}) {
		t.Fatal("account leaked", status, err)
	}
}

func TestDestiny3SettlementConcurrentRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settle.sqlite")
	open := func() *Store {
		t.Helper()
		s, err := Open(path, Policy{DailyFatigueReset: &FatigueResetPolicy{Hour: 2, UTCOffsetMinutes: 0}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	ctx := t.Context()
	first := open()
	// Match the test-only connection hook before opening a second handle.
	if _, err := first.db.Exec("PRAGMA journal_mode=MEMORY"); err != nil {
		t.Fatal(err)
	}
	second := open()
	role, err := first.Create(ctx, "Retry", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 30, 1, 59, 59, 0, time.UTC)
	rewards := destiny3SettlementRewards()
	type outcome struct {
		result Destiny3Settlement
		err    error
	}
	done := make(chan outcome, 2)
	for _, s := range []*Store{first, second} {
		go func() {
			got, err := s.SettleDestiny3(ctx, role.ID, "retry", 1, 600, now, rewards)
			done <- outcome{got, err}
		}()
	}
	a, b := <-done, <-done
	if a.err != nil || b.err != nil || a.result.Duplicate == b.result.Duplicate ||
		a.result.Points+b.result.Points != 600 || a.result.Paid[0] == b.result.Paid[0] {
		t.Fatalf("conflicting concurrent settlements %+v %+v", a, b)
	}
	first.Close()
	second.Close()
	reopened := open()
	if mails, err := reopened.PendingCNMail(ctx, role.ID, true); err != nil || len(mails) != 1 {
		t.Fatal(mails, err)
	}
	tomorrow := now.Add(time.Second)
	if got, err := reopened.Destiny3Status(ctx, role.ID, tomorrow); err != nil || got != (Destiny3Settlement{Total: 600}) {
		t.Fatal(got, err)
	}
	if got, err := reopened.SettleDestiny3(ctx, role.ID, "retry", 1, 600, tomorrow, rewards); err != nil ||
		got != (Destiny3Settlement{Total: 600, Duplicate: true}) {
		t.Fatal(got, err)
	}
}

func TestDestiny3SettlementCatalog(t *testing.T) {
	cache := os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if cache == "" {
		t.Skip("set DNF_TEST_DESTINY3_CACHE to the full 2026 event cache")
	}
	a, err := pvf.OpenInspectionCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r, err := catalog.ImportDestiny3Rewards(a)
	if err != nil {
		t.Fatal(err)
	}
	s, role, _, _ := destiny3SettlementStore(t)
	got, err := s.SettleDestiny3(t.Context(), role, "live", 5, 5000, time.Now(), r)
	if err != nil || got.Paid != [5]bool{true, true, true, true, true} {
		t.Fatal(got, err)
	}
	if pending, err := s.PendingCNMail(t.Context(), role, true); err != nil || len(pending) != 5 {
		t.Fatal(pending, err)
	}
}

func TestDestiny3StageQuestAndMail(t *testing.T) {
	s, role, alt, rewards := destiny3SettlementStore(t)
	ctx, now, source := t.Context(), time.Now(), strings.Repeat("d", 64)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(s.OpenQuests(ctx))
	check(s.EnableDestiny3Quests(destiny3QuestCatalog(source)))
	other, err := s.Create(ctx, "Other", 0, make([]byte, 12))
	check(err)
	_, err = s.db.Exec("UPDATE characters SET account='other' WHERE id=?", other.ID)
	check(err)
	for _, id := range []int64{role, alt, other.ID} {
		check(s.AcceptQuest(ctx, id, catalog.Destiny3Clear, source, 1))
	}
	check(s.AcceptQuest(ctx, role, catalog.Destiny3Visit, source, 1))
	remaining := func(id int64, quest uint16, want int) {
		t.Helper()
		var got int
		check(s.db.QueryRow("SELECT remaining FROM quests WHERE character_id=? AND quest_id=? AND source=? AND status='accepted'", id, quest, source).Scan(&got))
		if got != want {
			t.Fatalf("role %d quest %d remaining %d, want %d", id, quest, got, want)
		}
	}
	stage := func(id int64, run string, n int) Destiny3Settlement {
		t.Helper()
		got, err := s.SettleDestiny3Stage(ctx, id, run, n, uint32(n*600), now, rewards, source)
		check(err)
		return got
	}
	for n := 1; n <= 4; n++ {
		got := stage(role, "first", n)
		if !got.Paid[n-1] || got.Points != 600 || got.Total != uint32(600*n) {
			t.Fatal(got)
		}
		remaining(role, catalog.Destiny3Clear, 1)
		if dup := stage(role, "first", n); dup != (Destiny3Settlement{Duplicate: true, Total: got.Total}) {
			t.Fatal(dup)
		}
	}
	// Even a silently suppressed objective write must roll back the final
	// receipt, daily payment, attachment and score together.
	_, err = s.db.Exec(`CREATE TRIGGER block_goal BEFORE UPDATE OF remaining ON quests
		WHEN OLD.quest_id=26587 BEGIN SELECT RAISE(IGNORE); END`)
	check(err)
	if _, err = s.SettleDestiny3Stage(ctx, role, "first", 5, 3000, now, rewards, source); err == nil {
		t.Fatal("settled without crediting accepted quest")
	}
	remaining(role, catalog.Destiny3Clear, 1)
	status, err := s.Destiny3Status(ctx, role, now)
	check(err)
	mails, err := s.PendingCNMail(ctx, role, true)
	check(err)
	if status.Total != 2400 || status.Paid[4] || len(mails) != 4 {
		t.Fatal(status, len(mails))
	}
	_, err = s.db.Exec("DROP TRIGGER block_goal")
	check(err)
	if got := stage(role, "first", 5); !got.Paid[4] || got.Total != 3000 {
		t.Fatal(got)
	}
	remaining(role, catalog.Destiny3Clear, 0)
	remaining(role, catalog.Destiny3Visit, 1)
	remaining(alt, catalog.Destiny3Clear, 1)
	remaining(other.ID, catalog.Destiny3Clear, 1)
	mails, err = s.PendingCNMail(ctx, role, true)
	check(err)
	if len(mails) != 5 {
		t.Fatal("wrong mail count", len(mails))
	}
	var ids []uint64
	for _, mail := range mails {
		if a := mail.Attachment; a.Template != 490043860 || a.Count != 2 || a.Kind != "[waste]" {
			t.Fatal(a)
		}
		ids = append(ids, mail.ID)
	}
	check(s.ClaimCNMail(ctx, role, ids, true))
	items, err := s.Items(ctx, role)
	check(err)
	if len(items) != 1 || items[0].Template != 490043860 || items[0].Quantity != 10 {
		t.Fatal("unexpected claimed items", items)
	}
	_, err = s.FinishQuest(ctx, role, catalog.Destiny3Clear, source, catalog.QuestReward{}, func(uint64) byte { return 1 })
	check(err)
	qs, err := s.Quests(ctx, alt, source)
	check(err)
	if len(qs) != 1 || qs[0] != (QuestState{ID: catalog.Destiny3Clear, Status: "completed"}) {
		t.Fatal("missing account projection", qs)
	}
	for n := 1; n <= 5; n++ {
		if got := stage(alt, "second", n); got.Paid != [5]bool{} {
			t.Fatal("duplicate daily payment", got)
		}
	}
	remaining(alt, catalog.Destiny3Clear, 1) // shadowed by account completion
}

func TestDestiny3StageOrderAndReplay(t *testing.T) {
	s, role, alt, rewards := destiny3SettlementStore(t)
	ctx, now, source := t.Context(), time.Now(), strings.Repeat("d", 64)
	if err := s.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.EnableDestiny3Quests(destiny3QuestCatalog(source)); err != nil {
		t.Fatal(err)
	}
	reject := func(id int64, run string, n int, points uint32, src string) {
		t.Helper()
		if _, err := s.SettleDestiny3Stage(ctx, id, run, n, points, now, rewards, src); err == nil {
			t.Fatalf("invalid %s stage %d accepted", run, n)
		}
	}
	reject(role, "a", 1, 600, "")
	reject(role, "a", 1, 600, strings.Repeat("a", 64))
	reject(role, "a", 5, 3000, source)
	for n := 1; n <= 5; n++ {
		if _, err := s.SettleDestiny3Stage(ctx, role, "a", n, uint32(600*n), now, rewards, source); err != nil {
			t.Fatal(err)
		}
		if n == 1 {
			reject(alt, "a", 2, 1200, source)
			reject(role, "a", 3, 1800, source)
			reject(role, "a", 1, 650, source)
			if _, err := s.SettleDestiny3(ctx, role, "a", 4, 2400, now, rewards); err == nil {
				t.Fatal("legacy API advanced strict receipt")
			}
		}
	}
	if err := s.AcceptQuest(ctx, role, catalog.Destiny3Clear, source, 1); err != nil {
		t.Fatal(err)
	}
	got, err := s.SettleDestiny3Stage(ctx, role, "a", 5, 3000, now.Add(24*time.Hour), rewards, source)
	if err != nil || got != (Destiny3Settlement{Duplicate: true, Total: 3000}) {
		t.Fatal(got, err)
	}
	if _, err := s.SettleDestiny3(ctx, role, "legacy", 4, 2400, now, rewards); err != nil {
		t.Fatal(err)
	}
	reject(role, "legacy", 5, 3000, source)
	if _, err := s.SettleDestiny3(ctx, role, "legacy", 5, 3000, now, rewards); err != nil {
		t.Fatal(err)
	}
	qs, err := s.Quests(ctx, role, source)
	if err != nil || len(qs) != 1 || qs[0] != (QuestState{ID: catalog.Destiny3Clear, Status: "accepted", Remaining: 1}) {
		t.Fatal("replay or legacy receipt credited late acceptance", qs, err)
	}
	// A fresh verified run can satisfy the quest even after daily awards
	// are exhausted and the account's point balance is capped.
	rewards.MaxAngel = 6000
	for n := 1; n <= 5; n++ {
		got, err = s.SettleDestiny3Stage(ctx, role, "fresh", n, uint32(600*n), now, rewards, source)
		if err != nil || got != (Destiny3Settlement{Total: 6000}) {
			t.Fatal(got, err)
		}
	}
	qs, err = s.Quests(ctx, role, source)
	if err != nil || len(qs) != 1 || qs[0].Remaining != 0 {
		t.Fatal(qs, err)
	}
}
