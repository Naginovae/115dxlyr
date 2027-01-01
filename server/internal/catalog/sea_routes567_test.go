package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"reflect"
	"testing"
)

func TestSeaRoutes567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("actual source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportSeaRoutes567(a)
	if e != nil {
		t.Fatal(e)
	}
	t.Log("actual routes", len(r.Dungeons.Dungeons), r.Fame, r.Gates)
	want := map[uint32][]uint32{100005062: {34749}, 100005063: {33249}, 100005064: {0, 33249, 44929, 55950, 63257}, 100005065: {33249}}
	if !reflect.DeepEqual(r.Fame, want) || len(r.Gates) != 2 || len(r.Dungeons.Dungeons) != 42 {
		t.Fatal("actual source identity mismatch")
	}
}
