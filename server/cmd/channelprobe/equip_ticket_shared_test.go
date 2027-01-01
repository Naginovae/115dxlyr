package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestPaidUpgradeSharedMaterialSource(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("DNF_TEST_SCRIPT_CACHE not set")
	}
	archive, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	cat, err := catalog.ImportUpgradeTicketCatalog(archive)
	if err != nil {
		t.Fatal(err)
	}

	const role = 2
	const target = 100050240
	const material = 3037
	slot, ok := catalog.SharedMaterialSlot(material)
	if !ok {
		t.Fatal("missing shared reinforcement material")
	}
	state := seedEquipmentState(20, target, 60, 4, 0, 0)
	store := openUpgradeTicketTestStore(t,
		upgradeTicketTestSeed{"INSERT INTO characters(id,account,slot,name,name_key,profession,options,created_at,source_sha256) VALUES(2,'local-stage1',0,'Material','material',0,zeroblob(12),'test','test')", nil},
		upgradeTicketTestSeed{"INSERT INTO wallets(character_id,gold) VALUES(2,500000)", nil},
		upgradeTicketTestSeed{"INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(2,0,20,100050240,60,'test:paid-shared')", nil},
		upgradeTicketTestSeed{"INSERT INTO item_growth(item_id,character_id,state,updated_at) SELECT id,character_id,?,'seed' FROM items WHERE origin='test:paid-shared'", []any{state}},
		upgradeTicketTestSeed{"INSERT INTO account_material_owner(account,legacy_account) SELECT account,1 FROM characters WHERE id=2", nil},
		upgradeTicketTestSeed{"INSERT INTO account_material_native(account,template,quantity) SELECT account,3037,100 FROM characters WHERE id=2", nil},
	)
	ctx := t.Context()
	if err := store.ConfigureNativeMaterialSlotsCN(ctx); err != nil {
		t.Fatal(err)
	}
	roll := func(int) (int, error) { return 0, nil }
	plain := buildUpgradeTicketPlain(0, 0, 20, target, int16(slot), -1, 0, 0)
	first := processUpgradeTicket80(ctx, store, cat, role, 85, "[fighter]", plain, 105, upgradeTicketTestNow(), roll)
	if !first.Committed || !first.Won || first.SourceItem != material || first.SourceBefore != 100 || first.MaterialCount == 0 || first.GoldCost == 0 {
		t.Fatalf("shared paid upgrade: %+v", first)
	}
	replay := processUpgradeTicket80(ctx, store, cat, role, 85, "[fighter]", plain, 105, upgradeTicketTestNow(), roll)
	if !replay.Replayed || !bytes.Equal(first.Response, replay.Response) {
		t.Fatalf("shared paid upgrade replay: %+v", replay)
	}
	wrongSlot := int16(characters.FirstSharedMaterialSlotCN)
	wrong := buildUpgradeTicketPlain(0, 0, 20, target, wrongSlot, -1, 0, 0)
	if got := processUpgradeTicket80(ctx, store, cat, role, 85, "[fighter]", wrong, 106, upgradeTicketTestNow(), roll); !got.Rejected || got.Committed {
		t.Fatalf("incorrect shared material accepted: %+v", got)
	}
	balances, err := store.SharedMaterialsCN(ctx, role)
	if err != nil || balances[slot-characters.FirstSharedMaterialSlotCN] != 100-first.MaterialCount {
		t.Fatalf("shared balance after replay or rejection: %v, %v", balances, err)
	}
	gold, err := store.Gold(ctx, role)
	if err != nil || gold != 500000-first.GoldCost {
		t.Fatalf("gold after replay or rejection: %d, %v", gold, err)
	}
}

func TestHistoricalCarnivalReinforcementTicket(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("DNF_TEST_SCRIPT_CACHE not set")
	}
	base, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()
	base.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(base)
	if err != nil {
		t.Fatal(err)
	}
	equipment, err := catalog.NewPVFEquipmentLookup(base)
	if err != nil {
		t.Fatal(err)
	}
	activity, err := pvf.OpenScriptCache(filepath.Join(filepath.Dir(path), "local-activities-56515.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer activity.Close()
	activity.SetPermanentItems(true)
	if _, err := catalog.BindLocalActivityItems(activity, &catalog.Gameplay{Items: map[uint32]catalog.Item{}}, tickets, equipment); err != nil {
		t.Fatal(err)
	}
	const (
		role   = 2
		ticket = 490044382
		target = 100051414
	)
	store := openUpgradeTicketTestStore(t,
		upgradeTicketTestSeed{"INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(2,0,20,100051414,60,'test:carnival-reinforce')", nil},
		upgradeTicketTestSeed{"INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(2,68,490044382,1)", nil},
	)
	plain := buildUpgradeTicketPlain(0, 0, 20, target, 68, -1, 0, 0)
	afterExpiry := upgradeTicketTestNow().AddDate(1, 0, 0)
	out := processUpgradeTicket80(t.Context(), store, tickets, role, 115, "[fighter]", plain, 1, afterExpiry, func(int) (int, error) { return 0, nil })
	if !out.Committed || !out.Won || out.NewLevel != 13 || out.SourceItem != ticket || out.Remaining != 0 {
		t.Fatalf("historical fixed reinforcement ticket: %+v", out)
	}
}
