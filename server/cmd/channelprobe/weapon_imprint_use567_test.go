package main

import (
	"bytes"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestWeaponImprintUse567ActualMigration(t *testing.T) {
	src, cache, dir := os.Getenv("DNF_TEST_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if src == "" || cache == "" || dir == "" {
		t.Skip("set current PVF and migrated save")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, e := pvf.OpenScriptCache(cache)
	check(e)
	defer a.Close()
	rules, e := weaponImprintRules567("true", "56.7.15.0", a)
	check(e)
	disabled, e := weaponImprintRules567(weaponImprintDefault567, "56.7.15.0", a)
	check(e)
	if disabled != nil {
		t.Fatal("default enabled")
	}
	if _, e = weaponImprintRules567("true", "56.0.21.0", a); e == nil {
		t.Fatal("wrong client accepted")
	}
	gear, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	source := a.Snapshot().Checksum
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(e)
	gp, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(e)
	hot, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), source)
	check(e)
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	in, e := os.Open(src)
	check(e)
	out, e := os.Create(path)
	check(e)
	_, e = io.Copy(out, in)
	check(e)
	check(in.Close())
	check(out.Close())
	store, e := characters.Open(path)
	check(e)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	roles, e := store.List(ctx)
	check(e)
	var captured []byte
	if fixture := os.Getenv("DNF_TEST_IMPRINT_REQUEST"); fixture != "" {
		captured, e = os.ReadFile(fixture)
		check(e)
		if !bytes.Equal(captured, []byte{0, 3, 12, 0, 91, 0, 0, 0}) {
			t.Fatal("unexpected 56.7.15 actual C2077 capture")
		}
	}
	for _, role := range roles {
		if len(captured) != 0 && role.ID != 1 {
			continue
		}
		items, e := store.Items(ctx, role.ID)
		check(e)
		var worn, old, newCoupon characters.Item
		for _, i := range items {
			if i.Space == 3 && i.Slot == 12 && len(i.State) == 212 && rules[binary.LittleEndian.Uint32(i.State[208:])].Ticket != 0 {
				worn = i
				break
			}
		}
		if worn.ID == 0 {
			continue
		}
		def, ok := gear.Item(worn.Template)
		if !ok {
			continue
		}
		oldID := binary.LittleEndian.Uint32(worn.State[208:])
		for _, i := range items {
			if i.Space == 0 && i.Quantity > 0 {
				if i.Template == oldID {
					old = i
				} else if rules[i.Template].Eligible(def) && (len(captured) == 0 || i.Slot == binary.LittleEndian.Uint16(captured[4:6])) {
					newCoupon = i
				}
			}
		}
		if old.Quantity == 0 || newCoupon.Quantity == 0 {
			continue
		}
		trees, _, e := loadRoleSkillTrees(store, role, starter, gp, hot)
		check(e)
		allowed := weaponSkinAllowed567(starter, gear, role, trees)
		if !allowed(worn.Template) {
			t.Fatal("actual role weapon unexpectedly ineligible")
		}
		p := make([]byte, 8)
		p[0] = 0x10
		p[1] = 3
		binary.LittleEndian.PutUint16(p[2:], worn.Slot)
		if len(captured) != 0 {
			copy(p, captured)
			if worn.Template != 101040834 || newCoupon.Template != 490040532 || oldID != 490043407 {
				t.Fatal("capture did not match actual saved weapon/coupon")
			}
		}
		invoke := func(ticket characters.Item, seq uint16, when time.Time, success bool) {
			t.Helper()
			binary.LittleEndian.PutUint16(p[4:], ticket.Slot)
			packets, e := handleWeaponImprint567(store, role, p, seq, true, rules, gear, allowed, when)
			if success {
				check(e)
				if len(packets) == 0 || packets[len(packets)-1].ID != 2077 || packets[len(packets)-1].Body[0] != 1 {
					t.Fatal("missing success response")
				}
			} else if e == nil {
				t.Fatal("unexpected imprint success")
			}
		}
		now := time.UnixMilli(1798732800000)
		invoke(newCoupon, 1, now, true)
		invoke(newCoupon, 1, now, true)
		expected := append([]byte(nil), worn.State...)
		binary.LittleEndian.PutUint32(expected[208:], newCoupon.Template)
		checkState := func(want []byte) {
			t.Helper()
			rows, e := store.Items(ctx, role.ID)
			check(e)
			for _, i := range rows {
				switch {
				case i.ID == worn.ID:
					if !bytes.Equal(i.State, want) {
						t.Fatal("non-imprint bytes changed")
					}
				case i.Space == 0 && i.Slot == old.Slot:
					if i.Quantity != old.Quantity {
						t.Fatal("reusable old coupon consumed")
					}
				case i.Space == 0 && i.Slot == newCoupon.Slot:
					if i.Quantity != newCoupon.Quantity {
						t.Fatal("reusable new coupon consumed")
					}
				}
			}
		}
		checkState(expected)
		invoke(old, 2, now.Add(time.Minute), true)
		checkState(worn.State)
		invoke(newCoupon, 3, now.Add(time.Hour), false)
		checkState(worn.State)
		invoke(newCoupon, 4, now.Add(24*time.Hour), true)
		checkState(expected)
		t.Logf("actual persisted weapon %d: original and replacement %d/%d, 208-only, reusable coupons, replay, exact 24h", worn.Template, old.Template, newCoupon.Template)
		return
	}
	t.Fatal("actual migrated imprint plus both reusable eligible coupons not found")
}
func TestWeaponImprintUse567Request(t *testing.T) {
	for _, action := range []byte{0x01, 0x11, 0x40, 0x80, 0xC0, 0xFF} {
		p := []byte{action, 3, 12, 0, 91, 0, 0, 0}
		if _, e := parseWeaponImprint567(p); e == nil {
			t.Fatalf("unknown request action accepted: %x", action)
		}
	}
	for _, action := range []byte{0x00, 0x10, 0x50, 0xd0} {
		p := []byte{action, 3, 12, 0, 90, 0, 0, 0}
		if _, e := parseWeaponImprint567(p); e != nil {
			t.Fatal(e)
		}
		p[7] = 1
		if _, e := parseWeaponImprint567(p); e == nil {
			t.Fatal("unknown reserved byte accepted")
		}
	}
}

