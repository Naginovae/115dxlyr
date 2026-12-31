package catalog

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/pvf"
)

func TestAwakeningBranchBoundaries(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	n := func(v int32) pvf.Token { return pvf.Token{Value: v} }
	p := Profession{Source: Script{Cells: []pvf.Token{
		tag("[max grow count]"), n(2),
		tag("[growtype 1]"), tag("[growtype 2]"), tag("[awakening 1]"), tag("[awakening skill]"), n(10), n(1),
		tag("[pvp awakening skill]"), n(98), n(1),
		tag("[awakening 2]"), tag("[awakening skill]"), n(11), n(1),
		tag("[growtype 3]"), tag("[awakening 2]"), tag("[growtype 4]"), tag("[awakening 1]"),
	}}, SkillDefinitions: map[uint16]Script{
		10: {Cells: []pvf.Token{tag("[required level]"), n(48)}},
		11: {Cells: []pvf.Token{tag("[required level]"), n(85)}},
	}}
	for _, pair := range [][2]byte{{0, 1}, {1, 0}, {1, 3}, {1, 4}, {2, 2}, {3, 1}, {6, 1}} {
		if p.SupportsAwakening(pair[0], pair[1]) {
			t.Fatalf("invalid branch %v accepted", pair)
		}
	}
	for _, c := range []struct {
		stage, level byte
		n            int
	}{{0, 115, 0}, {1, 47, 0}, {1, 115, 1}, {2, 84, 1}, {2, 85, 2}} {
		skills, err := p.AwakeningSkills(1, c.stage, c.level)
		if err != nil || len(skills) != c.n {
			t.Fatalf("stage=%d level=%d result=%+v err=%v", c.stage, c.level, skills, err)
		}
	}
	p.Source.Cells[6] = n(0)
	if _, err := p.AwakeningSkills(1, 1, 50); err == nil {
		t.Fatal("invalid grant accepted")
	}
}

func TestAwakeningSkillsCN(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to the CN catalog")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "starter.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c Starter
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	branches := 0
	for _, p := range c.Professions {
		for growth := byte(0); growth < 6; growth++ {
			if !p.SupportsAwakening(growth, 1) {
				continue
			}
			branches++
			for stage := byte(1); stage <= 3; stage++ {
				skills, err := p.AwakeningSkills(growth, stage, 115)
				if err != nil {
					t.Fatalf("%d/%d stage %d: %v", p.ID, growth, stage, err)
				}
				for i, sk := range skills {
					if sk.ID == 0 || sk.Level == 0 || sk.Condition > 115 || i > 0 && sk.ID <= skills[i-1].ID {
						t.Fatalf("bad free skills %d/%d at %d: %+v", p.ID, growth, stage, skills)
					}
				}
			}
		}
	}
	if branches != 71 {
		t.Fatalf("got %d CN branches", branches)
	}
	p, err := c.Profession(11)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		stage, level byte
		want         map[uint16]byte
	}{
		{1, 50, map[uint16]byte{52: 1, 54: 1}},
		{2, 75, map[uint16]byte{52: 1, 54: 6, 103: 1}},
		{2, 85, map[uint16]byte{52: 1, 54: 8, 103: 1, 100: 1}},
		{3, 115, map[uint16]byte{52: 1, 54: 14, 103: 1, 100: 7, 53: 1}},
	} {
		skills, err := p.AwakeningSkills(1, tc.stage, tc.level)
		got := map[uint16]byte{}
		for _, v := range skills {
			got[v.ID] = v.Level
		}
		if err != nil || !maps.Equal(got, tc.want) {
			t.Fatalf("stage=%d level=%d got=%v err=%v want=%v", tc.stage, tc.level, got, err, tc.want)
		}
		t.Logf("job=11 growth=1 stage=%d level=%d grants=%v", tc.stage, tc.level, got)
	}
	for _, tc := range []struct {
		id                                    uint16
		stage, growth, level, from, to, floor byte
		want                                  int
	}{
		{52, 0, 1, 115, 0, 1, 0, -1},
		{52, 1, 1, 115, 1, 2, 1, 30},
		{52, 1, 1, 115, 1, 0, 1, -1},
		{54, 1, 1, 115, 14, 15, 14, -1},
		{103, 1, 1, 115, 0, 1, 0, -1},
		{103, 2, 1, 115, 1, 2, 1, 45},
		{149, 2, 1, 115, 0, 1, 0, -1},
		{149, 3, 1, 99, 0, 1, 0, -1},
		{149, 3, 1, 115, 0, 4, 0, 500},
		{149, 3, 1, 115, 0, 5, 0, -1},
		{149, 3, 2, 115, 0, 1, 0, -1},
		{102, 2, 1, 115, 0, 1, 0, -1},
	} {
		cost, e := p.AwakenedSkillLearningCost(tc.id, tc.from, tc.to, tc.floor, tc.level, tc.growth, tc.stage, nil)
		if tc.want < 0 && e == nil || tc.want >= 0 && (e != nil || int(cost) != tc.want) {
			t.Errorf("%+v cost=%d, err=%v", tc, cost, e)
		}
	}
	if cost, e := p.AwakenedSkillLearningCost(102, 0, 1, 0, 115, 1, 2, map[uint16]byte{33: 1}); e != nil || cost != 80 {
		t.Fatalf("prerequisite cost=%d err=%v", cost, e)
	}
	if !p.SkillIsActive(102) || p.SkillIsActive(103) {
		t.Fatal("tooltip variant labels masked active/passive type")
	}
	count := 0
	for _, job := range c.Professions {
		for g := byte(0); g < 6; g++ {
			if !job.SupportsAwakening(g, 3) {
				continue
			}
			for id := range job.SkillDefinitions {
				if job.RetiredAwakeningSkill(id, g, 2, 3) {
					count++
				}
			}
		}
	}
	if count != 213 {
		t.Errorf("got %d paid retiring skills across 71 CN branches", count)
	}
	t.Logf("retiring stage 2 skills=%d", count)
	for _, id := range []uint16{260, 264, 268} {
		if !p.RetiredAwakeningSkill(id, 1, 2, 3) || p.RetiredAwakeningSkill(id, 2, 2, 3) || p.RetiredAwakeningSkill(id, 1, 1, 3) || p.RetiredAwakeningSkill(id, 1, 2, 2) {
			t.Errorf("incorrect retirement for %d", id)
		}
	}
	for _, id := range []uint16{0, 52, 53, 54, 100, 101, 102, 103, 149, 174, 65535} {
		if p.RetiredAwakeningSkill(id, 1, 2, 3) {
			t.Errorf("retired non-temporary skill %d", id)
		}
	}
	if cost, e := p.AwakenedSkillLearningCost(260, 0, 1, 0, 95, 1, 2, nil); e != nil || cost != 60 {
		t.Errorf("skill 260 at 95: %d %v", cost, e)
	}
	if _, e := p.AwakenedSkillLearningCost(260, 0, 1, 0, 94, 1, 2, nil); e == nil {
		t.Error("skill 260 admitted below 95")
	}
	if _, e := p.AwakenedSkillLearningCost(260, 0, 1, 0, 115, 1, 3, nil); e == nil {
		t.Error("skill 260 admitted after third awakening")
	}
}

