package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSkillCommandDefaultLock567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	save := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if dir == "" || save == "" {
		t.Skip("source-backed catalog and migrated DB required")
	}
	ck := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	const src = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	old, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	ck(e)
	old, e = old.WithSkillRules567()
	ck(e)
	c, e := old.WithSkillCommandDefaults567()
	ck(e)
	p, e := c.Profession(0)
	ck(e)
	oldP, e := old.Profession(0)
	ck(e)
	if oldP.SkillCommandsWithDefaults(nil) != nil {
		t.Fatal("default flag disabled but defaults injected")
	}
	if got := p.SkillCommandsWithDefaults(nil); !bytes.Equal(got[5], []byte{9, 4}) || !bytes.Equal(got[9], []byte{2, 1, 3, 4}) {
		t.Fatalf("bad source defaults %x %x", got[5], got[9])
	}
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	ck(e)
	h, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	ck(e)
	ctx := t.Context()
	file := filepath.Join(t.TempDir(), "skill.sqlite")
	in, e := os.Open(save)
	ck(e)
	out, e := os.Create(file)
	ck(e)
	_, e = io.Copy(out, in)
	ck(e)
	ck(out.Close())
	ck(in.Close())
	db, e := characters.Open(file)
	ck(e)
	db.EnableSkillEnhancement567()
	roles, e := db.List(ctx)
	ck(e)
	r := roles[0]
	other := roles[1]
	if r.ID != 1 || r.Profession != 0 {
		t.Fatal("wrong fixture")
	}
	originalOther, e := db.SkillCommands(ctx, other.ID)
	ck(e)
	ck(db.ReplaceSkillCommands(ctx, r.ID, nil))
	originalTrees, original, e := loadRoleSkillTrees(db, r, c, g, h)
	ck(e)
	// C331 snapshot contains one row ID9 with command count zero. It must
	// override (not erase) the default. Other source commands remain present.
	_, e = saveSkillCommandsCN(db, r, c, 331, []byte{1, 9, 0, 0})
	ck(e)
	ck(db.Close())
	db, e = characters.Open(file)
	ck(e)
	defer db.Close()
	db.EnableSkillEnhancement567()
	overrides, e := db.SkillCommands(ctx, r.ID)
	ck(e)
	if seq, ok := overrides[9]; !ok || len(seq) != 0 {
		t.Fatal("explicit empty disappeared")
	}
	merged := p.SkillCommandsWithDefaults(overrides)
	if len(merged[9]) != 0 || !bytes.Equal(merged[5], []byte{9, 4}) {
		t.Fatal("locked skill default restored or unrelated skill erased")
	}
	nextTrees, locked, e := loadRoleSkillTrees(db, r, c, g, h)
	ck(e)
	if !reflect.DeepEqual(nextTrees, originalTrees) || bytes.Equal(original, locked) {
		t.Fatal("lock modified layout or emitted same wire snapshot")
	}
	state, e := db.EnsureInitial(ctx, r, c)
	ck(e)
	state.SkillCommands = overrides
	state.RemainingSP, e = db.RemainingSkillPoints(ctx, r.ID, r.Level, g)
	ck(e)
	state.SkillOptions, e = db.LoadSkillOptions(ctx, r, src)
	ck(e)
	state.Learned, e = db.LoadLearnedSkills(ctx, r.ID, src)
	ck(e)
	layout, e := db.LoadSkillLayout(ctx, r.ID, src)
	ck(e)
	plan, e := prepareEntry(r, state, c, h, layout)
	ck(e)
	found := false
	for _, pk := range plan {
		if pk.ID == 19 {
			found = true
			if !bytes.Equal(pk.Body, locked) {
				t.Fatal("entry differed from reloaded skill snapshot")
			}
		}
	}
	if !found {
		t.Fatal("entry N19 absent")
	}
	// The same source default/explicit lock map feeds both skill pages,
	// verified at the protobuf serialization layer for two learned rows.
	trees := [2][]gamewire.Skill{{{ID: 9, Level: 1}}, {{ID: 9, Level: 1}}}
	unlockedWire, e := gamewire.SkillInfoWithCommands(115, trees, [2]uint16{}, [2]gamewire.SkillOptions{}, p.SkillCommandsWithDefaults(nil))
	ck(e)
	lockedWire, e := gamewire.SkillInfoWithCommands(115, trees, [2]uint16{}, [2]gamewire.SkillOptions{}, merged)
	ck(e)
	if bytes.Count(unlockedWire, []byte{32, 2, 32, 1, 32, 3, 32, 4}) != 2 || bytes.Contains(lockedWire, []byte{32, 2, 32, 1, 32, 3, 32, 4}) {
		t.Fatal("lock not applied across both pages")
	}
	_, e = saveSkillCommandsCN(db, r, c, 332, nil)
	ck(e)
	_, restored, e := loadRoleSkillTrees(db, r, c, g, h)
	ck(e)
	if !bytes.Equal(original, restored) {
		t.Fatal("reset failed to restore original N19")
	}
	afterOther, e := db.SkillCommands(ctx, other.ID)
	ck(e)
	if !reflect.DeepEqual(originalOther, afterOther) {
		t.Fatal("other role commands changed")
	}
}
