package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestOathReinforceActualOperations567(t *testing.T) {
	path, extra := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_OATH_REINFORCE_CACHE")
	if path == "" || extra == "" {
		t.Skip("requires actual 567 source")
	}
	a, e := pvf.OpenScriptCache(extra)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadOathReinforceRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	if e = rules.ValidatePayments(a); e != nil {
		t.Fatal(e)
	}
	amount := []uint32{100, 200, 300, 400, 100, 150, 200, 250, 300}
	count := []uint32{40, 80, 120, 160, 12, 16, 20, 24, 28}
	for tier := byte(1); tier <= 9; tier++ {
		one, ok := rules.Price(tier, 1)
		two, ok2 := rules.Price(tier, 2)
		material := uint32(10421371)
		if tier >= 5 {
			material = 10424498
		}
		if !ok || !ok2 || one != (catalog.OathReinforcePrice567{Currency: 10401346, Amount: amount[tier-1], Material: material, Count: count[tier-1]}) || two != (catalog.OathReinforcePrice567{Currency: 0, Amount: amount[tier-1] * 5000, Material: material, Count: count[tier-1]}) || rules.Fame(uint32(tier)) != 400*uint32(tier) {
			t.Fatal("actual cost/fame mismatch", tier, one, two)
		}
	}
	b, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	lookup, e := catalog.NewPVFEquipmentLookup(b)
	if e != nil {
		t.Fatal(e)
	}
	groups, e := lookup.OathSelections()
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "oath.sqlite")
	s, e := Open(file)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	for _, f := range []func(context.Context) error{s.OpenGameplay, s.OpenQuests} {
		if e = f(ctx); e != nil {
			t.Fatal(e)
		}
	}
	mk := func(name string) Role {
		r, e := s.Create(ctx, name, 0, make([]byte, 12))
		if e != nil {
			t.Fatal(e)
		}
		if _, _, e = s.AddExperience(ctx, r.ID, name, 1, func(uint64) byte { return 115 }); e != nil {
			t.Fatal(e)
		}
		return r
	}
	r := mk("OathA")
	other := mk("OathB")
	if _, e = s.db.Exec("UPDATE characters SET account='other' WHERE id=?", other.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.ImportOathReinforce567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.UpgradeOathReinforce567(ctx, r.ID, 1, 1, rules, groups); e == nil {
		t.Fatal("upgrade without equipped oath")
	}
	it, e := s.Collect(ctx, r.ID, "actual oath", 100610072, 0)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.SwapOathEquipment(ctx, r.ID, 0, it.Slot, 3, 49, it.Template, 0, lookup.Item); e != nil {
		t.Fatal(e)
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e = s.db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(`CREATE TABLE character_vaults(character_id INTEGER PRIMARY KEY,slots INTEGER NOT NULL);CREATE TABLE vault_stackables(character_id INTEGER,slot INTEGER,template INTEGER,quantity INTEGER,PRIMARY KEY(character_id,slot));CREATE TABLE account_vaults(account TEXT PRIMARY KEY,slots INTEGER,gold INTEGER);CREATE TABLE account_vault_items(account TEXT,slot INTEGER,template INTEGER,quantity INTEGER,item_id INTEGER,state BLOB,PRIMARY KEY(account,slot));CREATE TABLE account_vault_stack_state(character_id INTEGER,space INTEGER,slot INTEGER,template INTEGER,state BLOB,PRIMARY KEY(character_id,space,slot))`)
	exec("INSERT INTO character_vaults VALUES(?,?)", r.ID, 264)
	exec("INSERT INTO account_vaults VALUES('local-stage1',20,9000000),('other',20,8000000)")
	raw := func(slot uint16, id, q uint32) []byte {
		b := make([]byte, 212)
		binary.LittleEndian.PutUint16(b, slot)
		binary.LittleEndian.PutUint32(b[2:], id)
		binary.LittleEndian.PutUint32(b[6:], q)
		return b
	}
	exec("INSERT INTO stackable_items VALUES(?,?,?,?)", r.ID, 121, 10401346, 45)
	exec("INSERT INTO stackable_items VALUES(?,?,?,?)", r.ID, 122, 10421371, 10)
	exec("INSERT INTO vault_stackables VALUES(?,?,?,?)", r.ID, 0, 10421371, 10)
	exec("INSERT INTO account_vault_items VALUES('local-stage1',0,10401346,55,0,?),('local-stage1',1,10421371,25,0,?),('other',0,10421371,999,0,?)", raw(0, 10401346, 55), raw(1, 10421371, 25), raw(0, 10421371, 999))
	v, replay, e := s.UpgradeOathReinforce567(ctx, r.ID, 1, 1, rules, groups)
	if e != nil || replay || v.Level != 1 {
		t.Fatal("first actual tier", v, replay, e)
	}
	var remain, otherQty, bankGold int
	var rawLeft []byte
	if e = s.db.QueryRow("SELECT quantity,state FROM account_vault_items WHERE account='local-stage1' AND slot=1").Scan(&remain, &rawLeft); e != nil || remain != 5 || binary.LittleEndian.Uint32(rawLeft[6:]) != 5 {
		t.Fatal("shared vault exact quantity", remain, e)
	}
	if e = s.db.QueryRow("SELECT quantity FROM account_vault_items WHERE account='other' AND slot=0").Scan(&otherQty); e != nil || otherQty != 999 {
		t.Fatal("account isolation", otherQty, e)
	}
	if v, replay, e = s.UpgradeOathReinforce567(ctx, r.ID, 1, 1, rules, groups); e != nil || !replay || v.Level != 1 {
		t.Fatal("replay", v, replay, e)
	}
	if _, _, e = s.UpgradeOathReinforce567(ctx, r.ID, 1, 2, rules, groups); e == nil {
		t.Fatal("conflicting replay")
	}
	exec("INSERT INTO wallets VALUES(?,?) ON CONFLICT(character_id) DO UPDATE SET gold=excluded.gold", r.ID, 1000000)
	if _, _, e = s.UpgradeOathReinforce567(ctx, r.ID, 2, 2, rules, groups); e == nil {
		t.Fatal("insufficient material accepted")
	}
	gold, e := s.Gold(ctx, r.ID)
	if e != nil || gold != 1000000 {
		t.Fatal("gold not rolled back", gold, e)
	}
	if e = s.db.QueryRow("SELECT quantity FROM account_vault_items WHERE account='local-stage1' AND slot=1").Scan(&remain); e != nil || remain != 5 {
		t.Fatal("vault not rolled back", remain, e)
	}
	exec("INSERT INTO stackable_items VALUES(?,?,?,?)", r.ID, 122, 10421371, 1000)
	exec("INSERT INTO stackable_items VALUES(?,?,?,?)", r.ID, 123, 10424498, 1000)
	exec("INSERT INTO stackable_items VALUES(?,?,?,?)", r.ID, 121, 10401346, 5000)
	exec("INSERT INTO account_vault_stack_state VALUES(?,?,?,?,?)", r.ID, 0, 122, 10421371, raw(122, 10421371, 1000))
	if v, replay, e = s.UpgradeOathReinforce567(ctx, r.ID, 2, 2, rules, groups); e != nil || replay || v.Level != 2 {
		t.Fatal("second tier", v, e)
	}
	if e = s.db.QueryRow("SELECT state FROM account_vault_stack_state WHERE character_id=? AND space=0 AND slot=122", r.ID).Scan(&rawLeft); e != nil || binary.LittleEndian.Uint32(rawLeft[6:]) != 920 {
		t.Fatal("raw bag metadata stale", e)
	}
	if e = s.db.QueryRow("SELECT gold FROM account_vaults WHERE account='local-stage1'").Scan(&bankGold); e != nil || bankGold != 9000000 {
		t.Fatal("bank gold spent against native rule", bankGold, e)
	}
	exec("UPDATE wallets SET gold=10000000 WHERE character_id=?", r.ID)
	for lvl := byte(3); lvl <= 9; lvl++ {
		group := byte(1 + lvl%2)
		v, replay, e = s.UpgradeOathReinforce567(ctx, r.ID, lvl, group, rules, groups)
		if e != nil || replay || v.Level != uint32(lvl) {
			t.Fatal("tier", lvl, v, e)
		}
	}
	if _, _, e = s.UpgradeOathReinforce567(ctx, r.ID, 10, 1, rules, groups); e == nil {
		t.Fatal("tier ten accepted")
	}
	if _, e = s.ChangeOathOption567(ctx, r.ID, 9, 3, rules, groups); e == nil {
		t.Fatal("fourth option")
	}
	v, e = s.ChangeOathOption567(ctx, r.ID, 9, 2, rules, groups)
	if e != nil || v.Choices[8] != 2 {
		t.Fatal("actual option", v, e)
	}
	if fame, e := s.OathReinforceFame567(ctx, r.ID, 115, rules); e != nil || fame != 3600 {
		t.Fatal("fame", fame, e)
	}
	s.Close()
	s, e = Open(file)
	if e != nil {
		t.Fatal(e)
	}
	v, e = s.ReadOathReinforce567(ctx, r.ID)
	if e != nil || v.Level != 9 || v.Choices[8] != 2 {
		t.Fatal("relogin persisted state", v, e)
	}
	if v, e = s.ReadOathReinforce567(ctx, other.ID); e != nil || v.Level != 0 {
		t.Fatal("character state leak", v, e)
	}
}

func TestOathReinforceMigratedSave567(t *testing.T) {
	original, extra := os.Getenv("DNF_TEST_OATH_SAVE"), os.Getenv("DNF_TEST_OATH_REINFORCE_CACHE")
	if original == "" || extra == "" {
		t.Skip("requires actual migrated backup and source")
	}
	a, e := pvf.OpenScriptCache(extra)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadOathReinforceRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(original)
	if e != nil {
		t.Fatal(e)
	}
	copyPath := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(copyPath, b, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	if e = s.ImportOathReinforce567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	if e = s.ImportOathReinforce567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	var count int
	if e = s.db.QueryRow("SELECT count(*) FROM character_oath_reinforce567").Scan(&count); e != nil || count != 1 {
		t.Fatal("actual saved native row count", count, e)
	}
	v, e := s.ReadOathReinforce567(ctx, 1)
	if e != nil || v.Level != 9 || v.Choices != [9]byte{} {
		t.Fatal("actual role1 saved state", v, e)
	}
	if fame, e := s.OathReinforceFame567(ctx, 1, 115, rules); e != nil || fame != 3600 {
		t.Fatal("actual role1 fame", fame, e)
	}
	for _, id := range []int64{2, 22, 25, 71} {
		v, e = s.ReadOathReinforce567(ctx, id)
		if e != nil || v.Level != 0 {
			t.Fatal("other role incorrectly promoted", id, v, e)
		}
	}
}
