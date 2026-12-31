package main

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func odyssey567Catalog(t *testing.T) (string, odysseyRuntime) {
	t.Helper()
	dir := filepath.Join("..", "..", "catalogs", "cn-permanent")
	for _, file := range []string{"starter.json", "gameplay.json", "tutorial-dungeons.json", "odyssey.json", "odyssey-dungeons.json", "scripts-conquest.db"} {
		if _, err := os.Stat(filepath.Join(dir, file)); errors.Is(err, os.ErrNotExist) {
			t.Skipf("local Odyssey catalog unavailable: %v", err)
		} else if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	o := loadOdysseyRuntime(filepath.Join(dir, "odyssey.json"), filepath.Join(dir, "odyssey-dungeons.json"), a.Snapshot().Checksum)
	if !o.Ready {
		t.Fatal(o.Problem)
	}
	if err = catalog.PrepareOdysseyDungeons(a, &o.Dungeons); err != nil {
		t.Fatal(err)
	}
	return dir, o
}

func TestOdyssey567Scenes(t *testing.T) {
	_, o := odyssey567Catalog(t)
	layers, layeredGoals := 0, 0
	for _, d := range o.Dungeons.Dungeons {
		rules, err := catalog.ConfigureOdysseyMaze(&d)
		if err != nil || d.EntryFatigue != 10 || d.MinimumFatigue != 1 || rules.Difficulty != 2 {
			t.Fatalf("dungeon %d fatigue %d/%d difficulty %d: %v", d.ID, d.MinimumFatigue, d.EntryFatigue, rules.Difficulty, err)
		}
		seen := map[[2]byte]bool{d.Start: true}
		queue := [][2]byte{d.Start}
		for len(queue) > 0 {
			from := queue[0]
			queue = queue[1:]
			for w := range rules.Exits {
				if w.From == from && !seen[w.To] {
					seen[w.To] = true
					queue = append(queue, w.To)
				}
			}
		}
		if !seen[d.Boss] || len(seen) != len(d.Rooms) {
			t.Fatalf("dungeon %d missed source rooms %d/%d", d.ID, len(seen), len(d.Rooms))
		}
		for _, r := range d.Rooms {
			if len(r.Layered) != len(r.LayerRooms) {
				t.Fatalf("room %d layers missing", r.ID)
			}
			layers += len(r.LayerRooms)
			for _, l := range r.LayerRooms {
				if l.ID == d.ClearMap {
					layeredGoals++
				}
			}
		}
	}
	if len(o.Dungeons.Dungeons) != 50 || layers != 46 || layeredGoals != 18 {
		t.Fatalf("Odyssey dungeons=%d layers=%d layered objectives=%d", len(o.Dungeons.Dungeons), layers, layeredGoals)
	}
}

func TestOdyssey567Flow(t *testing.T) {
	dir, o := odyssey567Catalog(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	source := o.Rules.Source.Checksum
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), source)
	check(err)
	gameplay, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), source)
	check(err)
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(err)
	journal, err := catalog.LoadOdysseyJournal567(a, o.Rules)
	check(err)
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)

	drops, err := catalog.LoadOdysseyDrops(a, &gameplay)
	a.Close()
	check(err)
	o.Drops = drops
	intros, err := catalog.LoadDungeons(filepath.Join(dir, "tutorial-dungeons.json"), source)
	check(err)
	ctx := t.Context()
	// Enough for the complete 50-tier walk plus one last-point admission.
	store, err := characters.Open(filepath.Join(t.TempDir(), "odyssey.sqlite"), characters.Policy{InitialFatigue: 501})
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	check(store.OpenWorld(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.OpenMail(ctx))
	check(store.OpenLearnedSkills(ctx))
	check(store.OpenOdyssey567(ctx))
	check(store.ValidateAccountCeraMigration(ctx))
	options, err := hex.DecodeString("00000000ff00030002000000")
	check(err)
	role, err := store.Create(ctx, "Odyssey", 1, options)
	check(err)
	if role.Mode != characters.CharacterModeOdyssey || role.Level != 1 {
		t.Fatalf("created mode=%d level=%d", role.Mode, role.Level)
	}
	_, err = store.EnsureInitial(ctx, role, starter)
	check(err)
	check(store.EnsureInitialEquipment(ctx, role, starter, gameplay))
	_, err = o.GrantCreateReward(ctx, store, role.ID)
	check(err)
	intro, err := tutorial.New(starter, intros, role.Profession, uint16(role.ID))
	check(err)
	if intro.Dungeon.ID != 7114 {
		t.Fatalf("unexpected tutorial %d", intro.Dungeon.ID)
	}
	intro.Store, intro.Role, intro.Gameplay = store, role.ID, &gameplay
	selectBody := func(id uint32) []byte {
		body := make([]byte, 32)
		binary.LittleEndian.PutUint32(body, id)
		if id != 7114 {
			body[4] = 2
		}
		body[9], body[10] = 255, 255
		return body
	}
	handle := func(s *tutorial.Session, id uint16, b []byte) []tutorial.Packet {
		t.Helper()
		p, err := s.Handle(id, b)
		if err != nil {
			t.Fatalf("dungeon %d room %d C%d: %v", s.Dungeon.ID, s.Room.ID, id, err)
		}
		return p
	}
	handle(intro, 15, selectBody(7114)[:8])
	handle(intro, 16, selectBody(7114))
	handle(intro, 37, make([]byte, 16))
	result, err := finishTutorialReturn(ctx, store, source, intro, true)
	check(err)
	if result.Level != 2 || !intro.Graduated {
		t.Fatalf("intro completion %+v", result)
	}
	play := odysseyPlay567{store: store, runtime: &o, config: characters.OdysseyRules567{Rules: &o.Rules, Journal: journal, Starter: &starter, Quests: &qc, Gameplay: &gameplay}}
	_, err = play.apply(ctx, &role, 0, true)
	check(err)
	qs := &quest.Session{Role: role, Store: store, Catalog: &qc, Gameplay: &gameplay, Starter: &starter, World: &world.Session{Store: store, Role: role}}

	const first, next = 100004934, 100004935
	if _, err = o.Choose(selectBody(next), 1); err == nil {
		t.Fatal("next tier accepted before level 15")
	}
	d, err := o.Choose(selectBody(first), 1)
	check(err)
	rules, err := catalog.ConfigureOdysseyMaze(&d)
	check(err)
	if rules.Group != 40001 {
		t.Fatalf("unexpected first equipment group %d", rules.Group)
	}
	guaranteed, err := drops.Roll(gameplay, d, rules, d.Rooms[0].Monsters[1], odyssey567LowRoll{})
	check(err)
	if !slices.ContainsFunc(guaranteed, func(r catalog.OrdinaryReward) bool { return r.Item == 100051398 && r.Count == 1 }) {
		t.Fatalf("first smart-group candidate missing: %+v", guaranteed)
	}
	start := func(run string) *tutorial.Session {
		s, err := play.scene(&role, qs, selectBody(first), run)
		check(err)
		s.Run = run
		return s
	}
	s := start("odyssey-1")
	var calls int
	completeFirst := s.OnClear
	s.OnClear = func(mid uint32) error {
		if mid != 100016502 {
			t.Fatalf("premature clear %d", mid)
		}
		calls++
		return completeFirst(mid)
	}
	entry := handle(s, 16, selectBody(first))
	if !slices.ContainsFunc(entry, func(p tutorial.Packet) bool { return p.ID == 28 && p.Body[4] == 2 }) {
		t.Fatal("missing authored difficulty")
	}
	if s.FatigueUsed != 10 {
		t.Fatalf("admission spent %d", s.FatigueUsed)
	}
	if _, err = s.Settlement(46, make([]byte, 16)); err == nil {
		t.Fatal("settlement before clear")
	}
	var death []byte
	for x := byte(0); x < 5; x++ {
		if x != 0 {
			move := make([]byte, 128)
			move[0] = x
			handle(s, 45, move)
		}
		handle(s, 37, make([]byte, 16))
		if s.Room.ID != 100016498+uint32(x) || s.FatigueUsed != 10 {
			t.Fatalf("room %d fatigue %d", s.Room.ID, s.FatigueUsed)
		}
		if x == 0 {
			blocked := make([]byte, 128)
			blocked[0] = 1
			out := handle(s, 45, blocked)
			if len(out) != 1 || out[0].Body[0] != 0 || s.Room.ID != 100016498 {
				t.Fatal("uncleared room exit allowed")
			}
		}
		for _, m := range s.Room.Monsters {
			if m.Team == 0 {
				continue
			}
			death = make([]byte, 64)
			binary.LittleEndian.PutUint32(death, 4096+m.Row)
			binary.LittleEndian.PutUint16(death[4:], s.Actor)
			handle(s, 39, death)
			if s.Completed != (m.Template == 109019257) {
				t.Fatalf("bad hunt for %d", m.Template)
			}
		}
	}
	handle(s, 39, death)
	if calls != 1 || !s.Completed || role.Level != 15 {
		t.Fatalf("clears %d completed %v level %d", calls, s.Completed, role.Level)
	}
	if _, err = o.Choose(selectBody(next), role.Level); err != nil {
		t.Fatal(err)
	}
	before, err := store.Items(ctx, role.ID)
	check(err)
	s.QuestExperiencePreview = func(uint16) (uint32, error) { return 0, fmt.Errorf("unexpected ordinary quest lookup") }
	for n := 0; n < 2; n++ {
		result := handle(s, 46, make([]byte, 16))
		if len(result) < 3 || result[0].ID != 34 || result[1].ID != 37 || result[2].ID != 35 {
			t.Fatalf("bad result packets %+v", result)
		}
		handle(s, 69, nil)
		handle(s, 70, nil)
		handle(s, 71, []byte{1})
		p := handle(s, 72, []byte{1, 1})
		if len(p) != 1 || len(p[0].Body) != 16 || p[0].Body[2] != 1 {
			t.Fatalf("action response %+v", p)
		}
	}
	if s.CardGold != 0 || s.CardTemplate != 0 {
		t.Fatal("ordinary card reward leaked into Odyssey")
	}
	_, err = play.apply(ctx, &role, d.ID, false)
	check(err)
	after, err := store.Items(ctx, role.ID)
	check(err)
	xp, err := store.TotalExperience(ctx, role.ID)
	check(err)
	if !reflect.DeepEqual(before, after) || xp != gameplay.ExperienceForLevel(15) {
		t.Fatalf("replayed item or XP grant %d", xp)
	}
	retry := start("odyssey-1")
	handle(retry, 16, selectBody(first))
	if retry.FatigueUsed != 10 {
		t.Fatalf("duplicate run charged %d", retry.FatigueUsed)
	}
	handle(retry, 37, make([]byte, 16))
	// Pin an authored direct drop for the pickup replay; scene objects,
	// receipt keys and inventory updates still go through C39 and C43.
	fixed := gameplay
	fixed.DropSources = &catalog.OrdinaryDropSources{Monsters: map[uint32][]catalog.OrdinaryWeightedDrop{
		retry.Room.Monsters[1].Template: {{Item: 100051398, Weight: 1}},
	}}
	retry.Gameplay = &fixed
	died := make([]byte, 64)
	binary.LittleEndian.PutUint16(died[4:], retry.Actor)
	binary.LittleEndian.PutUint32(died, 4096)
	handle(retry, 39, died)
	if len(retry.Drops) != 0 {
		t.Fatal("friendly actor dropped loot")
	}
	binary.LittleEndian.PutUint32(died, 4097)
	handle(retry, 39, died)
	n := len(retry.Drops)
	handle(retry, 39, died)
	if n == 0 || len(retry.Drops) != n {
		t.Fatal("missing or duplicated direct drop")
	}
	picked := false
	for object, drop := range retry.Drops {
		if drop.Template != 100051398 {
			continue
		}
		pickup := make([]byte, 32)
		binary.LittleEndian.PutUint32(pickup, object)
		handle(retry, 43, pickup)
		stored, err := store.Items(ctx, role.ID)
		check(err)
		handle(retry, 43, pickup)
		again, err := store.Items(ctx, role.ID)
		check(err)
		if !retry.Drops[object].Collected || !reflect.DeepEqual(stored, again) || len(stored) != len(after)+1 {
			t.Fatal("invalid or duplicate pickup")
		}
		picked = true
		break
	}
	if !picked {
		t.Fatal("direct equipment not present")
	}
	for i, tier := range o.Rules.DungeonByLevel[1:] {
		if uint32(role.Level) != tier.Level {
			t.Fatalf("tier %d role at %d, want %d", tier.Dungeon, role.Level, tier.Level)
		}
		run, err := o.Choose(selectBody(tier.Dungeon), role.Level)
		check(err)
		maze, err := catalog.ConfigureOdysseyMaze(&run)
		check(err)
		r, err := play.scene(&role, qs, selectBody(run.ID), fmt.Sprintf("walk-%d", run.ID))
		check(err)
		completeRun := r.OnClear
		advances := 0
		r.OnClear = func(mid uint32) error {
			if mid != run.ClearMap {
				t.Fatalf("bad clear room for %d: %d", run.ID, mid)
			}
			advances++
			return completeRun(mid)
		}
		handle(r, 16, selectBody(run.ID))
		for n, pos := range odyssey567Route(t, run, maze) {
			if n > 0 {
				move := make([]byte, 128)
				move[0], move[1] = pos[0], pos[1]
				handle(r, 45, move)
			}
			layers := len(r.Room.LayerRooms)
			for layer := 0; layer <= layers; layer++ {
				if layer > 0 {
					move := make([]byte, 128)
					move[0], move[1], move[10], move[104] = pos[0], pos[1], 1, 4
					handle(r, 45, move)
				}
				handle(r, 37, make([]byte, 16))
				for _, m := range r.Room.Monsters {
					if m.Team == 0 || r.Dead[uint16(4096+m.Row)] || (maze.NonBlocking[r.Room.ID][uint16(4096+m.Row)] && m.Template != maze.Hunt) {
						continue
					}
					body := make([]byte, 64)
					binary.LittleEndian.PutUint32(body, 4096+m.Row)
					binary.LittleEndian.PutUint16(body[4:], r.Actor)
					handle(r, 39, body)
				}
				for _, actor := range r.Room.AICharacters {
					if !actor.Friendly {
						body := make([]byte, 64)
						binary.LittleEndian.PutUint32(body, 12288+actor.Row)
						binary.LittleEndian.PutUint16(body[4:], r.Actor)
						handle(r, 39, body)
					}
				}
			}
		}
		want, _ := o.Rules.OdysseyLevelAfterClear(run.ID)
		if !r.Completed || advances != 1 || uint32(role.Level) != want || r.FatigueUsed != uint16((i+2)*10) {
			t.Fatalf("tier %d completed %v calls %d level %d/%d fatigue %d", run.ID, r.Completed, advances, role.Level, want, r.FatigueUsed)
		}
		exit := make([]byte, 16)
		exit[0], exit[1] = 1, 2
		reply := handle(r, 72, exit)
		if len(reply) != 4 || reply[3].ID != 72 || len(reply[3].Body) != 16 || reply[3].Body[2] != 2 {
			t.Fatalf("tier %d early return %+v", run.ID, reply)
		}
		for _, drop := range r.Drops {
			if drop.Gold != 0 || drop.Template == 0 || drop.Template == 10326880 {
				t.Fatalf("invalid Odyssey drop %+v", drop)
			}
		}
	}
	if role.Level != 115 {
		t.Fatalf("final level %d", role.Level)
	}
	one := start("odyssey-last")
	handle(one, 16, selectBody(first))
	if one.FatigueUsed != 501 {
		t.Fatalf("last point not consumed: %d", one.FatigueUsed)
	}
	if _, err = start("odyssey-empty").Handle(16, selectBody(first)); err == nil {
		t.Fatal("zero fatigue admission")
	}
	graduation, err := play.apply(ctx, &role, 0, true)
	check(err)
	if !graduation.Graduated || role.Mode != characters.CharacterModeOrdinary || role.Awakening != 3 || len(graduation.Completed) != 50 {
		t.Fatal("incomplete graduation")
	}
	if _, err := play.scene(&role, qs, selectBody(first), "postgrad"); err == nil {
		t.Fatal("graduated character entered an Odyssey dungeon")
	}
}