func TestAwakeningRetirementConservative(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	n := func(v int32) pvf.Token { return pvf.Token{Value: v} }
	source := []pvf.Token{tag("[max grow count]"), n(1), tag("[growtype 2]"), tag("[awakening 1]"), tag("[awakening 2]"), tag("[awakening 3]")}
	cells := []pvf.Token{tag("[type]"), {Type: 6, Text: "[passive]"}, tag("[required level]"), n(95), tag("[maximum level]"), n(40), tag("[purchase cost]"), n(60), tag("[growtype maximum level]")}
	cells = append(cells, make([]pvf.Token, 6)...)
	cells = append(cells, tag("[awakening maximum level]"))
	cells = append(cells, make([]pvf.Token, 18)...)
	cells[16+6+1] = n(40)
	check := func(src, skill []pvf.Token) bool {
		p := Profession{Source: Script{Cells: src}, SkillDefinitions: map[uint16]Script{260: {Cells: skill}}}
		return p.RetiredAwakeningSkill(260, 1, 2, 3)
	}
	if !check(source, cells) {
		t.Fatal("expected a paid temporary skill")
	}
	for _, invalid := range [][]pvf.Token{cells[:len(cells)-1], append(cells, tag("[fixed level skill]")), append(cells, tag("[expert skill]")), append(cells, tag("[purchase cost]"), n(20))} {
		if check(source, invalid) {
			t.Fatal("ambiguous rule caused retirement")
		}
	}
	for index, change := range map[int]pvf.Token{7: n(0), 10: n(1), 17: n(40), 23: n(0), 29: n(20), 30: {Type: 6, Text: "unknown"}} {
		copyCells := append([]pvf.Token(nil), cells...)
		copyCells[index] = change
		if check(source, copyCells) {
			t.Errorf("invalid cell %d caused retirement", index)
		}
	}
	if check(append(source, tag("[awakening skill]"), n(260), n(1)), cells) {
		t.Fatal("retired free grant")
	}
}
