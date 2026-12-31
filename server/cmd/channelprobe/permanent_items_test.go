package main

import (
	"encoding/binary"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func testItemLifetimeMode(t *testing.T, enabled bool) {
	t.Helper()
	previous := permanentItems
	permanentItems = enabled
	t.Cleanup(func() { permanentItems = previous })
}

func TestPermanentItemsEquipmentChecks(t *testing.T) {
	testItemLifetimeMode(t, false)
	now := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	s := catalog.Script{Cells: []pvf.Token{
		{Type: 3, Text: "[stackable type]"}, {Type: 6, Text: "[material]"},
		{Type: 3, Text: "[minimum level]"}, {Value: 5},
		{Type: 3, Text: "[expiration date]"}, {Type: 6, Text: "2026-12-10 06:00:00"},
	}}
	state := make([]byte, 212)
	binary.LittleEndian.PutUint32(state[56:60], 123)
	if validateBookConsumable(s, now) == nil || checkForgeMaterialScript(s, 5, now) == nil || upgradeTicketStackExpiry(state) != 123 {
		t.Fatal("default expiry checks were skipped")
	}
	permanentItems = true
	if err := validateBookConsumable(s, now); err != nil {
		t.Fatal(err)
	}
	if err := checkForgeMaterialScript(s, 5, now); err != nil {
		t.Fatal(err)
	}
	if upgradeTicketStackExpiry(state) != 0 || state[56] != 123 {
		t.Fatal("ticket selection must ignore the expiry without mutating stored state")
	}
	if checkForgeMaterialScript(s, 4, now) == nil || validateBookConsumable(catalog.Script{}, now) == nil {
		t.Fatal("lost level or consumable type validation")
	}
}

func TestPermanentItemsBoosterAndFatigue(t *testing.T) {
	testItemLifetimeMode(t, false)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "test.sqlite"), characters.Policy{
		InitialFatigue: 156, DailyFatigueReset: &characters.FatigueResetPolicy{Hour: 6, UTCOffsetMinutes: 480},
	})
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	check(store.OpenFatiguePotions(ctx))
	role, err := store.Create(ctx, "ExpiryTest", 0, make([]byte, 12))
	check(err)
	const expired = "2000-01-01 00:00:00"
	box, err := store.GrantBagItem(ctx, role.ID, "box", 900, 1, 100, "[booster]")
	check(err)
	row := catalog.ShopItem{Template: box.Template, Expires: expired, Booster: []catalog.BoosterEntry{{Template: 901, Count: 1, Weight: 1}}}
	resolve := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Stackable: true, StackLimit: 100, Kind: "[material]"}, id == 901
	}
	if _, _, err := openBooster(store, role.ID, box.Slot, box.Template, row, resolve); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expected expired booster refusal, got %v", err)
	}
	permanentItems = true
	remaining, granted, err := openBooster(store, role.ID, box.Slot, box.Template, row, resolve)
	check(err)
	if len(granted) != 1 || remaining.Quantity != 0 {
		t.Fatalf("booster did not settle exactly once: %+v %+v", remaining, granted)
	}
	_, _, _, err = store.SpendFatigue(ctx, role.ID, "room", 50)
	check(err)
	potion, err := store.GrantBagItem(ctx, role.ID, "potion", 902, 2, 100, "[expert town potion]")
	check(err)
	script := catalog.Script{Cells: []pvf.Token{
		{Type: 3, Text: "[stackable type]"}, {Type: 6, Text: "[expert town potion]"}, {Value: 1},
		{Type: 3, Text: "[action type]"}, {Type: 6, Text: "[add fatigue]"}, {Value: 30},
		{Type: 3, Text: "[total usable count]"}, {Value: 1},
		{Type: 3, Text: "[cool time]"}, {Value: 10000},
		{Type: 3, Text: "[minimum level]"}, {Value: 1},
		{Type: 3, Text: "[expiration date]"}, {Type: 6, Text: expired},
		{Type: 3, Text: "[use action packet]"}, {Value: 1},
		{Type: 3, Text: "[action usable place]"}, {Type: 6, Text: "[village]"},
	}}
	rule, err := catalog.ParseFatiguePotion(potion.Template, script)
	check(err)
	c := catalog.FatiguePotions{Items: map[uint32]catalog.FatiguePotion{potion.Template: rule}}
	request := make([]byte, 64)
	binary.LittleEndian.PutUint16(request, potion.Slot)
	binary.LittleEndian.PutUint32(request[7:], gamewire.FatigueAction55)
	permanentItems = false
	if _, _, _, err := useFatiguePotion55(store, role.ID, request, c, false); err == nil || !strings.Contains(err.Error(), "expired") {
		t.Fatalf("expected expired potion refusal, got %v", err)
	}
	permanentItems = true
	_, used, limit, err := useFatiguePotion55(store, role.ID, request, c, false)
	check(err)
	if used != 20 || limit != 156 || c.Items[potion.Template].Expires != expired {
		t.Fatalf("unexpected potion result %d/%d or shared rule was modified", used, limit)
	}
	if _, _, _, err := useFatiguePotion55(store, role.ID, request, c, false); err == nil || !strings.Contains(err.Error(), "daily limit/cooldown") {
		t.Fatalf("potion limits lost: %v", err)
	}
}

func TestPermanentItemsMailStillRequiresTrade(t *testing.T) {
	testItemLifetimeMode(t, false)
	previous := itemByTemplate
	t.Cleanup(func() { itemByTemplate = previous })
	trade := "[trade]"
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[material]", Stackable: true, StackLimit: 100,
			Source: catalog.Script{SHA256: "fixture", Cells: []pvf.Token{
				{Type: 3, Text: "[attach type]"}, {Type: 6, Text: trade},
				{Type: 3, Text: "[price]"}, {Value: 0},
				{Type: 3, Text: "[expiration date]"}, {Type: 6, Text: "2000-01-01 00:00:00"},
			}}}, true
	}
	request := gamewire.MailSend{Items: []characters.MailAttachment{{Template: 901, Slot: 121, Count: 1}}}
	if _, _, err := mailAssets(request); err == nil {
		t.Fatal("default mode allowed an expiring mail item")
	}
	permanentItems = true
	if _, fee, err := mailAssets(request); err != nil || fee != 1100 {
		t.Fatalf("unexpected mail fee=%d err=%v", fee, err)
	}
	trade = "[untrade]"
	if _, _, err := mailAssets(request); err == nil {
		t.Fatal("allowed bound attachment")
	}
}
