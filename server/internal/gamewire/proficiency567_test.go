package gamewire

import (
	"bytes"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"os"
	"testing"
)

func TestProficiency567N37Projection(t *testing.T) {
	body := ExperiencePoints(115, 4294967298, [2]uint16{5, 7})
	base := append([]byte(nil), body...)
	if p := os.Getenv("DNF_TEST_EXP_PACKET"); p != "" {
		var err error
		body, err = os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		base = append([]byte(nil), body...)
	}
	rules := catalog.Proficiency567{Requirements: []uint64{100, 120, 150}, MaxLevelExperience: 42}
	state := catalog.ProficiencyState567{Level: 3, Experience: 36}
	out, err := WithProficiencyExperience567(body, state, rules)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 86 || !bytes.Equal(body, base) || !bytes.Equal(out[:58], base[:58]) || !bytes.Equal(out[70:], base[70:]) || binary.LittleEndian.Uint32(out[58:62]) != 3 || binary.LittleEndian.Uint64(out[62:70]) != 36 {
		t.Fatal("N37 projector modified unrelated fields")
	}
	if _, err = WithProficiencyExperience567(make([]byte, 96), state, rules); err == nil {
		t.Fatal("old envelope accepted")
	}
	body[58] = 1
	if _, err = WithProficiencyExperience567(body, state, rules); err == nil {
		t.Fatal("unknown populated field overwritten")
	}
}
