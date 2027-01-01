package gamewire

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestWeaponImprint567OriginalStateReadOnly(t *testing.T) {
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint32(raw[2:6], 100)
	binary.LittleEndian.PutUint32(raw[208:], 490043407)
	before := append([]byte(nil), raw...)
	item := characters.Item{ID: 1, Template: 100, Space: 3, Slot: 12, State: raw}
	r := catalog.WeaponImprintRule567{Ticket: 490043407, ReplaceNameType: "synonym imprint michaela", CooldownMS: 86400000, WeaponIDs: map[uint32]bool{100: true}}
	rules := catalog.WeaponImprints567{r.Ticket: r}
	def := catalog.Item{ID: 100, Kind: "[weapon]"}
	if got, ok := MigratedWeaponImprint567(item, def, rules); !ok || got.Ticket != r.Ticket {
		t.Fatal("verified migrated imprint lost")
	}
	if !bytes.Equal(raw, before) {
		t.Fatal("original state mutated")
	}
	wrong := def
	wrong.ID = 101
	if _, ok := MigratedWeaponImprint567(item, wrong, rules); ok {
		t.Fatal("appearance template used as actual weapon identity")
	}
	binary.LittleEndian.PutUint32(raw[208:], 5)
	if _, ok := MigratedWeaponImprint567(item, def, rules); ok {
		t.Fatal("unknown imprint accepted")
	}
}

func TestWeaponImprint567MigratedActualState(t *testing.T) {
	save, cache := os.Getenv("DNF_TEST_MIGRATED_SAVE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if save == "" || cache == "" {
		t.Skip("set migrated save and script cache")
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rules, err := catalog.ImportWeaponImprints567(a)
	if err != nil {
		t.Fatal(err)
	}
	gear, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(save)
	if err != nil {
		t.Fatal(err)
	}
	// Read-only immutable connection: the migrated backup is never written.
	uri := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(abs), RawQuery: "mode=ro&immutable=1"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query(`SELECT i.id,i.space,i.slot,i.template,g.state FROM items i JOIN item_growth g ON g.item_id=i.id WHERE i.space=3 AND i.slot=12`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var item characters.Item
		if err = rows.Scan(&item.ID, &item.Space, &item.Slot, &item.Template, &item.State); err != nil {
			t.Fatal(err)
		}
		if len(item.State) != 212 || binary.LittleEndian.Uint32(item.State[208:]) == 0 {
			continue
		}
		before := append([]byte(nil), item.State...)
		def, ok := gear.Item(item.Template)
		if !ok {
			t.Fatal("stored imprint weapon absent from source")
		}
		rule, ok := MigratedWeaponImprint567(item, def, rules)
		if !ok {
			t.Fatal("stored original imprint is not eligible under current source")
		}
		wire := StoredItemRecord(item)
		if binary.LittleEndian.Uint32(wire[208:]) != rule.Ticket {
			t.Fatal("full inventory delivery lost stored coupon")
		}
		if !bytes.Equal(item.State, before) {
			t.Fatal("imprint recognition modified save")
		}
		count++
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		t.Skip("migrated save has no worn imprints")
	}
	t.Logf("validated %d actual worn imprint state(s), preserved outgoing full inventory bytes", count)
}
