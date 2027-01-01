package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func configureOathFameTest567(t *testing.T) {
	t.Helper()
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE for CN equipment")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	gear, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	oldItem, oldFame, oldSet := itemByTemplate, fameByTemplate, oathSet567
	t.Cleanup(func() { itemByTemplate, fameByTemplate, oathSet567 = oldItem, oldFame, oldSet })
	gp := catalog.Gameplay{Source: a.Snapshot()}
	for i := 1; i <= 113; i++ {
		gp.ExperienceThresholds = append(gp.ExperienceThresholds, uint64(i))
	}
	gp.ExperienceThresholds = append(gp.ExperienceThresholds, 17387361028)
	itemByTemplate = gear.Item
	fameByTemplate = func(id uint32) (uint32, error) { return gp.EquipmentFame(id, gear) }
	if err := installOathFame567(a, gp, gear); err != nil {
		t.Fatal(err)
	}
}

func TestOathFame567Swap(t *testing.T) {
	configureOathFameTest567(t)
	var items []characters.Item
	for slot := uint16(38); slot <= 49; slot++ {
		id := uint32(100401606)
		if slot >= 46 {
			id = 100401607
		}
		if slot == 49 {
			id = 100610079
		}
		items = append(items, characters.Item{Space: 3, Slot: slot, Template: id})
	}
	check := func(level byte, want uint32) {
		t.Helper()
		base, _ := wornFame(items)
		fame, _ := wornFame567(items, level)
		if fame != base+want {
			t.Fatalf("level %d bonus %d want %d", level, fame-base, want)
		}
		xp := uint64(17387361028)
		if level < 115 {
			xp--
		}
		if got, _ := wornFameXP567(items, xp); got != fame {
			t.Fatalf("inconsistent refresh %d vs %d", got, fame)
		}
	}
	check(114, 0)
	check(115, 22910)
	original := itemByTemplate
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		if id == 100401607 {
			return catalog.Item{ID: id, Kind: "[primer]"}, true
		}
		return original(id)
	}
	check(115, 22910)
	itemByTemplate = original
	enabled := oathSet567.rules
	oathSet567.rules = nil // 56.5 never installs these rules.
	check(115, 0)
	oathSet567.rules = enabled
	items[0].Space = 0 // Missing a 165-point stone: 2425 points.
	check(115, 20560)
	items[0].Space = 3
	items[0].Template = 100401602 // A different set must not stack with Gold.
	check(115, 20560)
	items[0].Template = 100401606
	items[10].Space = 0 // Missing a 205-point stone: 2385 points.
	check(115, 20490)
	items[10].Space = 3
	items[11].Space = 0 // The remaining 11 stones contribute 1935.
	check(115, 15245)
	items[11].Space = 3
	items[11].Template = 100610096 // Common (-1) oath.
	check(115, 22910)
	items[11].Template = 100610079
	items[0].State = make([]byte, 212)
	binary.LittleEndian.PutUint32(items[0].State[2:], 100401606)
	items[0].State[197] = 1 // 2600, next 25-point band
	check(115, 22970)
	items = append(items, items[0])
	check(115, 0) // A repeated slot cannot duplicate a contribution.
}

func TestOathFame567SaveReplay(t *testing.T) {
	path := os.Getenv("DNF_TEST_OATH_SAVE")
	if path == "" {
		t.Skip("optional role 3 equipment snapshot")
	}
	configureOathFameTest567(t)
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(t.TempDir(), "oath.sqlite")
	if err := os.WriteFile(copyPath, saved, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := characters.Open(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	items, err := db.Items(t.Context(), 3)
	if err != nil {
		t.Fatal(err)
	}
	xp, err := db.TotalExperience(t.Context(), 3)
	if err != nil {
		t.Fatal(err)
	}
	got, missing := wornFameXP567(items, xp)
	base, _ := wornFame(items)
	// The role may have changed other worn gear since the historical fixture.
	// Its fixed 12 oath pieces still require the same independently verified bonus.
	if base == 0 || len(missing) != 0 || got-base != 22910 {
		t.Fatalf("copy xp=%d base=%d total=%d missing=%v", xp, base, got, missing)
	}
	var trees [2][]gamewire.Skill
	entry, err := gamewire.UserInfoAddition565(3, map[string]float32{"[hp max]": 520, "[mp max]": 480}, trees)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		detail, err := equipmentDetailBody(entry, 3, items, trees, xp)
		if err != nil || binary.LittleEndian.Uint32(detail[26:]) != got {
			t.Fatalf("equipment detail mismatch: %v", err)
		}
	}
}

func TestIntegratedRoleFame567(t *testing.T) {
	configureOathFameTest567(t)
	oldSymbol, oldReinforce, oldCollection := symbolFameByRole567, oathReinforceFameByRole567, collectBoxes567
	t.Cleanup(func() {
		symbolFameByRole567, oathReinforceFameByRole567, collectBoxes567 = oldSymbol, oldReinforce, oldCollection
	})
	collectBoxes567 = nil
	symbolFameByRole567 = func(role int64) uint32 {
		if role == 1 || role == 2 {
			return 1500
		}
		return 0
	}
	oathReinforceFameByRole567 = func(role int64, level byte) uint32 {
		if role == 1 && level == 115 {
			return 3600
		}
		return 0
	}
	for _, v := range []struct {
		role  int64
		level byte
		want  uint32
	}{{1, 115, 5100}, {2, 115, 1500}, {1, 114, 1500}, {3, 115, 0}} {
		got, _ := wornFameForRole567(v.role, nil, v.level)
		if got != v.want {
			t.Fatalf("role %d level %d fame %d want %d", v.role, v.level, got, v.want)
		}
		xp := oathSet567.minXP
		if v.level < 115 {
			xp--
		}
		if got, _ := wornFameForRoleXP567(v.role, nil, xp); got != v.want {
			t.Fatalf("refresh fame %d want %d", got, v.want)
		}
	}
}
