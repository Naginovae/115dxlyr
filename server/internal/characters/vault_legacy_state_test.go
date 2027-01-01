package characters

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func TestVaultMigratedRichStateRoundTrip(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	w, e := s.Collect(ctx, r.ID, "csharp-migration:fixture", 9001, 3)
	if e != nil {
		t.Fatal(e)
	}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:], w.Template)
	binary.LittleEndian.PutUint32(raw[208:], 490043407)
	raw[65] = 9
	raw[82] = 7
	if _, e = s.db.Exec(`INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,'old')`, w.ID, r.ID, raw); e != nil {
		t.Fatal(e)
	}
	lookup := vaultFixtureLookup()
	v, e := s.MoveVaultSlot(ctx, r.ID, VaultEndpoint{Space: 0, Slot: w.Slot, Template: w.Template}, VaultEndpoint{Space: VaultSpace, Slot: 10}, 0, lookup)
	if e != nil || !bytes.Equal(v.Rows[1].State, raw) || v.Rows[1].ID != w.ID {
		t.Fatal(v, e)
	}
	slots, items, e := s.Vault(ctx, r.ID)
	if e != nil || slots != 264 || len(items) != 1 || items[0].ID != w.ID || !bytes.Equal(items[0].State, raw) {
		t.Fatal(items, e)
	}
	v, e = s.MoveVaultSlot(ctx, r.ID, VaultEndpoint{Space: VaultSpace, Slot: 10, Template: w.Template}, VaultEndpoint{Space: 0, Slot: w.Slot}, 0, lookup)
	if e != nil || v.Rows[1].ID != w.ID || !bytes.Equal(v.Rows[1].State, raw) {
		t.Fatal(v, e)
	}
	var actual []byte
	if e = s.db.QueryRow(`SELECT state FROM item_growth WHERE item_id=?`, w.ID).Scan(&actual); e != nil || !bytes.Equal(actual, raw) {
		t.Fatal(actual, e)
	}
}

func TestVaultRealMigratedFixture(t *testing.T) {
	path := os.Getenv("DNF_TEST_MIGRATION_FIXTURE")
	if path == "" {
		t.Skip("isolated migration fixture required")
	}
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	rows, e := s.db.Query(`SELECT id FROM characters ORDER BY id`)
	if e != nil {
		t.Fatal(e)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if e = rows.Scan(&id); e != nil {
			t.Fatal(e)
		}
		ids = append(ids, id)
	}
	rows.Close()
	total := 0
	for _, role := range ids {
		cap, items, e := s.Vault(ctx, role)
		if e != nil || cap == 0 {
			t.Fatal(role, cap, e)
		}
		for _, v := range items {
			if v.ID == 0 || len(v.State) != 212 {
				t.Fatal(role, v)
			}
			var before []byte
			e = s.db.QueryRow(`SELECT state FROM legacy_character_item WHERE character_id=? AND space=2 AND slot=? AND item_id=?`, role, v.Slot, v.Template).Scan(&before)
			if e != nil || !bytes.Equal(before, v.State) {
				t.Fatal(role, v.ID, e)
			}
			total++
		}
	}
	if len(ids) == 0 || total == 0 {
		t.Fatal("fixture lacks a migrated role or vault item")
	}
	t.Logf("%d roles, %d original vault state records matched byte-for-byte", len(ids), total)
}
