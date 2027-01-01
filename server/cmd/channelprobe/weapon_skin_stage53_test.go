package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Real stage53 request80 and request84: 80 bytes, source slot75, action199,
// count1; product state created by successful native recipe1 and still valid.
func TestWeaponSkinStage53Register199567(t *testing.T) {
	root := os.Getenv("DNF_TEST_CATALOG_DIR")
	if root == "" {
		t.Skip("real PVF required")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(root, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	stacks, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx := t.Context()
	p := filepath.Join(t.TempDir(), "register.sqlite")
	s, e := characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(ctx, "Forge", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	other, e := s.Create(ctx, "Other", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenQuestsAndWallets(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CollectGold(ctx, r.ID, "fixture-gold", 123456); e != nil {
		t.Fatal(e)
	}
	s.Close()
	db, e := sql.Open("sqlite", p)
	if e != nil {
		t.Fatal(e)
	}
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint16(raw, 75)
	binary.LittleEndian.PutUint32(raw[2:], 490012391)
	binary.LittleEndian.PutUint32(raw[6:], 1)
	binary.LittleEndian.PutUint32(raw[14:], 101010993)
	binary.LittleEndian.PutUint32(raw[56:], 2145916800)
	_, e = db.Exec(`INSERT INTO items(id,character_id,space,slot,template,durability,origin) VALUES(8668,?,0,75,490012391,0,'weapon-skin-forge:1:weapon-skin-forge:1:76:5bb09a7fc28717bf')`, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(8668,?,?,'fixture')`, r.ID, raw)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,76,490704411,1)`, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`CREATE TABLE legacy_character_skin(character_id INTEGER,skin_id INTEGER)`)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`INSERT INTO legacy_character_skin VALUES(?,101010975),(?,101040561),(?,101040575),(?,101040594),(?,101040596)`, r.ID, r.ID, r.ID, r.ID, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	s, e = characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	r.Level = 115
	allowed := func(id uint32) bool {
		return id == 101010993 || id == 101010975 || id == 101040561 || id == 101040575 || id == 101040594 || id == 101040596
	}
	if _, e = s.SelectWeaponSkin567(ctx, r.ID, 101040575, allowed); e != nil {
		t.Fatal(e)
	}
	req := make([]byte, 80)
	req[0] = 75
	req[7] = 199
	req[63] = 1
	if fixture := os.Getenv("DNF_STAGE53_FIXTURE"); fixture != "" {
		b, e := os.ReadFile(fixture)
		if e != nil || !bytes.Equal(b, req) {
			t.Fatalf("actual request differs %v", e)
		}
	}
	if _, handled, e := weaponSkinAcquisition567(s, r, 507, req, 80, true, gear, stacks, func(uint32) bool { return false }); !handled || e == nil {
		t.Fatal("ineligible weapon accepted")
	}
	if packets, handled, e := weaponSkinAcquisition567(s, other, 507, req, 80, true, gear, stacks, allowed); handled || e != nil || len(packets) != 0 {
		t.Fatal("other role claimed product")
	}
	out, handled, e := weaponSkinAcquisition567(s, r, 507, req, 80, true, gear, stacks, allowed)
	if !handled || e != nil || len(out) != 3 || out[0].ID != 1545 || out[2].ID != 13 || out[1].ID != 507 || len(out[1].Body) != 16 || out[1].Body[0] != 1 || out[1].Body[4] != 199 {
		t.Fatalf("actual registration %v %v %+v", handled, e, out)
	}
	if len(out[0].Body) != 40 || binary.LittleEndian.Uint16(out[0].Body[1:3]) != 6 || binary.LittleEndian.Uint16(out[0].Body[27:29]) != 0 {
		t.Fatal("mid-registration malformed six-skin page")
	}
	for i, id := range []uint32{101010975, 101010993, 101040561, 101040575, 101040594, 101040596} {
		if binary.LittleEndian.Uint32(out[0].Body[3+4*i:]) != id {
			t.Fatalf("mid-registration skin missing %d", id)
		}
	}
	state, e := s.WeaponSkins567(ctx, r.ID, allowed)
	if e != nil || len(state.Owned) != 6 || state.Owned[1] != 101010993 || state.Selected != 101040575 {
		t.Fatal("forged original appearance lost")
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	gold, e := s.Gold(ctx, r.ID)
	if e != nil || gold != 123456 || !bytes.Equal(out[2].Body, gamewire.MainInventorySnapshot(items, gold)) {
		t.Fatal("not authoritative full bag snapshot")
	}
	retained := false
	for _, it := range items {
		if it.Template == 490704411 && it.Slot == 76 && it.Quantity == 1 {
			retained = true
		}
		if it.ID == 8668 {
			t.Fatal("product was not consumed")
		}
	}
	if !retained {
		t.Fatal("other bag row lost")
	}
	if p, ok, e := weaponSkinAcquisition567(s, r, 507, req, 80, true, gear, stacks, allowed); !ok || e != nil || len(p) != 1 || !bytes.Equal(p[0].Body, out[1].Body) {
		t.Fatal("replay did not return saved original ACK")
	}
	state, e = s.WeaponSkins567(ctx, other.ID, allowed)
	if e != nil || len(state.Owned) != 0 {
		t.Fatal("incorrect account-wide registration")
	}
}
