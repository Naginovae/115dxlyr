package characters

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
)

func cnMailStore(t *testing.T) (*Store, int64) {
	t.Helper()
	s, role := dungeonEntryStore(t, 156)
	for _, open := range []func(context.Context) error{s.OpenQuestsAndWallets, s.OpenMail, s.OpenAdmin} {
		if err := open(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	return s, role
}

func TestCNMailEligibilityAndPermanentMode(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	gear := MailAttachment{Equipment: true, Kind: "[weapon]", Template: 101010373, Count: 1, Durability: 35}
	for i, a := range []MailAssets{
		{},
		{Items: []MailAttachment{{Template: 1, Kind: "[waste]", Count: 1}}},
		{Items: []MailAttachment{{Equipment: true, Template: 6, Count: 1, Avatar: true}}},
		{Items: []MailAttachment{{Equipment: true, Template: 7, Count: 1, Kind: "[creature]"}}},
		{Gold: 33, Items: []MailAttachment{{Equipment: true, Template: 8, Count: 2}}},
		{Gold: 100, Items: []MailAttachment{gear}},
	} {
		if _, err := s.AdminSendMail(ctx, fmt.Sprintf("test-hidden-mail-%d", i), role, "GM", a); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE mail_text_v106 SET created=?", time.Now().Unix()-cnMailLifetime-60); err != nil {
		t.Fatal(err)
	}
	orig, err := s.Mails(ctx, role)
	if err != nil || len(orig) != 6 {
		t.Fatal(orig, err)
	}
	if visible, err := s.PendingCNMail(ctx, role, false); err != nil || len(visible) != 0 {
		t.Fatal(visible, err)
	}
	id := orig[5].ID
	if err := s.ClaimCNMail(ctx, role, []uint64{id}, false); !errors.Is(err, ErrCNMailUnavailable) {
		t.Fatal("expired", err)
	}
	if visible, err := s.PendingCNMail(ctx, role, true); err != nil || len(visible) != 1 || visible[0].ID != id || visible[0].Lifetime != cnMailLifetime || visible[0].Attachment != gear {
		t.Fatal(visible, err)
	}
	for _, m := range orig[:5] {
		if err := s.ClaimCNMail(ctx, role, []uint64{id, m.ID}, true); !errors.Is(err, ErrCNMailUnavailable) {
			t.Fatal("invisible attachment", m, err)
		}
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{id}, true); err != nil {
		t.Fatal(err)
	}
	if gold, err := s.Gold(ctx, role); err != nil || gold != 100 {
		t.Fatal(gold, err)
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 1 || items[0].Template != gear.Template || items[0].Durability != 35 {
		t.Fatal(items, err)
	}
	if rest, err := s.Mails(ctx, role); err != nil || len(rest) != 5 || rest[4].Assets.Gold != 33 || rest[4].Assets.Items[0].Count != 2 {
		t.Fatal("hidden assets lost", rest, err)
	}
}

func TestCNMailConcurrentClaims(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	a := MailAssets{Gold: 62, Items: []MailAttachment{{Template: 10362432, Kind: "[material]", Count: 2}}}
	for _, key := range []string{"test-concurrent-1", "test-concurrent-2"} {
		if _, err := s.AdminSendMail(ctx, key, role, "GM", a); err != nil {
			t.Fatal(err)
		}
	}
	m, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(m) != 2 {
		t.Fatal(m, err)
	}
	id := m[0].ID
	if err := s.ClaimCNMail(ctx, other.ID, []uint64{id}, true); !errors.Is(err, ErrCNMailUnavailable) {
		t.Fatal("wrong role", err)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{id, id}, true); !errors.Is(err, ErrCNMailUnavailable) {
		t.Fatal("duplicate id", err)
	}
	const count = 12
	results := make(chan error, count)
	start := make(chan struct{})
	for range count {
		go func() { <-start; results <- s.ClaimCNMail(ctx, role, []uint64{id}, true) }()
	}
	close(start)
	success := 0
	for range count {
		if err := <-results; err == nil {
			success++
		} else if !errors.Is(err, ErrCNMailUnavailable) {
			t.Error(err)
		}
	}
	if success != 1 {
		t.Fatal("deliveries", success)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{m[1].ID, id}, true); !errors.Is(err, ErrCNMailUnavailable) {
		t.Fatal("replay plus new", err)
	}
	if remaining, err := s.PendingCNMail(ctx, role, true); err != nil || len(remaining) != 1 || remaining[0].ID != m[1].ID {
		t.Fatal(remaining, err)
	}
	if gold, err := s.Gold(ctx, role); err != nil || gold != 62 {
		t.Fatal(gold, err)
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 1 || items[0].Quantity != 2 {
		t.Fatal(items, err)
	}
}

func TestCNMailBatchRollbackAndRetry(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	stack := MailAttachment{Template: 10362432, Kind: "[material]", Count: 2, StackLimit: 50}
	gear := MailAttachment{Equipment: true, Template: 101010373, Count: 1, Durability: 40}
	if err := s.RecordOrderDrops(ctx, role, "test", 8192, []MailAttachment{stack, gear}); err != nil {
		t.Fatal(err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, "test"); err != nil || sent != 2 || pending != 0 {
		t.Fatal(sent, pending, err)
	}
	if _, err := s.AdminSendMail(ctx, "test-retry-gold-1", role, "GM", MailAssets{Gold: 15}); err != nil {
		t.Fatal(err)
	}
	mails, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(mails) != 3 {
		t.Fatal(mails, err)
	}
	ids := []uint64{mails[0].ID, mails[1].ID, mails[2].ID}
	if _, err := s.db.ExecContext(ctx, `WITH RECURSIVE slots(i) AS (SELECT 9 UNION ALL SELECT i+1 FROM slots WHERE i<64)
 INSERT INTO items(character_id,space,slot,template,durability,origin) SELECT ?,0,i,777,40,'test-'||i FROM slots`, role); err != nil {
		t.Fatal(err)
	}
	checkRollback := func() {
		t.Helper()
		if err := s.ClaimCNMail(ctx, role, ids, true); !errors.Is(err, ErrCNMailCapacity) {
			t.Fatal(err)
		}
		if pending, err := s.PendingCNMail(ctx, role, true); err != nil || len(pending) != 3 {
			t.Fatal(pending, err)
		}
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM stackable_items WHERE character_id=?", role).Scan(&n); err != nil || n != 0 {
			t.Fatal(n, err)
		}
	}
	checkRollback()
	if gold, err := s.Gold(ctx, role); err != nil || gold != 0 {
		t.Fatal(gold, err)
	}
	if _, err := s.db.ExecContext(ctx, "DELETE FROM items WHERE character_id=? AND slot=64", role); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO wallets(character_id,gold) VALUES(?,4294967290)", role); err != nil {
		t.Fatal(err)
	}
	checkRollback()
	if gold, err := s.Gold(ctx, role); err != nil || gold != 4294967290 {
		t.Fatal(gold, err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE wallets SET gold=10 WHERE character_id=?", role); err != nil {
		t.Fatal(err)
	}
	if err := s.ClaimCNMail(ctx, role, ids, true); err != nil {
		t.Fatal(err)
	}
	if gold, err := s.Gold(ctx, role); err != nil || gold != 25 {
		t.Fatal(gold, err)
	}
	if items, err := s.Items(ctx, role); err != nil || len(items) != 57 {
		t.Fatal(len(items), err)
	}
	if pending, err := s.PendingCNMail(ctx, role, true); err != nil || len(pending) != 0 {
		t.Fatal(pending, err)
	}
}
