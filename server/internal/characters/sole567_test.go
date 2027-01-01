package characters

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestSoleAtomic567(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	rules := map[uint32]SoleRule567{100: {Maximum: 100, Durability: 50, Create: map[int32]map[uint32]uint32{0: {200: 3}}, Quality: map[int32]map[uint32]uint32{0: {200: 2}}, Options: map[uint16]bool{20108: true}}}
	if _, e := s.db.Exec("INSERT INTO stackable_items VALUES(?,121,200,5)", role); e != nil {
		t.Fatal(e)
	}
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[1:], 100)
	r, e := ParseSole567(2290, b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "create", b, r, rules, 0, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "create", b, r, rules, 0, false); e != nil {
		t.Fatal(e)
	}
	var id int64
	var slot uint16
	var state []byte
	if e = s.db.QueryRow("SELECT i.id,i.slot,g.state FROM items i JOIN item_growth g ON i.id=g.item_id WHERE i.character_id=? AND i.template=100", role).Scan(&id, &slot, &state); e != nil {
		t.Fatal(e)
	}
	state[203] = 90
	state[132] = 7
	state[180] = 91
	if _, e = s.db.Exec("UPDATE item_growth SET state=? WHERE item_id=?", state, id); e != nil {
		t.Fatal(e)
	}
	b = make([]byte, 16)
	binary.LittleEndian.PutUint16(b[2:], slot)
	r, e = ParseSole567(2289, b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "precision", b, r, rules, 20, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "precision", b, r, rules, 5, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "again", b, r, rules, 5, false); e == nil {
		t.Fatal("max precision charged")
	}
	b = make([]byte, 16)
	binary.LittleEndian.PutUint16(b[2:], slot)
	binary.LittleEndian.PutUint32(b[6:], 100)
	binary.LittleEndian.PutUint16(b[10:], 20108)
	r, e = ParseSole567(2475, b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "option", b, r, rules, 0, false); e != nil {
		t.Fatal(e)
	}
	var got []byte
	if e = s.db.QueryRow("SELECT state FROM item_growth WHERE item_id=?", id).Scan(&got); e != nil {
		t.Fatal(e)
	}
	state[203] = 100
	binary.LittleEndian.PutUint16(state[154:], 20108)
	if !bytes.Equal(state, got) {
		t.Fatal("raw fields not preserved")
	}
	var count int
	if e = s.db.QueryRow("SELECT count(*) FROM stackable_items WHERE character_id=? AND template=200", role).Scan(&count); e != nil || count != 0 {
		t.Fatal(e, count)
	}
}

func TestSoleResealWear567(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	id := uint32(100354181)
	rules := map[uint32]SoleRule567{id: {Maximum: 100, Durability: 50}}
	if _, e := s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,9,?,50,'sole-fixture')", role, id); e != nil {
		t.Fatal(e)
	}
	var instance int64
	if e := s.db.QueryRow("SELECT id FROM items WHERE character_id=? AND template=?", role, id).Scan(&instance); e != nil {
		t.Fatal(e)
	}
	state := make([]byte, 212)
	binary.LittleEndian.PutUint16(state, 9)
	binary.LittleEndian.PutUint32(state[2:], id)
	state[10] = 17
	state[132] = 7
	state[203] = 100
	if _, e := s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,'fixture')", instance, role, state); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("INSERT INTO stackable_items VALUES(?,121,10404807,200),(?,122,10404719,500),(?,123,10361516,1),(?,124,10401346,10000)", role, role, role, role); e != nil {
		t.Fatal(e)
	}
	b := make([]byte, 16)
	binary.LittleEndian.PutUint16(b, 9)
	binary.LittleEndian.PutUint32(b[2:], id)
	req, e := ParseSole567(81, b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "reseal", b, req, rules, 0, false); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "reseal", b, req, rules, 0, false); e != nil {
		t.Fatal(e)
	}
	var got []byte
	if e = s.db.QueryRow("SELECT state FROM item_growth WHERE item_id=?", instance).Scan(&got); e != nil {
		t.Fatal(e)
	}
	state[10] = 49
	state[13] = 1
	if !bytes.Equal(got, state) {
		t.Fatal("seal fields")
	}
	if _, e = s.SwapEquipmentSlots(ctx, role, 0, 9, 3, 23, id, 0); e != nil {
		t.Fatal(e)
	}
	if e = s.db.QueryRow("SELECT state FROM item_growth WHERE item_id=?", instance).Scan(&got); e != nil {
		t.Fatal(e)
	}
	state[13] = 0
	if !bytes.Equal(got, state) {
		t.Fatal("wear unseal fields")
	}
}

func TestSoleSharedVaultPayment567(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if e := s.OpenQuestsAndWallets(ctx); e != nil {
		t.Fatal(e)
	}
	var account string
	if _, e := s.db.Exec("UPDATE characters SET account='fixture-owned' WHERE id=?", role); e != nil {
		t.Fatal(e)
	}
	if e := s.db.QueryRow("SELECT account FROM characters WHERE id=?", role).Scan(&account); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("CREATE TABLE account_vaults(account TEXT PRIMARY KEY,slots INTEGER,legacy_slots INTEGER,gold INTEGER);CREATE TABLE account_vault_items(account TEXT,slot INTEGER,template INTEGER,quantity INTEGER,item_id INTEGER,state BLOB); INSERT INTO account_vaults VALUES('fixture-owned',10,10,50),('other',10,10,100)"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("INSERT INTO wallets(character_id,gold) VALUES(?,100) ON CONFLICT(character_id) DO UPDATE SET gold=100", role); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("INSERT INTO stackable_items VALUES(?,121,200,2)", role); e != nil {
		t.Fatal(e)
	}
	if e := s.ensureVaultTables(ctx, s.db); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("INSERT INTO vault_stackables VALUES(?,1,200,1)", role); e != nil {
		t.Fatal(e)
	}
	state := make([]byte, 212)
	binary.LittleEndian.PutUint32(state[2:], 200)
	binary.LittleEndian.PutUint32(state[6:], 5)
	state[132] = 7
	if _, e := s.db.Exec("INSERT INTO account_vault_items VALUES('fixture-owned',0,200,5,0,?),('other',0,200,5,0,?)", state, state); e != nil {
		t.Fatal(e)
	}
	r := map[uint32]SoleRule567{100: {Maximum: 100, Create: map[int32]map[uint32]uint32{0: {0: 70, 200: 6}}, Durability: 50}}
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b[1:], 100)
	req, e := ParseSole567(2290, b)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "shared-create", b, req, r, 0, true); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChangeSole567(ctx, role, "shared-create", b, req, r, 0, true); e != nil {
		t.Fatal(e)
	}
	var q uint32
	var got []byte
	if e = s.db.QueryRow("SELECT quantity,state FROM account_vault_items WHERE account=?", account).Scan(&q, &got); e != nil {
		t.Fatal(e)
	}
	binary.LittleEndian.PutUint32(state[6:], 2)
	if q != 2 || !bytes.Equal(got, state) {
		t.Fatal(q)
	}
	var gold uint32
	if e = s.db.QueryRow("SELECT gold FROM account_vaults WHERE account=?", account).Scan(&gold); e != nil || gold != 0 {
		t.Fatal(gold, e)
	}
	if e = s.db.QueryRow("SELECT gold FROM wallets WHERE character_id=?", role).Scan(&gold); e != nil || gold != 80 {
		t.Fatal(gold, e)
	}
	if e = s.db.QueryRow("SELECT gold FROM account_vaults WHERE account='other'").Scan(&gold); e != nil || gold != 100 {
		t.Fatal(gold, e)
	}
}
