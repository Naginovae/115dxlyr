package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"testing"
)

func TestOrdinarySetFame567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires actual script cache")
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	c, err := LoadOrdinarySetFame567(a)
	if err != nil {
		t.Fatal(err)
	}
	lookup, err := NewPVFEquipmentLookup(a)
	if err != nil {
		t.Fatal(err)
	}
	pieces := []OrdinarySetPiece567{{100346156, 0}, {100354181, 0}, {100391142, 0}, {100323675, 0}, {100051404, 3}, {100101284, 3}, {100151223, 3}, {100201197, 3}, {100251235, 3}, {100301875, 0}, {100313578, 0}}
	if v := c.AwakeningFame(101040834, 3); v != 1500 {
		t.Fatalf("actual weapon awakening %d", v)
	}
	if c.AwakeningFame(100051404, 3) != 0 {
		t.Fatal("unlisted armor awakening double counted")
	}
	pts, f, err := c.Analyze(pieces, lookup)
	if err != nil || pts != 2555 || f != 23000 {
		t.Fatalf("actual role1 got %d/%d %v", pts, f, err)
	}
	t.Logf("actual 56.7.15 role1 ordinary points=%d fame=%d", pts, f)
	pts, f, err = c.Analyze(nil, lookup)
	if err != nil || pts != 0 || f != 0 {
		t.Fatalf("empty ordinary set: %d/%d %v", pts, f, err)
	}
}
