package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
)

func TestVaultStage49ActualRegisteredItems567(t *testing.T) {
	cache, save := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_VAULT_STAGE49")
	if cache == "" || save == "" {
		t.Skip("requires current real PVF and isolated vault capture")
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
	gear, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	data, e := os.ReadFile(save)
	check(e)
	path := filepath.Join(t.TempDir(), "vault-capture.sqlite")
	check(os.WriteFile(path, data, 0600))
	store, e := characters.Open(path)
	check(e)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	pending := true
	if !completeSelectorReturnOnTownMove567(&pending, true, true, true, true) || !artifactReturnReady567(pending, false, false, false, false) {
		t.Fatal("vault gate still blocked")
	}
	for _, fixture := range []struct {
		src, dst uint16
		template uint32
		id       int64
	}{{19, 252, 400330836, 8615}, {18, 244, 101040730, 8608}} {
		items, e := store.Items(ctx, 1)
		check(e)
		var original characters.Item
		for _, i := range items {
			if i.Space == 0 && i.Slot == fixture.src && i.Template == fixture.template {
				original = i
				break
			}
		}
		if original.ID != fixture.id || len(original.State) != 212 {
			t.Fatalf("actual registered equipment missing: %+v", fixture)
		}
		p, e := store.MoveVaultSlot(ctx, 1, characters.VaultEndpoint{Space: 0, Slot: fixture.src, Template: fixture.template}, characters.VaultEndpoint{Space: 2, Slot: fixture.dst}, 1, gear.Item)
		check(e)
		if p.Present[0] || !p.Present[1] || p.Rows[1].ID != original.ID || !bytes.Equal(p.Rows[1].State, original.State) {
			t.Fatalf("vault move lost original instance/state: %+v", fixture)
		}
		t.Logf("verified actual item %d instance %d %d->%d, intact 212-byte attributes", fixture.template, original.ID, fixture.src, fixture.dst)
		back, e := store.MoveVaultSlot(ctx, 1, characters.VaultEndpoint{Space: 2, Slot: fixture.dst, Template: fixture.template}, characters.VaultEndpoint{Space: 0, Slot: fixture.src}, 1, gear.Item)
		check(e)
		if !back.Present[1] || back.Rows[1].ID != original.ID || !bytes.Equal(back.Rows[1].State, original.State) {
			t.Fatalf("withdrawal lost original instance %d", original.ID)
		}
	}
}
