package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestGuildRulesNativeCache(t *testing.T) {
	source := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if source == "" {
		t.Skip("no current source fixture")
	}
	a, e := pvf.OpenScriptCache(source)
	if e != nil {
		t.Fatal(e)
	}
	rules, e := ImportGuildRules(a)
	if e != nil {
		t.Fatal(e)
	}
	if rules.FoundingGold != 300000 || rules.WeeklyContribAim != 1100 || rules.WeeklyResetDay != time.Thursday {
		t.Fatal(rules)
	}
}
