package main

import (
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestCollectBoxGateway567(t *testing.T) {
	ctx := context.Background()
	store, e := characters.Open(filepath.Join(t.TempDir(), "gateway.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	role, e := store.Create(ctx, "CollectGateway", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	rules := &catalog.CollectBox567{Boxes: map[byte]map[uint32]uint32{1: {1001: 1}, 2: {1002: 1}}, Buffs: map[uint32]catalog.CollectBoxBuff567{1: {Fame: 30}}}
	if e = store.OpenCollectBox567(ctx, rules); e != nil {
		t.Fatal(e)
	}
	c := &collectBoxService567{store: store, rules: rules, roles: map[int64]string{}, snapshots: map[string]characters.CollectBoxSnapshot567{}}
	previous := collectBoxes567
	collectBoxes567 = c
	defer func() { collectBoxes567 = previous }()
	previousFame := fameByTemplate
	fameByTemplate = func(uint32) (uint32, error) { return 0, nil }
	defer func() { fameByTemplate = previousFame }()
	if e = c.ensure(role.ID); e != nil {
		t.Fatal(e)
	}
	def := catalog.Item{ID: 1001, Stackable: true, Kind: "[waste]", StackLimit: 3}
	lookup := func(id uint32) (catalog.Item, bool) { return def, id == 1001 }
	given, e := store.CollectStackable(ctx, role.ID, "test-collectbox-orb", 1001, 3)
	if e != nil {
		t.Fatal(e)
	}
	trees := [2][]gamewire.Skill{}
	entry, e := gamewire.UserInfoAddition565(uint16(role.ID), map[string]float32{"[hp max]": 500, "[mp max]": 500}, trees)
	if e != nil {
		t.Fatal(e)
	}
	session := collectBoxSession567{}
	handle := func(seq, cmd uint16, b []byte) ([]gamewire.RaidPacket, bool, error) {
		return session.handle(c, role.ID, seq, cmd, b, time.Now(), entry, nil, trees, 0, lookup)
	}
	packets, changed, e := handle(10, 1015, []byte{1, 0, 0, 0, 0, 0, 0, 0})
	if e != nil || !changed || len(packets) != 3 || packets[0].ID != 1015 || packets[1].ID != 1018 || packets[2].ID != 2 {
		t.Fatal(packets, changed, e)
	}
	req := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16([]byte{1, 0}, given.Slot), 1001)
	packets, changed, e = handle(11, 1016, req)
	if e != nil || !changed || len(packets) != 4 || packets[0].ID != 1016 || packets[1].ID != 14 || packets[2].ID != 1018 || packets[3].ID != 2 {
		t.Fatal(packets, changed, e)
	}
	if binary.LittleEndian.Uint32(packets[1].Body[5:]) != 0xffffffff || binary.LittleEndian.Uint32(packets[3].Body[26:]) != 30 || c.roleFame(role.ID, time.Now()) != 30 {
		t.Fatal("missing cleared slot or actual fame")
	}
	// Another equipment refresh uses the same account projection.
	fresh, e := equipmentDetailBody(entry, role.ID, nil, trees, 0)
	if e != nil {
		t.Fatal(e)
	}
	base := binary.LittleEndian.Uint32(fresh[26:])
	if base != 30 {
		t.Fatal("refresh dropped collectbox", base)
	}
	replay, changed, e := handle(11, 1016, req)
	if e != nil || changed || len(replay) != 1 {
		t.Fatal(replay, changed, e)
	}
	take := append(binary.LittleEndian.AppendUint32([]byte{1}, 1001), make([]byte, 11)...)
	packets, changed, e = handle(12, 1017, take)
	if e != nil || !changed || len(packets) != 4 {
		t.Fatal(packets, changed, e)
	}
	if binary.LittleEndian.Uint32(packets[3].Body[26:]) != 0 || c.roleFame(role.ID, time.Now()) != 0 {
		t.Fatal("take did not remove fame")
	}
	// A delayed earlier placement sequence must not steal the returned orb.
	if _, changed, e = handle(11, 1016, req); e != nil || changed {
		t.Fatal(changed, e)
	}
	snap, e := store.CollectBox567(ctx, role.ID, rules)
	if e != nil || len(snap.Items) != 0 {
		t.Fatal(snap, e)
	}
	bag, e := store.Items(ctx, role.ID)
	if e != nil {
		t.Fatal(e)
	}
	var n uint32
	for _, it := range bag {
		if it.Template == 1001 {
			n += it.Quantity
		}
	}
	if n != 1 {
		t.Fatal("orb count changed", n)
	}
}
func TestCollectBoxRealGatewayRestores567(t *testing.T) {
	backup := os.Getenv("DNF_TEST_COLLECTBOX_LEGACY")
	path := os.Getenv("DNF_TEST_COLLECTBOX_SCRIPTS")
	if backup == "" || path == "" {
		t.Skip("real local source/save required")
	}
	raw, e := os.ReadFile(backup)
	if e != nil {
		t.Fatal(e)
	}
	save := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(save, raw, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(save)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	service, e := configureCollectBox567(store, a)
	if e != nil {
		t.Fatal(e)
	}
	if len(service.roles) != 71 || len(service.snapshots) != 1 || service.roleFame(1, time.Now()) != 425 || service.roleFame(72, time.Now()) != 0 {
		t.Fatal("wrong migrated projection")
	}
	calls := 0
	if !service.sync(1, func(kind byte, id uint16, b []byte) error {
		calls++
		if kind != 0 || id != 1018 || len(b) != 48 || b[0] != 20 || b[1] != 1 || b[2] != 20 || b[7] != 10 {
			t.Fatalf("wrong selected-only snapshot: %x", b)
		}
		return nil
	}, func(map[string]any) {}) || calls != 1 {
		t.Fatal("snapshot missing")
	}
	// Verify the current runtime resolver has definitions for all ten stored orbs.
	lookup, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	for id := uint32(490718463); id <= 490718472; id++ {
		def, ok := lookup.StackableDef(id)
		if !ok || !def.Stackable {
			t.Fatalf("runtime orb %d lacks stackable definition", id)
		}
	}
}
