package quest

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

// Run the 56.7.15 quest overlay against an older save containing both active
// and finished event rows. The persisted rows must survive every refresh.
func TestQuestSession567(t *testing.T) {
	base, old, current := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_565_CACHE"), os.Getenv("DNF_TEST_567_CACHE")
	if base == "" || old == "" || current == "" {
		t.Skip("requires CN gameplay and both event catalogs")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func(path string) *pvf.Archive {
		a, e := pvf.OpenInspectionCache(path)
		check(e)
		t.Cleanup(func() { a.Close() })
		return a
	}
	a, road, newer := open(base), open(old), open(current)
	w, err := catalog.LoadWorld(filepath.Join(filepath.Dir(base), "world.json"))
	check(err)
	q := catalog.QuestCatalog{Source: w.Source, Quests: map[uint32]catalog.QuestDefinition{}}
	check(catalog.InstallPrimevalRoadTown(road, &w, &q))
	check(catalog.ApplyQuests567(&q, newer))
	g := catalog.Gameplay{Source: w.Source, Rules: map[string]catalog.Script{}, ExperienceThresholds: make([]uint64, 114)}
	for _, key := range []string{"n_quest/questparameter.etc", "etc/sptable.etc"} {
		g.Rules[key], err = catalog.ReadScript(a, key)
		check(err)
	}
	for n := range g.ExperienceThresholds {
		g.ExperienceThresholds[n] = uint64(n + 1)
	}
	loot, err := catalog.ImportPrimevalRoadLoot(road)
	check(err)
	g.Items = loot.Items
	store, err := characters.Open(":memory:")
	check(err)
	defer store.Close()
	check(store.OpenGameplay(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.OpenWorld(ctx))
	check(store.EnablePrimevalRoadQuests(&q))
	role, err := store.Create(ctx, "Updated", 0, make([]byte, 12))
	check(err)
	src := w.Source.Checksum
	check(store.MarkTutorialComplete(ctx, role.ID, src))
	_, _, err = store.AddExperience(ctx, role.ID, "level", 114, g.Level)
	check(err)
	role.Level = 115
	town := &world.Session{Store: store, Role: role, Catalog: &w, Position: characters.Position{Town: 38, Area: 1}}
	starter := catalog.Starter{Source: w.Source, Professions: []catalog.Profession{{ID: 0, Job: "[fighter]"}}}
	s := Session{Store: store, Role: role, World: town, Starter: &starter, Catalog: &q, Gameplay: &g}
	for _, id := range []uint16{26579, 26585, 26586, 26587, 26598, 26588} {
		check(store.AcceptQuest(ctx, role.ID, id, src, 0))
		if id != 26586 && id != 26587 {
			_, err = store.FinishQuest(ctx, role.ID, id, src, catalog.QuestReward{}, g.Level)
			check(err)
		}
	}
	read := func() []characters.QuestState {
		t.Helper()
		raw, err := store.Quests(ctx, role.ID, src)
		check(err)
		return raw
	}
	before := read()
	if len(before) != 6 {
		t.Fatal("fixture", before)
	}
	visible, err := s.visibleStates(ctx)
	check(err)
	if len(visible) != 2 || !slices.Equal(s.Available(before), []uint32{26589}) {
		t.Fatal("legacy entries exposed", visible, s.Available(before))
	}
	for _, refresh := range []func() ([]Packet, error){s.Refresh, s.RefreshAfterStorySkip} {
		packets, err := refresh()
		check(err)
		for _, p := range packets {
			want := map[uint16][]byte{291: gamewire.QuestTriggers(visible), 342: gamewire.CompletedQuests(visible), 21: gamewire.AvailableQuests(115, []uint32{26589})}
			if !bytes.Equal(p.Body, want[p.ID]) {
				t.Fatal("wrong quest packet", p.ID, p.Body)
			}
		}
	}
	if !slices.Equal(before, read()) {
		t.Fatal("refresh changed save")
	}
	request := func(op, id uint16, journal bool) error {
		p := [16]byte{byte(op), 0, byte(id), byte(id >> 8)}
		if op == 34 {
			p[4], p[5], p[8], p[9] = 255, 255, 255, 255
			if journal {
				p[6] = 1
			}
		}
		_, err := s.Handle(op, p[:])
		return err
	}
	for _, retired := range []uint16{26579, 26585, 26586, 26587} {
		if request(31, retired, false) == nil {
			t.Fatal("legacy quest accepted", retired)
		}
	}
	if request(31, 26589, false) == nil {
		t.Fatal("material accepted away from issuer")
	}
	town.Position = characters.Position{Town: 269, Area: 0, X: 380, Y: 214}
	check(request(31, 26589, false))
	if request(34, 26589, false) == nil || request(32, 26589, false) == nil {
		t.Fatal("material not required or abandonment allowed")
	}
	s.InDungeon = true
	poll := func(left uint32) {
		t.Helper()
		p := [16]byte{33, 0, 0xdd, 0x67, 0x20}
		out, err := s.Handle(33, p[:])
		check(err)
		if len(out) != 1 || out[0].ID != 33 || binary.LittleEndian.Uint32(out[0].Body[3:]) != left {
			t.Fatal("collection poll", out)
		}
	}
	poll(1)
	_, err = store.GrantBagItem(ctx, role.ID, "sample", catalog.RoadQuestItem, 1, 1, "[quest]")
	check(err)
	poll(0)
	if request(34, 26589, true) == nil {
		t.Fatal("submitted in combat")
	}
	s.InDungeon = false
	town.Position = characters.Position{Town: 38, Area: 1}
	if request(34, 26589, false) == nil {
		t.Fatal("non-journal completion without NPC")
	}
	check(request(34, 26589, true))
	gold, err := store.Gold(ctx, role.ID)
	check(err)
	check(request(34, 26589, true))
	got, err := store.Gold(ctx, role.ID)
	check(err)
	items, err := store.Items(ctx, role.ID)
	check(err)
	if got == 0 || got != gold || len(items) != 1 || items[0].Template != catalog.RoadQuestItem || items[0].Quantity != 1 {
		t.Fatal("bad reward or duplicate", got, gold, items)
	}
	after := read()
	if len(after) != 7 {
		t.Fatal("missing quest record", after)
	}
	for _, r := range before {
		if !slices.Contains(after, r) {
			t.Fatal("previous state altered", r)
		}
	}
}
