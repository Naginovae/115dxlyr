package characters

import (
	"database/sql"
	"errors"
	"testing"
)

func TestOrderMailRollbackAndExclusiveDelivery(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if err := s.OpenMail(ctx); err != nil {
		t.Fatal(err)
	}
	loose := MailAttachment{Template: 10362432, Kind: "[material]", Count: 2}
	gear := MailAttachment{Template: 700, Equipment: true, Durability: 36, Count: 1}
	if err := s.RecordOrderDrops(ctx, role, "first", 8192, []MailAttachment{loose, gear, loose}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectOrderDrop(ctx, role+1, "first", 8192); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	if _, err := s.CollectOrderDrop(ctx, role, "first", 8192); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, `CREATE TRIGGER stop_delivery BEFORE INSERT ON mail_assets_v109
 WHEN NEW.mail_id=2 BEGIN SELECT RAISE(ABORT,'simulated full disk'); END`); err != nil {
		t.Fatal(err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, "first"); err == nil || sent != 0 || pending != 2 {
		t.Fatal(sent, pending, err)
	}
	if mails, err := s.Mails(ctx, role); err != nil || len(mails) != 0 {
		t.Fatal(mails, err)
	}
	if _, err := s.db.ExecContext(ctx, "DROP TRIGGER stop_delivery"); err != nil {
		t.Fatal(err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, ""); err != nil || sent != 2 || pending != 0 {
		t.Fatal(sent, pending, err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, "first"); err != nil || sent != 0 || pending != 0 {
		t.Fatal(sent, pending, err)
	}
	if _, err := s.CollectOrderDrop(ctx, role, "first", 8193); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal(err)
	}
	mails, err := s.Mails(ctx, role)
	if err != nil || len(mails) != 2 || mails[0].Assets.Items[0] != gear || mails[1].Assets.Items[0] != loose {
		t.Fatal(mails, err)
	}
	if sent, pending, err := s.RecoverOrderDrops(ctx, role, ""); err != nil || sent != 0 || pending != 0 {
		t.Fatal(sent, pending, err)
	}
}

func TestOrderMailCapacityAndDrain(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if err := s.OpenMail(ctx); err != nil {
		t.Fatal(err)
	}
	drops := make([]MailAttachment, CNMailLimit+1)
	for i := range drops {
		drops[i] = MailAttachment{Template: 10362432, Kind: "[material]", Count: 2}
	}
	if err := s.RecordOrderDrops(ctx, role, "run", 8192, drops); err != nil {
		t.Fatal(err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, "run"); err != nil || sent != CNMailLimit || pending != 1 {
		t.Fatal(sent, pending, err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, ""); err != nil || sent != 0 || pending != 1 {
		t.Fatal(sent, pending, err)
	}
	mails, err := s.Mails(ctx, role)
	if err != nil || len(mails) != CNMailLimit {
		t.Fatal(len(mails), err)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{mails[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, ""); err != nil || sent != 1 || pending != 0 {
		t.Fatal(sent, pending, err)
	}
	if sent, pending, err := s.MailOrderDrops(ctx, role, ""); err != nil || sent != 0 || pending != 0 {
		t.Fatal(sent, pending, err)
	}
}

func TestOrderTicketPreviewNotReserved(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	costs := []DungeonEntryCost{{Amount: 3, Alternatives: []DungeonEntryMaterial{{Template: 91, Name: "门票"}}}}
	if err := s.CheckDungeonEntry(ctx, role, 8, costs); err == nil {
		t.Fatal("preview ignored missing ticket")
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO stackable_items VALUES(?,121,91,3)", role); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.CheckDungeonEntry(ctx, role, 8, costs); err != nil {
			t.Fatal(err)
		}
	}
	if paid, err := s.ChargeDungeonEntry(ctx, role, "run", 8, costs); err != nil || paid.Used != 8 {
		t.Fatal(paid, err)
	}
	if err := s.CheckDungeonEntry(ctx, role, 8, costs); err == nil {
		t.Fatal("preview ignored previous charge")
	}
}
