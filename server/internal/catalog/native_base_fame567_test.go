package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestNativeBaseFallback567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires source")
	}
	a, e := pvf.OpenInspectionCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	g, e := NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct{ id, want uint32 }{{401550201, 116}, {401580312, 0}, {400410181, 93}, {101040834, 0}, {2681319, 0}, {401590491, 0}} {
		def, ok := g.Item(tc.id)
		if !ok {
			t.Fatalf("missing %d", tc.id)
		}
		if got := NativeBaseFallback567(def); got != tc.want {
			t.Fatalf("template %d fallback=%d want=%d", tc.id, got, tc.want)
		}
	}
}
