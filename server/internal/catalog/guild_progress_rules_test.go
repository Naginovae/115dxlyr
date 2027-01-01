package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestGuildProgressRulesRealPVF(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("no actual script cache")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	r, e := ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	if r.MaxCrystal != 5000 || r.WeeklyRewardID != 10153528 || r.WeeklyRewardCount != 1 || r.FundsCap[4] != 3000000 || r.CoinCap[4] != 30000 || r.WeeklyCap[4] != 10000000 || r.StoneStats[4] != 120 || r.StoneBuff[4] != 1280 || r.CargoMax != 56 || len(r.NPCs) != 8 {
		t.Fatalf("PVF rule mismatch %+v", r)
	}
	if r.NPCs[400001060].Levels[1].Funds != 100000 || r.NPCs[400001060].Levels[1].Days != 5 {
		t.Fatal("stone upgrade mismatch")
	}
	cost, e := r.ContractCost(4, 1)
	if e != nil || cost != 15000 {
		t.Fatal(cost, e)
	}
	t.Logf("NPCs=%d benefits=%d contents=%d cargo tiers=%d reward defs=%d", len(r.NPCs), len(r.Benefits), len(r.Contents), len(r.CargoTiers), len(r.RewardItems))
}
