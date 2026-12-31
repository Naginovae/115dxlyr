package characters

import (
	"fmt"
	"path/filepath"
	"testing"
)

func soloTestRewards() []MailAttachment {
	return []MailAttachment{
		{Kind: "[material]", Template: 10362432, Count: 2, StackLimit: 50},
		{Equipment: true, Kind: "[weapon]", Template: 101010373, Count: 1, Durability: 35},
	}
}

func TestSoloClearReceiptAndWeeklyScope(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	const week = "2026-12-24"
	clear := func(id int64, run string, content uint16, key string, items []MailAttachment, want bool) {
		t.Helper()
		if got, err := s.SettleSolo(ctx, id, run, content, key, 1, items); got != want || err != nil {
			t.Fatalf("settle %s = %v, %v", run, got, err)
		}
	}
	count := func(id int64, content uint16, key string, want int) {
		t.Helper()
		if got, err := s.SoloRewardCount(ctx, id, content, key); err != nil || got != want {
			t.Fatalf("count = %d, %v, want %d", got, err, want)
		}
	}
	count(role, 12, week, 0)
	items := soloTestRewards()
	clear(role, "a", 12, week, items, true)
	clear(role, "a", 12, week, items[:1], true)
	clear(role, "b", 12, week, items, false)
	count(role, 12, week, 1)
	inbox, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(inbox) != 2 || inbox[0].Attachment != items[0] || inbox[1].Attachment != items[1] {
		t.Fatal(inbox, err)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{inbox[0].ID, inbox[1].ID}, true); err != nil {
		t.Fatal(err)
	}
	clear(role, "a", 12, "next", items[1:], true)
	count(role, 12, "next", 0)
	if inbox, err = s.PendingCNMail(ctx, role, true); err != nil || len(inbox) != 0 {
		t.Fatal("claimed rewards reissued", inbox, err)
	}
	clear(other.ID, "a", 12, week, items, true)
	clear(role, "c", 13, week, items, true)
	clear(role, "d", 12, "next", items, true)
	count(other.ID, 12, week, 1)
	count(role, 13, week, 1)
	count(role, 12, "next", 1)
	if got, err := s.SettleSolo(ctx, role, "a", 13, week, 2, items); got || err == nil {
		t.Fatal("run reused for another content")
	}
}

func TestSoloClearRollbackAndRetry(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	items := soloTestRewards()
	// Fail on the second attachment, after the first mail has been written.
	if _, err := s.db.Exec(`CREATE TRIGGER reject_solo_mail BEFORE INSERT ON mail_assets_v109
		WHEN (SELECT count(*) FROM mail_assets_v109)=1 BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SettleSolo(ctx, role, "a", 6, "w", 1, items); ok || err == nil {
		t.Fatal(ok, err)
	}
	if n, err := s.SoloRewardCount(ctx, role, 6, "w"); n != 0 || err != nil {
		t.Fatal("quota was lost", n, err)
	}
	if mails, err := s.Mails(ctx, role); len(mails) != 0 || err != nil {
		t.Fatal("partial mail", mails, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_solo_mail"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.SettleSolo(ctx, role, "a", 6, "w", 1, items); !ok || err != nil {
		t.Fatal(ok, err)
	}
}

func TestSoloClearConcurrentLimit(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "solo.db")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	role, err := s.Create(ctx, "Solo", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	const workers, limit = 12, 2
	results := make(chan bool, workers)
	for i := range workers {
		go func() {
			ok, err := s.SettleSolo(ctx, role.ID, fmt.Sprint(i), 11, "w", limit, soloTestRewards())
			if err != nil {
				t.Error(err)
			}
			results <- ok
		}()
	}
	var paid int
	for range workers {
		if <-results {
			paid++
		}
	}
	s.Close()
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if got, err := reopened.SoloRewardCount(ctx, role.ID, 11, "w"); err != nil || got != limit {
		t.Fatal("quota did not survive restart", got, err)
	}
	mails, err := reopened.PendingCNMail(ctx, role.ID, true)
	if err != nil || paid != limit || len(mails) != limit*2 {
		t.Fatal(paid, mails, err)
	}
}

func TestSoloClearOverflowRemainsClaimable(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	items := soloTestRewards()
	page := make([]MailAttachment, CNMailLimit)
	for i := range page {
		page[i] = items[0]
	}
	if ok, err := s.SettleSolo(ctx, role, "a", 6, "w", 2, page); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, err := s.SettleSolo(ctx, role, "b", 6, "w", 2, items[1:]); !ok || err != nil {
		t.Fatal(ok, err)
	}
	mails, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(mails) != CNMailLimit || mails[CNMailLimit-1].Attachment != items[0] {
		t.Fatal("unexpected first page", len(mails), err)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{mails[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	mails, err = s.PendingCNMail(ctx, role, true)
	if err != nil || len(mails) != CNMailLimit || mails[CNMailLimit-1].Attachment != items[1] {
		t.Fatal("missing overflow reward", len(mails), err)
	}
}

func TestSoloClearInvalidArguments(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	good := soloTestRewards()
	for _, test := range []struct {
		role    int64
		run     string
		content uint16
		week    string
		limit   int
		items   []MailAttachment
	}{
		{role, "", 1, "w", 1, good}, {role, "a", 1, " ", 1, good},
		{role, "a", 0, "w", 1, good}, {role, "a", 1, "w", 0, good},
		{role, "a", 1, "w", 1, nil}, {role + 1, "a", 1, "w", 1, good},
		{role, "a", 1, "w", 1, []MailAttachment{good[0], {Template: 1, Count: 1}}},
	} {
		if ok, err := s.SettleSolo(ctx, test.role, test.run, test.content, test.week, test.limit, test.items); ok || err == nil {
			t.Fatal(test, ok, err)
		}
	}
	if mails, err := s.Mails(ctx, role); len(mails) != 0 || err != nil {
		t.Fatal(mails, err)
	}
}
