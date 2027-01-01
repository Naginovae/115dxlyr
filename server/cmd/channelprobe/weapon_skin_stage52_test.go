package main

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// Exact actual 56.7 C1592 request 219/224 and real role1 bag endpoint
// (slot21,101010993,45durability, no item_growth). Only temp DB is used.
func TestWeaponSkinStage52DefaultForge567(t *testing.T) {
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
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	stacks, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, recipe := range []uint32{1, 2} {
		t.Run(string(rune('0'+recipe)), func(t *testing.T) {
			ctx := t.Context()
			p := filepath.Join(t.TempDir(), "forge.sqlite")
			s, e := characters.Open(p)
			if e != nil {
				t.Fatal(e)
			}
			r, e := s.Create(ctx, "Forge", 0, make([]byte, 12))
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
			r.Level = 115
			db, e := sql.Open("sqlite", p)
			if e != nil {
				t.Fatal(e)
			}
			_, e = db.Exec(`INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,21,101010993,45,'selection:1:1798722490185690800:0')`, r.ID)
			if e != nil {
				t.Fatal(e)
			}
			_, e = db.Exec(`INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,153,490704427,1),(?,154,490704411,1)`, r.ID, r.ID)
			if e != nil {
				t.Fatal(e)
			}
			db.Close()
			s, e = characters.Open(p)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			req := []byte{4, byte(recipe), 0, 0, 0, 0, 21, 0}
			allowed := func(id uint32) bool { return id == 101010993 }
			notAllowed := func(id uint32) bool { return false }
			if recipe == 2 {
				if _, handled, e := weaponSkinAcquisition567(s, r, 1592, req, 1, true, gear, stacks, notAllowed); !handled || e == nil {
					t.Fatal("silver non-eligible accepted")
				}
			}
			if _, handled, e := weaponSkinAcquisition567(s, r, 1592, req, 2, false, gear, stacks, allowed); !handled || e == nil {
				t.Fatal("dungeon forge accepted")
			}
			packets, handled, e := weaponSkinAcquisition567(s, r, 1592, req, 219, true, gear, stacks, allowed)
			if !handled || e != nil || len(packets) != 2 || packets[0].ID != 1592 || len(packets[0].Body) != 1 || packets[0].Body[0] != 1 {
				t.Fatalf("forge %v %v %+v", handled, e, packets)
			}
			if packets, handled, e = weaponSkinAcquisition567(s, r, 1592, req, 219, true, gear, stacks, allowed); !handled || e != nil || len(packets) != 1 {
				t.Fatalf("replay %v %v %+v", handled, e, packets)
			}
			owned, e := s.Items(ctx, r.ID)
			if e != nil {
				t.Fatal(e)
			}
			productID, moldKept := uint32(490012391), uint32(490704411)
			if recipe == 2 {
				productID, moldKept = 10308800, 490704427
			}
			var product characters.Item
			seenMold := false
			for _, it := range owned {
				if it.Template == 101010993 {
					t.Fatal("source not consumed")
				}
				if it.Template == productID {
					product = it
				}
				if it.Template == moldKept && it.Quantity == 1 {
					seenMold = true
				}
			}
			if !seenMold || product.ID <= 0 {
				t.Fatal("wrong mold or missing unique product")
			}
			if skin, ok := characters.WeaponSkinProductSource567(product.Template, product.State); !ok || skin != 101010993 {
				t.Fatal("source appearance lost")
			}
			state, e := s.WeaponSkins567(ctx, r.ID, allowed)
			if e != nil || len(state.Owned) != 0 {
				t.Fatal("forge must not prematurely register")
			}
			reg := make([]byte, 80)
			binary.LittleEndian.PutUint16(reg, product.Slot)
			binary.LittleEndian.PutUint32(reg[7:], 199)
			reg[63] = 1
			response, handled, e := weaponSkinAcquisition567(s, r, 507, reg, 224, true, gear, stacks, allowed)
			if !handled || e != nil || len(response) != 3 || response[0].ID != 1545 || response[1].ID != 507 || response[2].ID != 13 {
				t.Fatalf("register %v %v %+v", handled, e, response)
			}
			state, e = s.WeaponSkins567(ctx, r.ID, allowed)
			if e != nil || len(state.Owned) != 1 || state.Owned[0] != 101010993 || state.Selected != 0 {
				t.Fatalf("role-specific registration %+v %v", state, e)
			}
		})
	}
}
