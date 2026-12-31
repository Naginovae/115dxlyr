package catalog

import "testing"

func TestDecember567GrantBoundaries(t *testing.T) {
	var old Starter
	for job := byte(0); job < 18; job++ {
		p := Profession{ID: job}
		if row, ok := decemberPreset567[job]; ok {
			p.Branches = append(p.Branches, InitialBranch{Index: row.growth, Skills: []Skill{{ID: 3, Level: 1}}})
		}
		old.Professions = append(old.Professions, p)
	}
	c, err := old.WithSkillRules567()
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for j, p := range c.Professions {
		n += len(p.SkillDefinitions)
		if len(old.Professions[j].SkillDefinitions) != 0 || old.Professions[j].skillRules567 {
			t.Fatal("modified original starter")
		}
		for _, s := range decemberSkills567[p.ID] {
			if p.SkillIsActive(s.id) != s.active {
				t.Fatalf("incorrect skill kind %d/%d", p.ID, s.id)
			}
		}
		if row, ok := decemberPreset567[p.ID]; ok {
			original := old.Professions[j].Branches[0].Skills
			got := p.Branches[0].Skills
			if len(original) != 1 || original[0].ID != 3 || got[len(got)-1] != (Skill{ID: row.skill, Level: 1, Condition: row.level}) {
				t.Fatalf("branch isolation failure %d: %v / %v", j, original, got)
			}
			if row.level == 30 && (!CrossedDecemberGrant567(p.ID, row.growth, 2, 115) || CrossedDecemberGrant567(p.ID, row.growth, 30, 31) || CrossedDecemberGrant567(p.ID, 0, 29, 30)) {
				t.Fatalf("bad passive level boundary %d", j)
			}
		}
	}
	if n != 15 {
		t.Fatal("missing additions", n)
	}
	p := c.Professions[3]
	for _, tt := range []struct {
		level, growth, prereq byte
		ok                    bool
	}{{14, 2, 1, false}, {15, 2, 0, false}, {15, 2, 1, true}, {115, 3, 1, false}} {
		cost, e := p.SkillLearningCost(423, 0, 1, 0, tt.level, tt.growth, map[uint16]byte{3: tt.prereq})
		if (e == nil) != tt.ok || cost != 0 {
			t.Fatalf("Blink %+v: %v", tt, e)
		}
	}
	if p.decemberAwakening567(3, 3, 99) != 0 || p.decemberAwakening567(3, 2, 115) != 0 || p.decemberAwakening567(3, 3, 100) != 422 || p.decemberAwakening567(2, 3, 115) != 0 {
		t.Fatal("incorrect battle mage awakening boundary")
	}
}
