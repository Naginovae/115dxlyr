package characters

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestAvatarMailNativeRawAndCapacity567(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	for _, open := range []func(context.Context) error{s.OpenMail, s.OpenAdmin, s.OpenQuestsAndWallets} {
		if e := open(ctx); e != nil {
			t.Fatal(e)
		}
	}
	a := MailAttachment{Template: 401560131, Count: 1, Kind: "[hair avatar]", Avatar: true, Space: 1, Equipment: true, Durability: 2}
	if _, e := s.AdminSendMail(ctx, "avatar-raw-fixture", role, "GM", MailAssets{Items: []MailAttachment{a}}); e != nil {
		t.Fatal(e)
	}
	mails, e := s.PendingCNMail(ctx, role, true)
	if e != nil || len(mails) != 1 {
		t.Fatal(mails, e)
	}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], a.Template)
	binary.LittleEndian.PutUint16(raw[11:], a.Durability)
	raw[132] = 7
	raw[180] = 42
	if _, e = s.db.Exec("INSERT INTO migration_mail_raw VALUES(?,?,?,?,?,?,'native_raw')", mails[0].ID, role, a.Template, 1, raw, 0); e != nil {
		t.Fatal(e)
	}
	for slot := 0; slot < 120; slot++ {
		if _, e = s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,1,?,401560131,0,?)", role, slot, fmt.Sprintf("existing-avatar-%d", slot)); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.ClaimCNMail(ctx, role, []uint64{mails[0].ID}, true); e == nil {
		t.Fatal("invisible 121st slot allocated")
	}
	mails, e = s.PendingCNMail(ctx, role, true)
	if e != nil || len(mails) != 1 {
		t.Fatal("mail escrow lost", e)
	}
	if _, e = s.db.Exec("DELETE FROM items WHERE character_id=? AND space=1 AND slot=5", role); e != nil {
		t.Fatal(e)
	}
	if e = s.ClaimCNMail(ctx, role, []uint64{mails[0].ID}, true); e != nil {
		t.Fatal(e)
	}
	var got []byte
	if e = s.db.QueryRow("SELECT g.state FROM item_growth g JOIN items i ON i.id=g.item_id WHERE i.character_id=? AND i.space=1 AND i.slot=5", role).Scan(&got); e != nil {
		t.Fatal(e)
	}
	binary.LittleEndian.PutUint16(raw, 5)
	if !bytes.Equal(raw, got) {
		t.Fatal("migrated avatar core altered")
	}
}