type odyssey567LowRoll struct{}

func (odyssey567LowRoll) NextInt(int64) (int64, error) { return 0, nil }

func odyssey567Route(t *testing.T, d catalog.Dungeon, m catalog.OdysseyMaze) [][2]byte {
	t.Helper()
	path := [][2]byte{d.Start}
	var goals [][2]byte
	if m.GateHunt != 0 {
		for _, r := range d.Rooms {
			if slices.ContainsFunc(r.Monsters, func(actor catalog.Monster) bool { return actor.Template == m.GateHunt }) {
				goals = append(goals, [2]byte{r.X, r.Y})
			}
		}
	}
	goals = append(goals, d.Boss)
	for _, goal := range goals {
		src := path[len(path)-1]
		prev := map[[2]byte][2]byte{src: src}
		q := [][2]byte{src}
		for len(q) > 0 {
			from := q[0]
			q = q[1:]
			for _, r := range d.Rooms {
				pos := [2]byte{r.X, r.Y}
				if _, ok := prev[pos]; ok || !m.Exits[catalog.ConquestWarp{From: from, To: pos}] || (goal != d.Boss && pos == d.Boss) {
					continue
				}
				prev[pos] = from
				q = append(q, pos)
			}
		}
		if _, ok := prev[goal]; !ok {
			t.Fatalf("tier %d unreachable %v", d.ID, goal)
		}
		var route [][2]byte
		for pos := goal; pos != src; pos = prev[pos] {
			route = append(route, pos)
		}
		slices.Reverse(route)
		path = append(path, route...)
	}
	return path
}
