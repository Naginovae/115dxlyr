package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestDecorationSkin567Actual(t *testing.T) {
	path := os.Getenv("DECORATION_SKIN_PVF")
	backup := os.Getenv("DECORATION_SKIN_BACKUP")
	if path == "" || backup == "" {
		t.Skip("actual PVF and isolated live-save backup")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := catalog.NewPVFDecorationSkinCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	if c.Defaults[7] != 70000 || c.Defaults[8] != 200000 {
		t.Fatal(c.Defaults)
	}
	for _, id := range []uint32{70000, 70008, 200000, 200013, 460000000} {
		if _, ok := c.Family(id); !ok {
			t.Fatal(id)
		}
	}
	raw, e := os.ReadFile(backup)
	if e != nil {
		t.Fatal(e)
	}
	copyPath := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(copyPath, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	ctx := t.Context()
	for _, x := range []struct {
		cat      byte
		selected uint32
		n        int
	}{{7, 70000, 9}, {8, 200012, 15}} {
		state, e := s.DecorationSkins567(ctx, 1, x.cat, c)
		if e != nil || state.Selected != x.selected || len(state.Account)+len(state.Character) != x.n {
			t.Fatal(x, state, e)
		}
		other, e := s.DecorationSkins567(ctx, 2, x.cat, c)
		if e != nil || other.Selected != c.Defaults[x.cat] || len(other.Account)+len(other.Character) != x.n {
			t.Fatal("same account ownership", x, other, e)
		}
	}
	if _, e = s.SelectDecorationSkin567(ctx, 1, 7, 200012, c); e == nil {
		t.Fatal("cross-family accepted")
	}
	if _, e = s.SelectDecorationSkin567(ctx, 1, 8, 200001, c); e != nil {
		t.Fatal(e)
	}
	s.Close()
	s, e = Open(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	state, e := s.DecorationSkins567(ctx, 1, 8, c)
	if e != nil || state.Selected != 200001 {
		t.Fatal(state, e)
	}
	other, e := s.DecorationSkins567(ctx, 2, 8, c)
	if e != nil || other.Selected != 200000 {
		t.Fatal(other, e)
	}
	// Register in clean accounts using actual PVF ticket, not universal unlocks.
	z, e := s.Create(ctx, "DecorSkinTest", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, "UPDATE characters SET account='decor-test-account',level=115 WHERE id=?", z.ID); e != nil {
		t.Fatal(e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	// Atomic transaction uses an actual PVF sourced category/id callback; the
	// separate catalog test verifies item metadata eligibility.
	it, e := s.GrantBagItem(ctx, z.ID, "decoration-test", 10349196, 2, 99, "[waste]")
	if e != nil {
		t.Fatal(e)
	}
	check := func(id uint32, level byte, n uint32, b []byte) (catalog.DecorationSkinRegistration567, error) {
		script, e := tickets.StackableScript(id)
		if e != nil {
			return catalog.DecorationSkinRegistration567{}, e
		}
		return c.CheckRegistration(tickets, script, int(level), "[swordman]", n, b, time.Now())
	}
	rec, e := s.RegisterDecorationSkin567(ctx, z.ID, c, it.Slot, "decor-1", []byte{1}, check)
	if e != nil || rec.Item.Quantity != 1 {
		t.Fatal(rec, e)
	}
	rec, e = s.RegisterDecorationSkin567(ctx, z.ID, c, it.Slot, "decor-1", []byte{1}, check)
	if e != nil || !rec.Replayed || rec.Item.Quantity != 1 {
		t.Fatal(rec, e)
	}
	if _, e = s.RegisterDecorationSkin567(ctx, z.ID, c, it.Slot, "decor-2", []byte{2}, check); e != ErrDecorationSkinOwned567 {
		t.Fatal(e)
	}
	state, e = s.DecorationSkins567(ctx, z.ID, 7, c)
	if e != nil || !slices.Equal(state.Account, []uint32{70001}) {
		t.Fatal(state, e)
	}
}
