package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestEventExchangeUseBinding567(t *testing.T) {
	path, base := os.Getenv("DNF_TEST_EVENT_EXCHANGE_567"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" || base == "" {
		t.Skip("physical source caches required")
	}
	a, e := pvf.OpenScriptCache(base)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	ordinary, e := catalog.ImportOrdinaryEnchant(a, eq)
	if e != nil {
		t.Fatal(e)
	}
	g := catalog.Gameplay{Items: map[uint32]catalog.Item{}}
	med := shopMedicines{client: map[uint32]catalog.ShopMedicine{}, fatigue: catalog.FatiguePotions{Items: map[uint32]catalog.FatiguePotion{}}}
	f := catalog.FatiguePotions{}
	r, e := loadEventExchange567(path, &g, tickets, eq, ordinary, &med, &f, func(v map[string]any) { t.Log(v) })
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []uint32{490043850, 490043858, 490043860, 490043861, 490044371, 490044375, 490044376, 490044461, 490044377} {
		if !r.Ready(id) {
			t.Error("unavailable", id)
		}
	}
	for _, id := range []uint32{490043856, 490043857, 490043859, 490044372, 490044373, 490044374} {
		if r.Ready(id) {
			t.Error("unsupported offered", id)
		}
	}
}
