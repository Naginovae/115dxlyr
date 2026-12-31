package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"testing"
)

func TestSkillResetPreservesExpertAndSecondPage(t *testing.T) {
	ctx := t.Context()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	s, e := Open(":memory:")
	check(e)
	defer s.Close()
	r, e := s.Create(ctx, "Expert", 0, make([]byte, 12))
	check(e)
	var g catalog.Gameplay
	g.Source.Checksum = "test"
	g.Rules = map[string]catalog.Script{"etc/sptable.etc": {Cells: []pvf.Token{{Type: 3, Text: "[sp table]"}, {Type: 0, Value: 1}, {Type: 0, Value: 120}}}}
	tx, e := s.db.BeginTx(ctx, nil)
	check(e)
	check(commitExpertJob(ctx, tx, r.ID, "test", catalog.ExpertInitial{Type: 1, Level: 1, Skills: []catalog.Skill{{ID: 801, Level: 1}}}))
	check(tx.Commit())
	_, e = s.db.Exec("INSERT INTO learned_skills VALUES(?,0,5,3,45,'test'),(?,0,170,1,0,'test'),(?,1,6,1,20,'test')", r.ID, r.ID, r.ID)
	check(e)
	preview := func(learned [2][]LearnedSkill, sp [2]uint16, o [2]SkillOptions) (SkillLayout, error) {
		if sp != [2]uint16{100, 100} || len(learned[0]) != 1 || learned[0][0].ID != 801 || len(learned[1]) != 2 || learned[1][0].ID != 6 {
			t.Errorf("wrong reset %v %v", sp, learned)
		}
		return SkillLayout{{801: 14}, {6: 0, 801: 14}}, nil
	}
	_, _, e = s.ApplySkillPage(ctx, r.ID, SkillPurchase{Reset: true}, catalog.Profession{}, [2]map[uint16]byte{}, g, preview)
	check(e)
	learned, e := s.LoadLearnedSkills(ctx, r.ID, "test")
	check(e)
	sp, e := s.RemainingSkillPoints(ctx, r.ID, 1, g)
	check(e)
	_, e = preview(learned, sp, [2]SkillOptions{})
	check(e)
}
