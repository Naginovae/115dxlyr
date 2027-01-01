package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestInstallOdysseyMedicinesFatigue567(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires current 56.7 script cache")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	m, e := loadShopMedicines(nil, catalog.CeraShop{})
	if e != nil {
		t.Fatal(e)
	}
	if e = installOdysseyMedicines(&m, tickets); e != nil {
		t.Fatal(e)
	}
	p, ok := m.fatigue.Items[10419343]
	if !ok || p.Amount != 30 || p.DailyUses != 1 || p.CooldownMS != 10000 || !p.Village || !p.Dungeon || p.MinimumLevel != 1 {
		t.Fatalf("wrong Odyssey fatigue rule %+v", p)
	}
	if m.client[10418028].Template != 10418028 || m.client[10418029].Template != 10418029 {
		t.Fatal("Odyssey companion medicine registration lost")
	}
	gift := catalog.SectionTokens(p.Source, "[impossible contents]")
	if len(gift) != 1 || gift[0].Text != "gift" {
		t.Fatal("original gift restriction not retained")
	}
	original, e := tickets.StackableScript(10419343)
	if e != nil {
		t.Fatal(e)
	}
	cost := catalog.SectionTokens(original, "[need material]")
	if len(cost) != 2 || cost[0].Value != 10418036 || cost[1].Value != 10 {
		t.Fatal("original shop cost was mutated")
	}
	bad := p.Source
	bad.Cells = append([]pvf.Token(nil), bad.Cells...)
	for i, v := range bad.Cells {
		if v.Text == "[impossible contents]" && i+1 < len(bad.Cells) {
			bad.Cells[i+1].Text = "ban redeemitem"
			break
		}
	}
	if _, e = catalog.ParseFatiguePotion(10419343, bad); e == nil {
		t.Fatal("unknown restriction incorrectly accepted")
	}
}
