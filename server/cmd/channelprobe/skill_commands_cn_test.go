package main

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestCNSkillCommandSaveAndReset(t *testing.T) {
	store, role := soloStore(t)
	starter := catalog.Starter{Professions: []catalog.Profession{
		{ID: role.Profession, SkillDefinitions: map[uint16]catalog.Script{21: {}, 22: {}}},
		{ID: 0, SkillDefinitions: map[uint16]catalog.Script{23: {}}},
	}}
	read := func(want map[uint16][]byte) {
		t.Helper()
		got, err := store.SkillCommands(t.Context(), role.ID)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("commands = %v, want %v, error %v", got, want, err)
		}
	}
	both := []byte{2, 21, 0, 1, 8, 22, 0, 5, 9, 0, 1, 2, 4}
	if n, err := saveSkillCommandsCN(store, role, starter, 331, both); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	for _, invalid := range [][]byte{
		{2, 21, 0, 1, 4, 23, 0, 1, 8}, // second skill belongs to another job
		{1, 21, 0, 1, 5}, {1, 21, 0, 1, 6}, {1, 21, 0, 1, 3},
		{1, 21, 0, 2, 8, 8}, {1, 21, 0, 2, 7, 8}, {1, 21, 0, 2, 13, 8},
		{1, 21, 0, 6, 0, 1, 2, 3, 0, 8}, {1, 21, 0, 2, 8},
	} {
		if _, err := saveSkillCommandsCN(store, role, starter, 331, invalid); err == nil {
			t.Fatalf("saved invalid command %x", invalid)
		}
	}
	if _, err := saveSkillCommandsCN(store, role, starter, 332, []byte{1}); err == nil {
		t.Fatal("malformed reset accepted")
	}
	read(map[uint16][]byte{21: {8}, 22: {9, 0, 1, 2, 4}})
	if _, err := saveSkillCommandsCN(store, role, starter, 331, []byte{1, 22, 0, 2, 12, 6}); err != nil {
		t.Fatal(err)
	}
	read(map[uint16][]byte{22: {12, 6}})
	if _, err := saveSkillCommandsCN(store, role, starter, 332, nil); err != nil {
		t.Fatal(err)
	}
	read(map[uint16][]byte{})
}

// Replay the four identical edits on a private copy of a CN checkpoint.
func TestCNSkillCommandCheckpoint(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_SKILL_COMMAND_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("requires a CN female Slayer checkpoint and matching catalogs")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(save)
	check(err)
	path := filepath.Join(t.TempDir(), "commands.sqlite")
	check(os.WriteFile(path, data, 0600))
	store, err := characters.Open(path)
	check(err)
	defer func() { store.Close() }()
	ctx := t.Context()
	roles, err := store.List(ctx)
	check(err)
	pos := slices.IndexFunc(roles, func(r characters.Role) bool {
		return r.Profession == 11 && r.Growth == 1 && r.Level == 115 && r.Awakening == 3
	})
	if pos < 0 {
		t.Fatal("no third-awakened level 115 Sword Master")
	}
	r := roles[pos]
	q, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	src := q.Source.Checksum
	c, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(err)
	g, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(err)
	h, err := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	check(err)
	check(store.ReplaceSkillCommands(ctx, r.ID, nil))
	before, original, err := loadRoleSkillTrees(store, r, c, g, h)
	check(err)
	edit := []byte{1, 21, 0, 1, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	for range 4 {
		_, err = saveSkillCommandsCN(store, r, c, 331, edit)
		check(err)
	}
	check(store.Close())
	store, err = characters.Open(path)
	check(err)
	after, refreshed, err := loadRoleSkillTrees(store, r, c, g, h)
	check(err)
	if !reflect.DeepEqual(before, after) || !bytes.Contains(refreshed, []byte{16, 21, 24, 1, 32, 8}) {
		t.Fatal("relogin changed a skill/slot or lost the Space command")
	}
	state, err := store.EnsureInitial(ctx, r, c)
	check(err)
	state.SkillCommands, err = store.SkillCommands(ctx, r.ID)
	check(err)
	state.SkillOptions, err = store.LoadSkillOptions(ctx, r, src)
	check(err)
	state.RemainingSP, err = store.RemainingSkillPoints(ctx, r.ID, r.Level, g)
	check(err)
	state.Learned, err = store.LoadLearnedSkills(ctx, r.ID, src)
	check(err)
	layout, err := store.LoadSkillLayout(ctx, r.ID, src)
	check(err)
	plan, err := prepareEntry(r, state, c, h, layout)
	check(err)
	idx := slices.IndexFunc(plan, func(p entryPacket) bool { return p.ID == 19 })
	if idx < 0 || !bytes.Equal(plan[idx].Body, refreshed) {
		t.Fatal("entry and in-game skill updates disagree")
	}
	// Re-apply the current evolution page through C29 without changing SP.
	request := make([]byte, 56)
	request[5] = 1
	copy(request[6:], state.SkillOptions[0].Evolution)
	_, reply, err := purchaseSkillPlan(store, r, c, g, h, after, request)
	check(err)
	if len(reply) < 2 || reply[1].ID != 19 || !bytes.Equal(reply[1].Body, refreshed) {
		t.Fatal("skill learning refresh lost the saved binding")
	}
	_, err = saveSkillCommandsCN(store, r, c, 332, nil)
	check(err)
	_, reset, err := loadRoleSkillTrees(store, r, c, g, h)
	check(err)
	if !bytes.Equal(original, reset) {
		t.Fatal("reset failed to restore identical ranks, SP, VP, slots and defaults")
	}
}
