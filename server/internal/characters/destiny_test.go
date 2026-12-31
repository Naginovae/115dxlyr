package characters

import (
	"math/bits"
	"path/filepath"
	"testing"
	"time"
)

func TestDestinyActionsAndOwnership(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	p, err := s.DestinyStatus(ctx, role)
	if err != nil || p != (DestinyProfile{Day: -1, StoryWeek: -1}) {
		t.Fatal(p, err)
	}
	action := func(a, id uint32, ok bool) DestinyProfile {
		t.Helper()
		before, err := s.DestinyStatus(ctx, role)
		if err != nil {
			t.Fatal(err)
		}
		got, err := s.DestinyAction(ctx, other.ID, a, id)
		if (err == nil) != ok || (!ok && before != got) {
			t.Fatalf("action %d/%d returned %+v, %v", a, id, got, err)
		}
		if saved, err := s.DestinyStatus(ctx, role); err != nil || saved != got {
			t.Fatal(saved, got, err)
		}
		return got
	}
	for _, invalid := range [][2]uint32{{0, 1}, {1, 0}, {1, 8}, {1, 1}, {2, 2}, {4, 1}, {5, 1}, {7, 1}, {9, 2}, {10, 0}} {
		action(invalid[0], invalid[1], false)
	}
	action(6, 0, true)
	action(8, 999, true)
	action(9, 1, true)
	now := time.Now()
	for stage := range 5 {
		p, _, _, err = s.DestinyClear(ctx, role, stage, 1000, 0, false, now)
		if err != nil {
			t.Fatal(err)
		}
	}
	if !p.FinalCleared || p.Angel != 5000 || p.Paid != 31 || p.Chapters != 1 || p.StoryViewed != 0 {
		t.Fatal(p)
	}
	if got := action(7, 0, true); got.StoryViewed != 1 {
		t.Fatal(got)
	}
	action(1, 2, false)
	if got := action(1, 1, true); got.Bless[0] != 1 || got.Angel != 5000 {
		t.Fatal(got)
	}
	action(1, 7, false)
	action(2, 1, true)
	action(1, 7, true)
	if got := action(3, 0, true); got.Bless != [7]int{} {
		t.Fatal(got)
	}
	for i, cap := range [...]int{5, 5, 5, 1, 1, 3, 3} {
		for range cap {
			p = action(4, uint32(i+1), true)
		}
		action(4, uint32(i+1), false)
	}
	if p.SinCost() != 77000 || action(5, 7, true).SinCost() != 73000 || action(6, 0, true).SinCost() != 0 {
		t.Fatal("wrong sin budget")
	}
	if _, err := s.db.Exec("UPDATE characters SET account='deleted:other' WHERE id=?", other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DestinyStatus(ctx, other.ID); err == nil {
		t.Fatal("foreign role read profile")
	}
	if _, err := s.DestinyAction(ctx, other.ID, 4, 1); err == nil {
		t.Fatal("foreign role modified points")
	}
	if _, _, _, err := s.DestinyClear(ctx, other.ID, 0, 500, 0, false, now.Add(24*time.Hour)); err == nil {
		t.Fatal("foreign role received rewards")
	}
}

func TestDestinyCalendarBonusesAndMail(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	// Saturday 23:59:59 in China. The next second advances day and chapter.
	now := time.Date(2026, 12, 26, 15, 59, 59, 0, time.UTC)
	first, n, chest, err := s.DestinyClear(ctx, role, 4, 1000, 0, false, now)
	if err != nil || n != 1000 || chest != 490023503 || first.Chapters != 1 || first.AuraPaid {
		t.Fatal(first, n, chest, err)
	}
	next := now.Add(time.Second)
	p, n, chest, err := s.DestinyClear(ctx, role, 4, 1001, 60000, false, next)
	if err != nil || !p.AuraPaid || p.Chapters != 2 || p.StoryWeek != first.StoryWeek+1 ||
		p.Day != first.Day+1 || p.Paid != 16 || n != 1501 || chest != 490023503 {
		t.Fatal(p, n, chest, err)
	}
	if replay, gain, id, err := s.DestinyClear(ctx, role, 4, 2360, 77000, true, next); err != nil || replay != p || gain != 0 || id != 0 {
		t.Fatal("duplicate clear paid again", replay, gain, id, err)
	}
	if _, _, _, err := s.DestinyClear(ctx, role, 1, 500, 0, false, now); err == nil {
		t.Fatal("older day rolled state back")
	}
	for i, v := range [][2]int{{9000, 1000}, {10000, 1100}, {15000, 1200}, {30000, 1300}, {45000, 1400}, {77000, 1500}} {
		p, n, _, err = s.DestinyClear(ctx, role, 4, 1000, v[0], false, next.AddDate(0, 0, (i+1)*7))
		if err != nil || n != v[1] || p.Chapters != min(i+3, 6) {
			t.Fatal(p, n, err)
		}
	}
	if !p.BookPaid || p.StoryViewed != 0 {
		t.Fatal(p)
	}
	inbox, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(inbox) != 10 {
		t.Fatal(inbox, err)
	}
	counts := make(map[uint32]int)
	var ids []uint64
	for _, mail := range inbox {
		counts[mail.Attachment.Template]++
		ids = append(ids, mail.ID)
	}
	if counts[490023503] != 8 || counts[490023517] != 1 || counts[490023497] != 1 {
		t.Fatal(counts)
	}
	if err := s.ClaimCNMail(ctx, role, ids, true); err != nil {
		t.Fatal(err)
	}
	if _, gain, id, err := s.DestinyClear(ctx, role, 4, 1000, 77000, true, next.AddDate(0, 0, 42)); err != nil || gain != 0 || id != 0 {
		t.Fatal("replay after mail claim", gain, id, err)
	}
}

func TestDestinyRelicsAndPointCap(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	if _, _, _, err := s.DestinyClear(ctx, role, 4, 1000, 0, false, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DestinyEquip(ctx, role, 400311032, 1); err == nil {
		t.Fatal("unowned relic")
	}
	var mask uint32
	for i := 1; i <= 38; i++ {
		p, gain, chest, err := s.DestinyClear(ctx, role, 4, 2360, 77000, true, now.AddDate(0, 0, i))
		if err != nil || chest != 490023503 || bits.OnesCount32(p.RelicMask) != min(i, 24) || p.RelicMask&mask != mask ||
			p.Angel != min(130000, 1000+i*3540) || gain != min(130000, 1000+i*3540)-min(130000, 1000+(i-1)*3540) {
			t.Fatal(i, p, gain, chest, err)
		}
		mask = p.RelicMask
	}
	inbox, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(inbox) != 39+24+2 {
		t.Fatal(len(inbox), err)
	}
	for _, mail := range inbox {
		if i := mail.Attachment.Template - 490023189; i < 24 {
			mask &^= 1 << i
		}
	}
	if mask != 0 {
		t.Fatal("missing or duplicate relics", mask)
	}
	for _, item := range [][2]uint32{{400311032, 0}, {400311032, 0}, {400311055, 2}} {
		if _, err := s.DestinyEquip(ctx, role, item[0], item[1]); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range [][2]uint32{{400311032, 1}, {400311056, 1}, {400311031, 1}, {0, 3}, {490023189, 0}} {
		if p, err := s.DestinyEquip(ctx, role, item[0], item[1]); err == nil || p.Relics != [3]uint32{400311032, 0, 400311055} {
			t.Fatal(item, p, err)
		}
	}
	if p, err := s.DestinyEquip(ctx, role, 0, 0); err != nil || p.Relics != [3]uint32{0, 0, 400311055} {
		t.Fatal(p, err)
	}
}

func TestDestinyRejectAndRollback(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	now := time.Now()
	for _, v := range [][3]int{{-1, 200, 0}, {5, 800, 0}, {1, 0, 0}, {0, 1401, 0}, {4, 600, -1}, {4, 600, 78000}, {4, 600, 60000}} {
		if _, _, _, err := s.DestinyClear(ctx, role, v[0], v[1], v[2], false, now); err == nil {
			t.Fatal(v)
		}
	}
	p, _, _, err := s.DestinyClear(ctx, role, 4, 600, 0, false, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER reject_destiny_mail BEFORE INSERT ON mail_assets_v109
		WHEN (SELECT count(*) FROM mail_assets_v109)=2 BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	next := now.AddDate(0, 0, 1)
	if got, n, id, err := s.DestinyClear(ctx, role, 4, 600, 77000, true, next); err == nil || got != p || n != 0 || id != 0 {
		t.Fatal(got, n, id, err)
	}
	if saved, err := s.DestinyStatus(ctx, role); err != nil || saved != p {
		t.Fatal(saved, err)
	}
	if mails, err := s.Mails(ctx, role); err != nil || len(mails) != 1 {
		t.Fatal(mails, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_destiny_mail"); err != nil {
		t.Fatal(err)
	}
	// All envelopes have been inserted by the time the profile updates.
	// If that write is ignored, the envelopes must still roll back.
	if _, err := s.db.Exec(`CREATE TRIGGER skip_destiny_save BEFORE UPDATE ON destiny2_4171
		BEGIN SELECT RAISE(IGNORE); END`); err != nil {
		t.Fatal(err)
	}
	if got, n, id, err := s.DestinyClear(ctx, role, 4, 600, 77000, true, next); err == nil || got != p || n != 0 || id != 0 {
		t.Fatal(got, n, id, err)
	}
	if mails, err := s.Mails(ctx, role); err != nil || len(mails) != 1 {
		t.Fatal(mails, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER skip_destiny_save"); err != nil {
		t.Fatal(err)
	}
	if got, _, _, err := s.DestinyClear(ctx, role, 4, 600, 77000, true, next); err != nil || !got.AuraPaid || got.RelicMask == 0 {
		t.Fatal(got, err)
	}
	if _, err := s.db.Exec("UPDATE destiny2_4171 SET profile='null'"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.DestinyClear(ctx, role, 1, 600, 0, false, next); err == nil {
		t.Fatal("bad profile reset rewards")
	}
}

func TestDestinyConcurrentRolesAndRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "destiny.db")
	open := func() *Store {
		t.Helper()
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	// sqlite_test_env_test.go switches every new connection to MEMORY before
	// Open enables WAL. Leave the first connection in MEMORY during that hook.
	first := open()
	if _, err := first.db.Exec("PRAGMA journal_mode=MEMORY"); err != nil {
		t.Fatal(err)
	}
	stores := []*Store{first, open()}
	var roles []int64
	for i, name := range []string{"First", "Second"} {
		r, err := stores[i].Create(ctx, name, 0, make([]byte, 10))
		if err != nil {
			t.Fatal(err)
		}
		roles = append(roles, r.ID)
	}
	now := time.Now()
	const workers = 20
	done := make(chan int, workers)
	for i := range workers {
		go func() {
			stage := i % 5
			_, gain, id, err := stores[i%2].DestinyClear(ctx, roles[i%2], stage, 1000, 0, false, now)
			if err != nil || (gain == 0 && id != 0) || (gain != 0 && id != 490023499+uint32(stage)) {
				t.Error(i, gain, id, err)
			}
			done <- gain
		}()
	}
	total := 0
	for range workers {
		total += <-done
	}
	for _, store := range stores {
		store.Close()
	}
	s := open()
	got, err := s.DestinyStatus(ctx, roles[1])
	if err != nil || total != 5000 || got.Angel != total || got.Paid != 31 || !got.FinalCleared || got.Chapters != 1 {
		t.Fatal(got, total, err)
	}
	count := 0
	for _, role := range roles {
		mails, err := s.PendingCNMail(ctx, role, true)
		if err != nil {
			t.Fatal(err)
		}
		count += len(mails)
		if p, n, id, err := s.DestinyClear(ctx, role, 1, 900, 0, false, now); err != nil || p != got || n != 0 || id != 0 {
			t.Fatal(p, n, id, err)
		}
	}
	if count != 5 {
		t.Fatal(count)
	}
}
