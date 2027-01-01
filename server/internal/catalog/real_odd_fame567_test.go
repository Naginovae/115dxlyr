package catalog

import (
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"testing"
)

func TestRealOddFame567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires current scripts")
	}
	a, e := pvf.OpenInspectionCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := LoadRealOddFame567(a)
	if e != nil {
		t.Fatal(e)
	}
	gear, e := NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	def, ok := gear.Item(400410181)
	if !ok {
		t.Fatal("missing jade")
	}
	state := make([]byte, 212)
	binary.LittleEndian.PutUint32(state[2:], 400410181)
	for i := 0; i < 4; i++ {
		state[128+i] = 6
		state[132+i] = 30
	}
	v, e := c.OptionFame(def, state)
	if e != nil || v != 304 {
		t.Fatalf("actual jade fame %d %v", v, e)
	}
	state[132] = 31
	if _, e = c.OptionFame(def, state); e == nil {
		t.Fatal("invalid value accepted")
	}
}
