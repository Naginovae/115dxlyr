package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestOathClearFormalPVF567(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("no formal PVF cache")
	}
	archive, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	rules, err := LoadOathClearRules567(archive)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []uint32{1, 2, 3, 4} {
		var count int
		for key, category := range rules.categories {
			if key[0] != kind {
				continue
			}
			for d := byte(0); d < 8; d++ {
				sourceType, xp := rules.Experience(kind, key[1], d, 115, 100000)
				if sourceType != category.kind {
					t.Fatalf("wrong category for %v", key)
				}
				if xp > 0 {
					count++
					break
				}
			}
		}
		if count == 0 {
			t.Fatalf("no earnable season clear in category %d", kind)
		}
		t.Logf("category %d: %d earnable sources", kind, count)
	}
	if _, xp := rules.Experience(1, 100005106, 0, 115, 100000); xp != 0 {
		t.Fatal("CS-only source granted clear experience")
	}
	_, high := rules.Experience(1, 100004463, 0, 115, 0)
	_, low := rules.Experience(1, 100004463, 0, 115, 300000)
	if high != 30 || low != 15 {
		t.Fatalf("formal fame penalty not applied: %d %d", high, low)
	}
}
