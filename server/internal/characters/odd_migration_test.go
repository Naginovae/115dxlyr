package characters

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"testing"
)

func TestOddMigratedMailAndInventoryRoundTrip(t *testing.T) {
	s, role := cnMailStore(t)
	ctx := t.Context()
	def := catalog.Item{ID: 400410181, Kind: "[odd]", Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[mounting slot]"}, {Type: 6, Text: "[real]"}, {Type: 3, Text: "[usable job]"}, {Type: 6, Text: "[all]"}}}}
	s.EnableOddInventoryCompatibility(func(id uint32) (catalog.Item, bool) { return def, id == def.ID }, func(byte) string { return "[swordman]" })
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], def.ID)
	binary.LittleEndian.PutUint16(raw[11:], 17)
	raw[128], raw[135], raw[143] = 3, 24, 7
	gear := MailAttachment{Template: def.ID, Kind: "[odd]", Count: 1, Durability: 17, Equipment: true}
	if _, err := s.AdminSendMail(ctx, "test-odd-migration", role, "GM", MailAssets{Items: []MailAttachment{gear}}); err != nil {
		t.Fatal(err)
	}
	pending, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(pending) != 1 {
		t.Fatal(pending, err)
	}
	id := pending[0].ID
	if _, err := s.db.ExecContext(ctx, "INSERT INTO migration_mail_raw VALUES(?,?,?,1,?,0,'native_raw')", id, role, def.ID, raw); err != nil {
		t.Fatal(err)
	}
	pending, err = s.PendingCNMail(ctx, role, true)
	if err != nil || len(pending) != 1 || !bytes.Equal(pending[0].Attachment.EquipmentItem(0).State, raw) {
		t.Fatal(pending, err)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{id}, true); err != nil {
		t.Fatal(err)
	}
	items, err := s.Items(ctx, role)
	if err != nil || len(items) != 1 || items[0].Space != 47 || items[0].Slot != 0 || !bytes.Equal(items[0].State, raw) {
		t.Fatal(items, err)
	}
	if err := s.ClaimCNMail(ctx, role, []uint64{id}, true); err == nil {
		t.Fatal("duplicate claim accepted")
	}
	if _, err := s.db.ExecContext(ctx, "CREATE TABLE migration_item_map(original_id INTEGER PRIMARY KEY,character_id INTEGER,template INTEGER,space INTEGER,slot INTEGER,quantity INTEGER,disposition TEXT,raw_state BLOB)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO migration_item_map VALUES(100,?,?,47,200,1,'pending_container',?)", role, def.ID, raw); err != nil {
		t.Fatal(err)
	}
	if n, m, err := s.RestoreMigratedOdds(ctx, role); err != nil || n != 1 || m != 0 {
		t.Fatal(n, m, err)
	}
	if n, m, err := s.RestoreMigratedOdds(ctx, role); err != nil || n+m != 0 {
		t.Fatal(n, m, err)
	}
	items, err = s.Items(ctx, role)
	if err != nil || len(items) != 2 || items[1].Space != 47 || items[1].Slot != 200 || !bytes.Equal(items[1].State, raw) {
		t.Fatal(items, err)
	}
}
