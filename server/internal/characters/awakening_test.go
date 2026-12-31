package characters

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func TestAwakeningTransitionsAndGuards(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(":memory:")
	check(err)
	defer s.Close()
	check(s.OpenQuests(ctx))
	opts := []byte{0, 0, 0, 0, 255, 0, 1, 0, 0, 0, 0, 0}
	r, err := s.Create(ctx, "Rider", 11, opts)
	check(err)
	src := pvf.ArchiveSnapshot{Checksum: "test-source"}
	p := catalog.Profession{ID: 11, Job: "[at swordman]", Branches: []catalog.InitialBranch{{Index: 1}}, Source: catalog.Script{Cells: []pvf.Token{
		{Type: 3, Text: "[growtype 2]"}, {Type: 3, Text: "[awakening 1]"}, {Type: 3, Text: "[awakening 2]"},
		{Type: 3, Text: "[awakening 3]"}, {Type: 3, Text: "[max grow count]"}, {Value: 1},
	}}}
	starter := catalog.Starter{Source: src, Professions: []catalog.Profession{p}}
	q := catalog.QuestDefinition{ID: 23108, Jobs: []string{"[all]"}, GrowTypes: []int32{-1}, Script: catalog.Script{Cells: []pvf.Token{
		{Type: 3, Text: "[deprecated awakening quest]"}, {Type: 3, Text: "[character]"}, {Type: 6, Text: "[at swordman]"},
		{Type: 3, Text: "[/character]"}, {Type: 3, Text: "[/deprecated awakening quest]"},
	}}}
	qc := catalog.QuestCatalog{Source: src, Quests: map[uint32]catalog.QuestDefinition{23108: q}}
	exec := func(sql string, args ...any) { t.Helper(); _, e := s.db.ExecContext(ctx, sql, args...); check(e) }
	refuse := func(target byte, why string) {
		t.Helper()
		_, err := s.Awaken(ctx, r.ID, target, &starter, &qc)
		if err == nil || !strings.Contains(AwakeningNotice(err), why) {
			t.Fatalf("stage %d expected %s, got %v", target, why, err)
		}
	}
	check(s.MarkTutorialComplete(ctx, r.ID, src.Checksum))
	refuse(0, "无效")
	refuse(4, "无效")
	refuse(2, "上一阶段")
	refuse(1, "50级")
	exec("UPDATE characters SET level=50")
	exec("UPDATE tutorial_progress SET complete=0")
	refuse(1, "教程")
	check(s.MarkTutorialComplete(ctx, r.ID, src.Checksum))
	refuse(1, "前置")
	exec("INSERT INTO quests VALUES(?,?,?,?,?)", r.ID, 23108, src.Checksum, "accepted", 1)
	refuse(1, "前置")
	exec("UPDATE quests SET status='completed',remaining=0,source='other'")
	refuse(1, "前置")
	exec("UPDATE quests SET source=?", src.Checksum)
	qc.Source.Checksum = "other"
	refuse(1, "不匹配")
	qc.Source = src
	q.Jobs = []string{"[mage]"}
	qc.Quests[23108] = q
	refuse(1, "前置")
	q.Jobs = []string{p.Job}
	qc.Quests[23108] = q
	opts[6] = 0
	exec("UPDATE characters SET options=?", opts)
	refuse(1, "职业")
	opts[6] = 1
	exec("UPDATE characters SET options=?", opts)
	exec("UPDATE characters SET account='deleted:test'")
	refuse(1, "重新选择角色")
	exec("UPDATE characters SET account='local-stage1'")
	exec("CREATE TRIGGER reject_awaken BEFORE UPDATE OF awakening ON characters BEGIN SELECT RAISE(ABORT,'test failure'); END")
	refuse(1, "重新选择角色")
	exec("DROP TRIGGER reject_awaken")
	for i, level := range []byte{50, 75, 100} {
		target := byte(i + 1)
		exec("UPDATE characters SET level=?", level-1)
		refuse(target, "需要达到")
		rows, err := s.List(ctx)
		check(err)
		if len(rows) != 1 || rows[0].Awakening != target-1 {
			t.Fatalf("mutation on refusal: %+v", rows)
		}
		exec("UPDATE characters SET level=?", level)
		for _, request := range []byte{target, target, 1} {
			got, err := s.Awaken(ctx, r.ID, request, &starter, &qc)
			check(err)
			if got.Awakening != target || got.PackedGrowth() != target<<4|1 || got.Growth != 1 || !bytes.Equal(opts, got.Options) || got.Level != level {
				t.Fatalf("stage %d retry %d gave %+v", target, request, got)
			}
		}
	}
	if strings.Contains(AwakeningNotice(errors.New("internal error")), "internal") {
		t.Fatal("leaked internal error")
	}
}

func TestAwakeningCNMigrationAndReselect(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_MAIN_STORY_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("requires level 115 CN checkpoint and matching catalogs")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	original, err := os.ReadFile(save)
	check(err)
	copyPath := filepath.Join(t.TempDir(), "awakening.sqlite")
	check(os.WriteFile(copyPath, original, 0600))
	s, err := Open(copyPath)
	check(err)
	defer s.Close()
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	c, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), qc.Source.Checksum)
	check(err)
	rows, err := s.List(ctx)
	check(err)
	i := slices.IndexFunc(rows, func(r Role) bool { return r.Level == 115 && r.Profession == 11 && r.Growth == 1 && r.Awakening == 0 })
	if i < 0 {
		t.Fatal("expected a non-awakened level 115 female Slayer")
	}
	r := rows[i]
	if _, err = s.SkipMainStory(ctx, r.ID, &c, &qc); err != nil {
		t.Fatal(err)
	}
	before, err := s.Quests(ctx, r.ID, qc.Source.Checksum)
	check(err)
	xp, err := s.TotalExperience(ctx, r.ID)
	check(err)
	for stage := byte(1); stage <= 3; stage++ {
		got, err := s.Awaken(ctx, r.ID, stage, &c, &qc)
		check(err)
		if got.Awakening != stage || got.PackedGrowth() != stage<<4|1 {
			t.Fatalf("stage %d: %+v", stage, got)
		}
	}
	check(s.Close())
	reloaded, err := Open(copyPath)
	check(err)
	defer reloaded.Close()
	p := make([]byte, 16)
	binary.LittleEndian.PutUint32(p, uint32(r.Slot))
	selected, err := reloaded.Select(ctx, p)
	check(err)
	r.Awakening = 3
	if !reflect.DeepEqual(selected, r) {
		t.Fatalf("reselected character mismatch: %+v / %+v", selected, r)
	}
	after, err := reloaded.Quests(ctx, r.ID, qc.Source.Checksum)
	check(err)
	afterXP, err := reloaded.TotalExperience(ctx, r.ID)
	check(err)
	if !reflect.DeepEqual(before, after) || xp != afterXP {
		t.Fatal("awakening changed experience or quest progress")
	}
	rows[i] = r
	again, err := reloaded.List(ctx)
	check(err)
	if !reflect.DeepEqual(rows, again) {
		t.Fatal("another character was mutated")
	}
	unchanged, err := os.ReadFile(save)
	check(err)
	if !bytes.Equal(original, unchanged) {
		t.Fatal("original checkpoint was modified")
	}
	t.Logf("CN %d/%d reached stage %d, packed growth=0x%02x, retained %d quests", r.Profession, r.Growth, r.Awakening, r.PackedGrowth(), len(after))
}
