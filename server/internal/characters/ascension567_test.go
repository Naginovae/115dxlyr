package characters

import (
	"testing"

	"dnflocal/internal/catalog"
)

func TestAscension567AccountReceiptAndDelivery(t *testing.T) {
	ctx := t.Context()
	s, id := cnMailStore(t)
	other, err := s.Create(ctx, "Ascend", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	const source = "quest-catalog"
	progress := func(role int64, src string, complete, mailed bool) {
		t.Helper()
		done, sent, e := s.Ascension567Progress(ctx, role, src)
		if e != nil || done != complete || sent != mailed {
			t.Fatalf("role %d source %s: progress %t/%t, want %t/%t, err=%v", role, src, done, sent, complete, mailed, e)
		}
	}
	check := func(role int64, src string, want bool) {
		t.Helper()
		sent, err := s.ClaimAscension567(ctx, role, src)
		if err != nil || sent != want {
			t.Fatalf("role %d source %s, sent=%t want=%t err=%v", role, src, sent, want, err)
		}
	}
	if sent, err := s.ClaimAscension567(ctx, id, ""); sent || err == nil {
		t.Fatal("accepted blank source")
	}
	progress(id, source, false, false)
	check(id, source, false)
	if err = s.AcceptQuest(ctx, id, 26609, source, 1); err != nil {
		t.Fatal(err)
	}
	check(id, source, false)
	if err = s.ProgressQuest(ctx, id, 26609, source); err != nil {
		t.Fatal(err)
	}
	progress(other.ID, source, false, false)
	check(other.ID, source, false)
	receipt, err := s.FinishQuest(ctx, id, 26609, source, catalog.QuestReward{}, func(uint64) byte { return 115 })
	if err != nil || !receipt.Applied {
		t.Fatalf("finish: %+v %v", receipt, err)
	}
	check(id, "another-catalog", false)
	progress(id, "another-catalog", false, false)
	progress(other.ID, source, true, false)
	if _, err = s.db.Exec("UPDATE characters SET account='deleted:test' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	check(other.ID, source, false)
	if _, err = s.db.Exec("UPDATE characters SET account='local-stage1' WHERE id=?", id); err != nil {
		t.Fatal(err)
	}

	// Fail after the claim is reserved and the envelope inserted. Retrying on
	// the same account must roll back both before creating a new delivery.
	if _, err = s.db.Exec(`CREATE TRIGGER fail_ascension BEFORE INSERT ON mail_assets_v109
 BEGIN SELECT RAISE(ABORT,'mail unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	if sent, e := s.ClaimAscension567(ctx, id, source); sent || e == nil {
		t.Fatal("failed delivery reported as success")
	}
	progress(id, source, true, false)
	if _, err = s.db.Exec("DROP TRIGGER fail_ascension"); err != nil {
		t.Fatal(err)
	}
	check(other.ID, source, true)
	progress(id, source, true, true)
	check(id, source, false)
	check(other.ID, source, false)
	mail, err := s.PendingCNMail(ctx, other.ID, true)
	want := MailAttachment{Template: 490044794, Count: 1, Kind: "[booster selection]"}
	if err != nil || len(mail) != 1 || mail[0].Sender != "登仙录·引途秘卷" || mail[0].Attachment != want {
		t.Fatalf("unexpected reward %+v err=%v", mail, err)
	}
	if err = s.ClaimCNMail(ctx, other.ID, []uint64{mail[0].ID}, true); err != nil {
		t.Fatal(err)
	}
	progress(other.ID, source, true, true)
	check(id, source, false)
	check(other.ID, source, false)
	var total int
	if err = s.db.QueryRow("SELECT COUNT(*) FROM mail_text_v106").Scan(&total); err != nil || total != 1 {
		t.Fatalf("envelopes %d err=%v", total, err)
	}
}