// All five current PVF groups must traverse the real C2077 handler, including
// bag-only Bakal fusion stones. Use an isolated copy of the real 71-role save.
func TestWeaponImprintAllFive567ActualPVF(t *testing.T) {
	src, cache, dir := os.Getenv("DNF_TEST_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if src == "" || cache == "" || dir == "" {
		t.Skip("requires exact PVF and isolated save")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	ctx := t.Context()
	a, e := pvf.OpenScriptCache(cache)
	check(e)
	defer a.Close()
	rules, e := weaponImprintRules567("true", "56.7.15.0", a)
	check(e)
	gear, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	source := a.Snapshot().Checksum
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(e)
	gp, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(e)
	hot, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), source)
	check(e)
	data, e := os.ReadFile(src)
	check(e)
	path := filepath.Join(t.TempDir(), "all-five.sqlite")
	check(os.WriteFile(path, data, 0600))
	store, e := characters.Open(path)
	check(e)
	defer func() {
		if store != nil {
			store.Close()
		}
	}()
	check(store.OpenGameplay(ctx))
	roles, e := store.List(ctx)
	check(e)
	var role characters.Role
	for _, r := range roles {
		if r.ID == 1 {
			role = r
			break
		}
	}
	if role.ID == 0 {
		t.Fatal("actual sword master missing")
	}
	trees, _, e := loadRoleSkillTrees(store, role, starter, gp, hot)
	check(e)
	allowed := weaponSkinAllowed567(starter, gear, role, trees)
	items, e := store.Items(ctx, role.ID)
	check(e)
	used := map[uint16]bool{}
	for _, i := range items {
		if i.Space == 0 {
			used[i.Slot] = true
		}
	}
	take := func(min, max uint16) uint16 {
		t.Helper()
		for n := min; n <= max; n++ {
			if !used[n] {
				used[n] = true
				return n
			}
		}
		t.Fatal("no free fixture slot")
		return 0
	}
	check(store.Close())
	store = nil
	for idx, ticket := range []uint32{490028417, 490035586, 490038614, 490040532, 490043407} {
		rule := rules[ticket]
		ids := make([]uint32, 0, len(rule.WeaponIDs))
		for id := range rule.WeaponIDs {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		var target catalog.Item
		for _, id := range ids {
			def, ok := gear.Item(id)
			if !ok || !rule.Eligible(def) || int32(role.Level) < def.MinimumLevel {
				continue
			}
			if ticket == 490028417 && def.Kind == "[amalgamation stone]" || def.Kind == "[weapon]" && allowed(id) {
				target = def
				break
			}
		}
		if target.ID == 0 {
			t.Fatalf("no real eligible weapon for %d", ticket)
		}
		if ticket == 490028417 && target.Kind != "[amalgamation stone]" {
			t.Fatal("Bakal stone not covered")
		}
		weaponSlot, ticketSlot := take(9, 64), take(65, 126)
		db, e := sql.Open("sqlite", path)
		check(e)
		_, e = db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,?,?,?,?,?)", role.ID, 0, weaponSlot, target.ID, target.Durability, fmt.Sprintf("test-imprint-%d", ticket))
		check(e)
		_, e = db.Exec("INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,?,?,?)", role.ID, ticketSlot, ticket, 1)
		check(e)
		check(db.Close())
		store, e = characters.Open(path)
		check(e)
		check(store.OpenGameplay(ctx))
		rows, e := store.Items(ctx, role.ID)
		check(e)
		var original characters.Item
		for _, i := range rows {
			if i.Space == 0 && i.Slot == weaponSlot {
				original = i
				break
			}
		}
		before := gamewire.InventoryStateRecord(original)
		if original.ID == 0 {
			t.Fatal("fixture target missing")
		}
		req := []byte{0, 0, 0, 0, 0, 0, 0, 0}
		binary.LittleEndian.PutUint16(req[2:], weaponSlot)
		binary.LittleEndian.PutUint16(req[4:], ticketSlot)
		seq := uint16(100 + idx)
		now := time.UnixMilli(1798732800000).Add(10 * time.Hour * 24)
		pp, e := handleWeaponImprint567(store, role, req, seq, true, rules, gear, allowed, now)
		check(e)
		if len(pp) != 2 || pp[0].ID != 14 || pp[1].ID != 2077 || pp[1].Body[0] != 1 || binary.LittleEndian.Uint32(pp[1].Body[1:]) != ticket {
			t.Fatalf("bad native ack %d: %+v", ticket, pp)
		}
		expected := append([]byte(nil), before[:]...)
		binary.LittleEndian.PutUint32(expected[208:], ticket)
		rows, e = store.Items(ctx, role.ID)
		check(e)
		var targetFound, couponFound bool
		for _, i := range rows {
			if i.ID == original.ID {
				targetFound = true
				if !bytes.Equal(i.State, expected) {
					t.Fatalf("%d changed non-imprint bytes", ticket)
				}
			}
			if i.Space == 0 && i.Slot == ticketSlot {
				couponFound = true
				if i.Template != ticket || i.Quantity != 1 {
					t.Fatalf("%d coupon consumed", ticket)
				}
			}
		}
		if !targetFound || !couponFound {
			t.Fatal("target or coupon disappeared")
		}
		replay, e := handleWeaponImprint567(store, role, req, seq, true, rules, gear, allowed, now)
		check(e)
		if len(replay) != 1 || !bytes.Equal(replay[0].Body, pp[1].Body) {
			t.Fatal("replay changed")
		}
		check(store.Close())
		store = nil
		db, e = sql.Open("sqlite", path)
		check(e)
		var until int64
		check(db.QueryRow("SELECT until_ms FROM character_item_cooldown WHERE character_id=? AND cooldown_key=?", role.ID, fmt.Sprintf("weapon-imprint:%d", ticket)).Scan(&until))
		check(db.Close())
		if until != now.UnixMilli()+int64(rule.CooldownMS) {
			t.Fatalf("invalid cooldown %d", ticket)
		}
		t.Logf("current coupon %d -> %d %s, reusable and 24h cooldown", ticket, target.ID, target.Kind)
	}
}
