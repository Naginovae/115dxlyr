package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAwakeningSkillContract567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip("native catalog required")
	}
	c, e := LoadStarter(filepath.Join(dir, "starter.json"), "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7")
	if e != nil {
		t.Fatal(e)
	}
	p, e := c.Profession(0)
	if e != nil {
		t.Fatal(e)
	}
	for _, tc := range []struct {
		bonus    int
		one, two byte
	}{{0, 14, 7}, {5, 15, 8}, {0, 14, 7}} {
		grants, e := p.AwakeningSkills(3, 3, 115, tc.bonus)
		if e != nil {
			t.Fatal(e)
		}
		ranks := map[uint16]byte{}
		for _, skill := range grants {
			ranks[skill.ID] = skill.Level
		}
		if ranks[85] != tc.one || ranks[238] != tc.two {
			t.Fatalf("bonus %d first %d second %d", tc.bonus, ranks[85], ranks[238])
		}
	}
}
