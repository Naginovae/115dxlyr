package catalog

import "testing"

func TestExpertLevelProjection567(t *testing.T) {
	for kind := byte(1); kind <= 4; kind++ {
		for xp, want := range map[uint32]uint32{0: 1, 19: 1, 20: 2, 133: 3, 1195: 11, 100000: 11} {
			s := ExpertInitial{Type: kind, Experience: xp, Level: 1}
			if got := ExpertLevel567(s, 115); got != want {
				t.Fatal(kind, xp, got)
			}
		}
	}
	s := ExpertInitial{Type: 1, Experience: 100000, Level: 3, Recipes: []uint32{99999}}
	if ExpertLevel567(s, 20) != 2 || ExpertLevel567(s, 19) != 0 {
		t.Fatal("character gate")
	}
	p := ProjectExpert567(s, 115)
	if len(p.Recipes) != 7 || len(p.Qualifications) != 6 || p.Level != 3 {
		t.Fatal(p)
	}
	for _, kind := range []byte{2, 4} {
		p := ProjectExpert567(ExpertInitial{Type: kind, Experience: 133, Level: 1}, 115)
		if p.Level != 3 || len(p.Recipes) != 1 {
			t.Fatal(p)
		}
	}
}
