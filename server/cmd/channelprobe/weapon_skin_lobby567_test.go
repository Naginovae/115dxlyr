package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestWeaponSkinStage63Lobby567(t *testing.T) {
	dir, original := os.Getenv("DNF_TEST_CATALOG_DIR"), os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if dir == "" || original == "" {
		t.Skip("requires current PVF and pre-stage63 checkpoint")
	}
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	raw, e := os.ReadFile(original)
	check(e)
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	check(os.WriteFile(path, raw, 0600))
	db, e := characters.Open(path)
	check(e)
	defer func() { db.Close() }()
	check(db.OpenGameplay(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	check(db.OpenWorld(ctx))
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(e)
	defer a.Close()
	a.SetPermanentItems(true)
	wc, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(e)
	table, e := world.LoadChannelTownTable(a, &wc)
	check(e)
	raids := localRaidChannels{types: []uint32{113}, table: table, wc: &wc}
	roles, e := db.List(ctx)
	check(e)
	var role, other characters.Role
	for _, r := range roles {
		if r.ID == 1 {
			role = r
		}
		if r.Profession != 0 && other.ID == 0 {
			other = r
		}
	}
	if role.ID != 1 || role.Profession != 0 || role.Growth != 1 || other.ID == 0 {
		t.Fatal("actual role checkpoint absent")
	}
	land, e := raids.landing(ctx, db, role, true, 113)
	check(e)
	if land.Town != 230 || land.Area != 0 || land.X != 562 || land.Y != 234 {
		t.Fatalf("unexpected real lobby landing %+v", land)
	}
	town := &world.Session{Catalog: &wc, Store: db, Role: role, Position: land, Transient: true}
	var proof weaponSkinLobby567
	// Actual C36 request21/22 from stage63. The third request has an
	// unconfirmed extra context and must not create an arrival proof.
	raw, e = hex.DecodeString("e6000000000000003202ea0000e6000000000000000000000000000000000000")
	check(e)
	req, e := gamewire.DecodeAreaChange(raw)
	check(e)
	bad := req
	bad.Tail = [2]byte{1, 0}
	if proof.ready(113, role, town, false) || proof.confirmArrival(raids, 113, role.ID, town, bad) {
		t.Fatal("unconfirmed lobby accepted")
	}
	bad = req
	bad.Area = 1
	if proof.confirmArrival(raids, 113, role.ID, town, bad) {
		t.Fatal("cross-area confirmation accepted")
	}
	bad = req
	bad.X++
	if proof.confirmArrival(raids, 113, role.ID, town, bad) {
		t.Fatal("wrong coordinates accepted")
	}
	if !proof.confirmArrival(raids, 113, role.ID, town, req) || !proof.ready(113, role, town, false) || !proof.confirmArrival(raids, 113, role.ID, town, req) {
		t.Fatal("real lobby arrival rejected")
	}
	if proof.ready(113, role, town, true) || proof.ready(22, role, town, false) || proof.ready(113, other, town, false) || (weaponSkinLobby567{}).ready(113, role, town, false) {
		t.Fatal("battle, changed channel/role or reselect accepted")
	}
	// Stage63 actual move to the adjacent recruiting room, then C35.
	moveBody, e := hex.DecodeString("e6000000010000003e01a30005e6000000000000000000000000000000000000")
	check(e)
	_, e = town.Handle(36, moveBody)
	check(e)
	if proof.ready(113, role, town, false) {
		t.Fatal("previous-area proof survived a portal")
	}
	posBody, e := hex.DecodeString("3e01a300052c0100")
	check(e)
	_, e = town.Handle(35, posBody)
	check(e)
	if !proof.confirmPosition(raids, 113, role.ID, town) || !proof.ready(113, role, town, false) {
		t.Fatal("validated waiting room movement did not confirm")
	}
	source := a.Snapshot().Checksum
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(e)
	gp, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(e)
	hotbar, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), source)
	check(e)
	gear, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	trees, _, e := loadRoleSkillTrees(db, role, starter, gp, hotbar)
	check(e)
	allowed := weaponSkinAllowed567(starter, gear, role, trees)
	otherTrees, _, e := loadRoleSkillTrees(db, other, starter, gp, hotbar)
	check(e)
	otherAllowed := weaponSkinAllowed567(starter, gear, other, otherTrees)
	if otherAllowed(101010975) || otherAllowed(101040561) {
		t.Fatal("wrong profession accepted by real PVF")
	}
	initial, e := db.WeaponSkins567(ctx, role.ID, allowed)
	check(e)
	before, e := db.Items(ctx, role.ID)
	check(e)
	var worn bool
	for _, it := range before {
		if it.Space == 3 && it.Slot == 12 && len(it.State) > 132 {
			worn = true
		}
	}
	if !worn {
		t.Fatal("actual worn weapon absent")
	}
	selectSkin := func(id uint32, ready bool, eligible func(uint32) bool, want bool) {
		t.Helper()
		// Matches both real 88-byte C1565 requests 41/42, and clear.
		b := make([]byte, 88)
		b[0] = 4
		binary.LittleEndian.PutUint32(b[8:], id)
		packets, handled, e := handleWeaponSkinSelect567(db, role, b, ready, eligible)
		if !handled || (e == nil) != want {
			t.Fatalf("selection %d ready=%v: %v", id, ready, e)
		}
		if want {
			if len(packets) != 2 || packets[0].ID != 1546 || packets[1].ID != 1565 || binary.LittleEndian.Uint32(packets[0].Body[1:]) != id || !bytes.Equal(packets[1].Body[1:89], b) {
				t.Fatal("incorrect native response")
			}
		}
	}
	for _, id := range []uint32{101010975, 101040561} {
		if !allowed(id) {
			t.Fatalf("actual role skin %d rejected by PVF career", id)
		}
		selectSkin(id, proof.ready(113, role, town, true), allowed, false)
		selectSkin(id, proof.ready(113, role, town, false), allowed, true)
	}
	// Ordinary-town route remains usable and explicit clearing persists.
	selectSkin(0, true, allowed, true)
	selectSkin(101010975, true, allowed, true)
	selectSkin(101040561, true, otherAllowed, false)
	db.Close()
	db, e = characters.Open(path)
	check(e)
	check(db.OpenGameplay(ctx))
	latest, e := db.WeaponSkins567(ctx, role.ID, allowed)
	check(e)
	if latest.Selected != 101010975 || !reflect.DeepEqual(initial.Owned, latest.Owned) {
		t.Fatal("ownership or selection lost on relog")
	}
	after, e := db.Items(ctx, role.ID)
	check(e)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("cosmetic selection altered real equipment, imprint, reinforcement or forging")
	}
}
