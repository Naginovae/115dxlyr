package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestLegacy83_95ExistingGuideChain567(t *testing.T) {
	root := os.Getenv("DNF_TEST_LEGACY83_95_INSTALL")
	if root == "" {
		t.Skip("actual installed catalog required")
	}
	dir := filepath.Join(root, "server", "catalogs", "cn-permanent")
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
	starter, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), hash)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	st, e := characters.Open(filepath.Join(t.TempDir(), "quest.sqlite"))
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
	r, e := st.Create(ctx, "Guide", 0, opt)
	if e != nil {
		t.Fatal(e)
	}
	if _, _, e = st.AddExperience(ctx, r.ID, "fixture", g.ExperienceForLevel(115), g.Level); e != nil {
		t.Fatal(e)
	}
	r.Level = 115
	r.Fame = 21727
	if e = st.MarkTutorialComplete(ctx, r.ID, hash); e != nil {
		t.Fatal(e)
	}
	if e = st.AcceptQuest(ctx, r.ID, 21237, hash, 0); e != nil {
		t.Fatal(e)
	}
	if _, e = st.FinishQuest(ctx, r.ID, 21237, hash, catalog.QuestReward{}, g.Level); e != nil {
		t.Fatal(e)
	}
	town := &world.Session{Catalog: &w, Store: st, Role: r, Position: characters.Position{Town: 168, Area: 4, X: 1041, Y: 250}}
	s := Session{EarlyStory567: true, Catalog: &q, Gameplay: &g, Starter: &starter, Store: st, Role: r, World: town}
	req := func(op, id uint16, n int) []byte {
		b := make([]byte, n)
		binary.LittleEndian.PutUint16(b, op)
		binary.LittleEndian.PutUint16(b[2:], id)
		return b
	}
	finish := func(id uint16) []byte { return append(req(34, id, 4), 255, 255, 1, 0, 255, 255) }
	if !s.HasNPC(100001872) {
		t.Fatal("actual first NPC missing")
	}
	if _, e = s.Handle(31, req(31, 22599, 4)); e != nil {
		t.Fatal(e)
	}
	town.Position.Area = 3
	if _, e = s.Handle(33, req(33, 22599, 16)); e == nil {
		t.Fatal("wrong map progress")
	}
	town.Position.Area = 4
	if _, e = s.Handle(34, finish(22599)); e != nil {
		t.Fatal(e)
	}
	town.Transient = true
	town.Position = characters.Position{Town: 199, Area: 1, X: 807, Y: 260}
	if !s.HasNPC(100002118) {
		t.Fatal("actual second NPC missing")
	}
	if _, e = s.Handle(31, req(31, 22600, 4)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Handle(34, finish(22600)); e != nil {
		t.Fatal(e)
	}
	qs, e := st.Quests(ctx, r.ID, hash)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, q := range qs {
		if (q.ID == 22599 || q.ID == 22600) && q.Status == "completed" {
			n++
		}
	}
	if n != 2 {
		t.Fatal("source chain not both complete")
	}
}
