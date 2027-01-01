package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEngravedCandidateActualNPC567(t *testing.T) {
	path, base := os.Getenv("DNF_TEST_ENGRAVED_CACHE"), os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" || base == "" {
		t.Skip("actual sources required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadEngravedRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Dir(base)
	q, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	hash := q.Source.Checksum
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	w, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	if e = catalog.InstallEngravedQuests567(a, &w, &q, &g); e != nil {
		t.Fatal(e)
	}
	table := &world.ChannelTownTable{Rooms: map[uint32]world.ChannelTownRoom{}, Admissions: map[uint32]world.ChannelTownAdmission{}}
	if e = world.InstallEngravedChannel567(a, &w, table); e != nil {
		t.Fatal("actual channel", e)
	}
	if r := table.Rooms[127]; r.Town != 253 || r.Area != 0 {
		t.Fatal("actual channel landing", r)
	}
	if ad := table.Admissions[127]; ad.MinimumLevel == nil || *ad.MinimumLevel != 115 {
		t.Fatal("actual channel level", ad)
	}
	ctx := context.Background()
	st, e := characters.Open(filepath.Join(t.TempDir(), "entry.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	for _, fn := range []func(context.Context) error{st.OpenGameplay, st.OpenQuests, st.OpenWorld} {
		if e = fn(ctx); e != nil {
			t.Fatal(e)
		}
	}
	opt := make([]byte, 12)
	opt[4] = 255
	opt[6] = 1
	r, e := st.Create(ctx, "Entry", 0, opt)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = st.AddExperience(ctx, r.ID, "entry-fixture", g.ExperienceForLevel(115), g.Level); e != nil {
		t.Fatal(e)
	}
	r.Level = 115
	r.Fame = 119414
	town := &world.Session{Catalog: &w, Store: st, Role: r, Transient: true, Position: characters.Position{Town: 253, Area: 1, X: 1750, Y: 336}}
	s := Session{EngravedChannel567: true, Catalog: &q, Gameplay: &g, Store: st, Role: r, World: town}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	if e = s.BeginEngravedCandidate567(rules, "fixture", 100005274, 100003123, now); e == nil {
		t.Fatal("missing quest prerequisite allowed")
	}
	// Fixture records the authored prerequisite completion; production never
	// creates or completes this quest as a side effect of admission.
	if e = st.AcceptQuest(ctx, r.ID, 22600, hash, 0); e != nil {
		t.Fatal(e)
	}
	if _, e = st.FinishQuest(ctx, r.ID, 22600, hash, catalog.QuestReward{}, g.Level); e != nil {
		t.Fatal(e)
	}
	town.Position.Area = 0
	if e = s.BeginEngravedCandidate567(rules, "fixture", 100005274, 100003123, now); e == nil {
		t.Fatal("Seria bypass")
	}
	town.Position.Area = 1
	if e = s.BeginEngravedCandidate567(rules, "fixture", 100005274, 100002684, now); e == nil {
		t.Fatal("related NPC mistaken for source NPC")
	}
	town.Role.ID++
	if e = s.BeginEngravedCandidate567(rules, "fixture", 100005274, 100003123, now); e == nil {
		t.Fatal("unowned role")
	}
	town.Role.ID--
	if e = s.BeginEngravedCandidate567(rules, "fixture", 100005274, 100003123, now); e != nil {
		t.Fatal(e)
	}
}
