package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// Exercises the scripted tutorial return and the first story quest using
// locally generated catalogs. All character state lives in a disposable DB.
func TestTutorialToFirstQuestCatalog(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to a generated catalog directory")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	quests, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	source := quests.Source.Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(err)
	gameplay, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(err)
	intros, err := catalog.LoadDungeons(filepath.Join(dir, "tutorial-dungeons.json"), source)
	check(err)
	mazes, err := catalog.LoadDungeons(filepath.Join(dir, "quest-dungeons.json"), source)
	check(err)

	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "tutorial.sqlite"), characters.Policy{InitialFatigue: 156})
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	check(store.OpenWorld(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.ValidateAccountCeraMigration(ctx))
	options := make([]byte, 12)
	options[4] = 255 // Same ordinary character preset as cmd/pvfseedrole.
	role, err := store.Create(ctx, "QuestTest", 0, options)
	check(err)
	_, err = store.EnsureInitial(ctx, role, starter)
	check(err)
	check(store.EnsureInitialEquipment(ctx, role, starter, gameplay))
	intro, err := tutorial.New(starter, intros, role.Profession, uint16(role.ID))
	check(err)
	intro.Store, intro.Role, intro.Gameplay = store, role.ID, &gameplay
	intro.Active, intro.Loaded = true, true
	check(store.SaveTutorialRoom(ctx, role.ID, source, intro.Room.ID))
	town := &world.Session{Store: store, Role: role}
	s := quest.Session{Store: store, Role: role, World: town, Catalog: &quests, Starter: &starter, Gameplay: &gameplay, Dungeons: &mazes}
	result, err := finishTutorialReturn(ctx, store, source, intro)
	check(err)
	if result.Level != 2 || result.Total != gameplay.ExperienceForLevel(2) || !intro.Graduated || intro.Active {
		t.Fatalf("unexpected tutorial completion: %+v", result)
	}
	done, err := store.TutorialCompleted(ctx, role.ID, source)
	check(err)
	if !done {
		t.Fatal("missing completion for active catalog")
	}
	roles, err := store.List(ctx)
	check(err)
	if len(roles) != 1 || roles[0].Level != result.Level {
		t.Fatalf("roster after tutorial: %+v", roles)
	}
	// The town landing refresh must pick up the persisted XP even though
	// both sessions still hold the original level-one role.
	_, err = s.Refresh()
	check(err)
	if s.Role.Level != result.Level || town.Role.Level != result.Level {
		t.Fatalf("stale quest/town levels: %d/%d", s.Role.Level, town.Role.Level)
	}
	const first = 3145
	states := func(status string, remaining uint32) []characters.QuestState {
		t.Helper()
		rows, err := store.Quests(ctx, role.ID, source)
		check(err)
		if len(rows) != 1 || rows[0].ID != first || rows[0].Status != status || rows[0].Remaining != remaining {
			t.Fatalf("expected quest %d %s remaining=%d, got %+v", first, status, remaining, rows)
		}
		return rows
	}
	accept := [16]byte{31, 0, 0x49, 0x0c}
	for _, want := range []string{"quest_accepted", "quest_accept_retry"} {
		packets, err := s.Handle(31, accept[:])
		check(err)
		if len(packets) == 0 || packets[0].ID != 31 || packets[0].Name != want {
			t.Fatalf("expected %s reply, got %+v", want, packets)
		}
	}
	active := states("accepted", 1)
	selection := [32]byte{0: 3, 9: 255, 10: 255, 16: 0x49, 17: 0x0c}
	maze, err := chooseStoryMaze(mazes, selection[:], map[uint16]bool{active[0].ID: true}, s.Role.Level)
	check(err)
	if maze.ID != 3 || maze.QuestID != first || maze.MazeIndex != 1 {
		t.Fatalf("unexpected dungeon %d quest %d maze %d", maze.ID, maze.QuestID, maze.MazeIndex)
	}

	turnIn := [16]byte{34, 0, 0x49, 0x0c, 255, 255, 0, 0, 255, 255}
	if _, err := s.Handle(34, turnIn[:]); err == nil {
		t.Fatal("accepted turn-in before map completion")
	}
	states("accepted", 1)
	// Invoke the same completion callback as the story dungeon, without
	// simulating a battle or granting any monster experience.
	goal := uint32(quests.Quests[first].ObjectiveCells[0].Value)
	if !slices.ContainsFunc(maze.Rooms, func(r catalog.Room) bool { return r.ID == goal }) {
		t.Fatalf("objective map %d missing from story maze", goal)
	}
	check(s.ClearMap(goal))
	progress := [16]byte{33, 0, 0x49, 0x0c}
	_, err = s.Handle(33, progress[:])
	check(err)
	states("accepted", 0)
	reward, err := catalog.QuestRewards(gameplay.Rules["n_quest/questparameter.etc"], quests.Quests[first],
		s.Role.Level, role.Profession, role.Growth, gameplay)
	check(err)
	wantTotal := result.Total + uint64(reward.Experience)
	var receipt []byte
	for attempt := 0; attempt < 2; attempt++ {
		packets, err := s.Handle(34, turnIn[:])
		check(err)
		if len(packets) == 0 || packets[0].Name != "quest_reward_committed" {
			t.Fatalf("missing quest reward response on attempt %d", attempt+1)
		}
		xp, err := store.TotalExperience(ctx, role.ID)
		check(err)
		if xp != wantTotal || s.Role.Level != gameplay.Level(wantTotal) || town.Role.Level != s.Role.Level {
			t.Fatalf("turn-in %d: XP=%d want %d, quest/town levels=%d/%d", attempt+1, xp, wantTotal, s.Role.Level, town.Role.Level)
		}
		if attempt == 0 {
			receipt = bytes.Clone(packets[0].Body)
		} else if !bytes.Equal(receipt, packets[0].Body) {
			t.Fatal("turn-in retry changed the reward receipt")
		}
	}
	completed := states("completed", 0)
	const next = 4873
	required := quests.Quests[next].MinimumLevel
	visible := slices.Contains(s.Available(completed), next)
	t.Logf("tutorial XP=%d, quest %d XP=%d, total=%d, level=%d, quest %d minimum=%d visible=%t",
		result.Total, first, reward.Experience, wantTotal, s.Role.Level, next, required, visible)
	if reward.Experience == 0 || visible != (uint32(s.Role.Level) >= required) {
		t.Fatal("unexpected first quest reward or next quest availability")
	}
	// Check the prerequisite separately at the catalog level boundary.
	// The preview does not grant combat XP or change the role in the DB.
	preview := s
	preview.Role.Level = byte(required)
	if slices.Contains(preview.Available(active), next) || !slices.Contains(preview.Available(completed), next) {
		t.Fatalf("quest %d must require completion of quest %d at level %d", next, first, required)
	}
}
