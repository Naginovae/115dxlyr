package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestEngravedQuestActual567(t *testing.T) {
	path, extra := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_LATEQUEST_CACHE")
	if path == "" || extra == "" {
		t.Skip("requires actual base and original 56.7.15 late quest resource")
	}
	dir := filepath.Dir(path)
	a, e := pvf.OpenScriptCache(extra)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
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
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	if e = catalog.InstallEngravedQuests567(a, &w, &q, &g); e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	st, e := characters.Open(filepath.Join(t.TempDir(), "engraved.sqlite"))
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
	r, e := st.Create(ctx, "Engraved", 0, opt)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = st.AddExperience(ctx, r.ID, "fixture", g.ExperienceForLevel(115), g.Level); e != nil {
		t.Fatal(e)
	}
	r.Level = 115
	if e = st.MarkTutorialComplete(ctx, r.ID, hash); e != nil {
		t.Fatal(e)
	}
	town := &world.Session{Catalog: &w, Store: st, Role: r, Position: characters.Position{Town: 253, Area: 1, X: 1499, Y: 275}}
	s := Session{Catalog: &q, Gameplay: &g, Starter: &c, Store: st, Role: r, World: town}
	req := func(op, id uint16, n int) []byte {
		b := make([]byte, n)
		binary.LittleEndian.PutUint16(b, op)
		binary.LittleEndian.PutUint16(b[2:], id)
		return b
	}
	finish := func(id uint16) []byte { return append(req(34, id, 4), 255, 255, 1, 0, 255, 255) }
	guide, reward := uint16(catalog.EngravedGuideQuest), uint16(catalog.EngravedRewardQuest)
	s.Role.Fame = 119413
	if _, e = s.Handle(31, req(31, guide, 4)); e == nil {
		t.Fatal("under fame accepted")
	}
	s.Role.Fame = 119414
	if _, e = s.Handle(31, req(31, reward, 4)); e == nil {
		t.Fatal("reward accepted before guide")
	}
	town.Position.Area = 0
	if _, e = s.Handle(31, req(31, guide, 4)); e == nil {
		t.Fatal("wrong area accepted")
	}
	town.Position.Area = 1
	if _, e = s.Handle(31, req(31, guide, 4)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Handle(32, req(32, guide, 4)); e == nil {
		t.Fatal("abandoned locked guide")
	}
	if _, e = s.Handle(34, finish(guide)); e == nil {
		t.Fatal("completed before range")
	}
	town.Position.X = 1500
	if e = s.SettlePosition(); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Handle(34, finish(guide)); e != nil {
		t.Fatal(e)
	}
	states, e := st.Quests(ctx, r.ID, hash)
	if e != nil || !slices.Contains(s.Available(states), uint32(reward)) {
		t.Fatal("reward unavailable after valid guide", e)
	}
	if _, e = s.Handle(31, req(31, reward, 4)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Handle(33, req(33, reward, 16)); e == nil {
		t.Fatal("forged C33 accepted")
	}
	if _, e = s.Handle(34, finish(reward)); e == nil {
		t.Fatal("reward without kill")
	}
	s.InDungeon = true
	for _, wrong := range [][3]uint32{{100004531, 100017791, 109019854}, {100005274, 100017790, 109019854}, {100005274, 100017791, 109019855}} {
		if got, e := s.SettleEngravedKill567(wrong[0], wrong[1], wrong[2]); got || e != nil {
			t.Fatal("wrong owner advanced", wrong, e)
		}
	}
	if got, e := s.SettleEngravedKill567(100005274, 100017791, 109019854); !got || e != nil {
		t.Fatal("exact boss did not advance", e)
	}
	if got, e := s.SettleEngravedKill567(100005274, 100017791, 109019854); got || e != nil {
		t.Fatal("duplicate boss advanced", e)
	}
	if _, e = s.Handle(34, finish(reward)); e == nil {
		t.Fatal("accepted reward in battle")
	}
	s.InDungeon = false
	if _, e = s.Handle(34, finish(reward)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Handle(34, finish(reward)); e != nil {
		t.Fatal(e)
	}
	items, e := st.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, it := range items {
		if it.Template == 10429026 {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("wrong reward count %d", n)
	}
}
