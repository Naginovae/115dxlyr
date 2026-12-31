package catalog

import (
	"os"
	"strings"
	"testing"

	"dnflocal/internal/pvf"
)

func TestAdventureCacheCells(t *testing.T) {
	const sample = `
		[monster card collection]
		[group] [index] 0 [need item index] 10 11 [/need item index] [rewards] 12 [/rewards] [/group]
		[/monster card collection]
		[equip item collection]
		[group] [index] 1 [title] name [need item compression] 13 [need item index] 14 [/need item index] [/group]
		[group] [index] 2 [need item index] 14 15 [/need item index] [/group]
		[/equip item collection]`
	parse := func(input string) (AdventureCollection, error) {
		t.Helper()
		cells, err := tokenizeTextScript(input)
		if err != nil {
			t.Fatal(err)
		}
		c := AdventureCollection{Groups: make(map[uint32][]AdventureGroup)}
		err = c.parseAdventureCells(cells)
		return c, err
	}
	c, err := parse(sample)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		mode, template, group uint32
		found                 bool
	}{
		{0, 11, 0, true}, {0, 12, 0, false}, {1, 13, 0, false},
		{1, 14, 1, true}, {1, 15, 2, true}, {0, 14, 0, false},
	} {
		if group, ok := c.Group(tc.mode, tc.template); group != tc.group || ok != tc.found {
			t.Fatalf("Group(%d, %d) = %d, %v", tc.mode, tc.template, group, ok)
		}
	}
	for before, after := range map[string]string{
		"[index] 0": "", "[index] 2": "[index] 1", "10 11": "oops", "14 15": "-1",
		"[/group]": "", "[/need item index]": "", "[/equip item collection]": "",
	} {
		if _, err := parse(strings.Replace(sample, before, after, 1)); err == nil {
			t.Errorf("accepted %q replaced by %q", before, after)
		}
	}
}

// Optional smoke test for a local merged cache. No caller data is checked in.
func TestCachedTextCatalogs(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if filename == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to a checkpointed scripts.db")
	}
	a, err := pvf.OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	adventure, err := ImportAdventureCollection(a)
	if err != nil {
		t.Error(err)
	} else {
		t.Logf("groups: %d cards, %d equipment", len(adventure.Groups[0]), len(adventure.Groups[1]))
		if group, ok := adventure.Group(1, 100261068); !ok || group != 0 {
			t.Errorf("starter equipment group = %d, %v", group, ok)
		}
	}
	synopsis, err := ImportSynopsisCatalog(a)
	if err != nil {
		t.Error(err)
	} else {
		t.Logf("synopses: %d", len(synopsis.Quests))
	}
	upgrade, err := ImportEquipmentUpgradeCatalog(a, &UpgradeTicketCatalog{})
	if err != nil {
		t.Error(err)
	} else {
		t.Logf("equipment upgrade groups: %d, limited items: %d", len(upgrade.Groups), len(upgrade.Limited))
	}
}
