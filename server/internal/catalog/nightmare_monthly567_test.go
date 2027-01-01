package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"reflect"
	"testing"
)

func TestNightmareMonthly567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("requires current archive")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	got, e := ReadNightmareMonthlyRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	wantRate := []NightmareRewardTier567{{1, NightmareRewardItem567{10407666, 70}}, {10, NightmareRewardItem567{10407666, 40}}, {30, NightmareRewardItem567{10407666, 30}}, {100, NightmareRewardItem567{10407666, 25}}}
	wantMinimum := append([]NightmareRewardTier567(nil), wantRate...)
	wantMinimum[3].Cutoff = 99
	if !reflect.DeepEqual(got.Rate, wantRate) || !reflect.DeepEqual(got.Minimum, wantMinimum) {
		t.Fatalf("unexpected rank ladders %+v", got)
	}
	wantBest := map[uint32]NightmareBestTier567{100004530: {[]uint32{1, 10}, []NightmareRewardItem567{{10407669, 1}, {10407725, 1}}}, 100004531: {[]uint32{1, 10}, []NightmareRewardItem567{{10407670, 1}, {10407725, 1}}}}
	if !reflect.DeepEqual(got.Best, wantBest) || !reflect.DeepEqual(got.Phases, map[uint32][]NightmarePhaseRate567{109018231: {{0, 0.2}, {1, 0.8}}}) || got.RateMail != [2]string{"ranking_mail_title", "ranking_mail_explain"} || got.BestMail != got.RateMail {
		t.Fatalf("unexpected phase/reward table %+v", got)
	}
	tickets, e := ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, id := range []uint32{10407666, 10407669, 10407670, 10407725} {
		if _, e = tickets.StackableScript(id); e != nil {
			t.Fatalf("reward item %d not in current PVF: %v", id, e)
		}
	}
	// A corrupted or incomplete source ladder must not validate.
	v, e := a.CachedCompiledTable("contents/2025/unshacklednightmare/etc/challenge.ctp")
	if e != nil {
		t.Fatal(e)
	}
	for j := range v.Records {
		if v.Records[j].Name == "[rate ranking reward]" {
			v.Records[j].Cells[3].Number = 0
			break
		}
	}
	if _, e = parseNightmareMonthlyRules567(v); e == nil {
		t.Fatal("invalid ladder accepted")
	}
}
