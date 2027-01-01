package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
)

func TestAdventureBookActual567(t *testing.T) {
	source := os.Getenv("DNF_TEST_BOOK_ROLES")
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if source == "" || cache == "" {
		t.Skip("actual PVF and save snapshot")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportAdventureBooks567(a)
	if e != nil {
		t.Fatal(e)
	}
	if !rules.Consume || len(rules.Books[0].Groups)+len(rules.Books[1].Groups) != 115 {
		t.Fatal("incomplete real book catalog")
	}
	id, ok := rules.Books[1].Resolve(100261068)
	if !ok || id != 100261068 {
		t.Fatal("captured source invalid")
	}
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	lookup := eq.Item
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "roles.sqlite")
	if e = os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	var count int
	if e = s.db.QueryRow("SELECT count(*) FROM items WHERE character_id=1 AND space=0 AND slot=30 AND template=100261068").Scan(&count); e != nil || count != 1 {
		t.Fatal("missing captured source", e, count)
	}
	before, e := s.AdventureBooks567(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	if len(before[1].Items) != 0 || len(before[1].Groups) != 0 {
		t.Fatal("expected initial book snapshot", before)
	}
	if _, e = s.RegisterAdventureBook567(ctx, 1, 1, 30, "wrong-book", "test-source", nil, lookup); e == nil {
		t.Fatal("no rule allowed")
	}
	item, e := s.RegisterAdventureBook567(ctx, 1, 1, 30, "native2139", "test-source", rules, lookup)
	if e != nil || item != 100261068 {
		t.Fatal("actual captured registration", item, e)
	}
	after, e := s.AdventureBooks567(ctx, 1)
	if e != nil || len(after[1].Items) != 1 || after[1].Items[0] != 100261068 || len(after[1].Groups) != 1 || after[1].Groups[0] != 0 {
		t.Fatal("group0 state", after, e)
	}
	other, e := s.AdventureBooks567(ctx, 3)
	if e != nil || len(other[1].Items) != 1 || other[1].Items[0] != item {
		t.Fatal("account book not shared", other, e)
	}
	if item, e = s.RegisterAdventureBook567(ctx, 1, 1, 30, "native2139", "test-source", rules, lookup); e != nil || item != 100261068 {
		t.Fatal("replay", item, e)
	}
	if _, e = s.RegisterAdventureBook567(ctx, 1, 1, 30, "different-request", "test-source", rules, lookup); e == nil {
		t.Fatal("empty source accepted")
	}
	if e = s.db.QueryRow("SELECT count(*) FROM items WHERE character_id=1 AND space=0 AND slot=30").Scan(&count); e != nil || count != 0 {
		t.Fatal("source not consumed once", count, e)
	}
	var rows int
	if e = s.db.QueryRow("SELECT count(*) FROM characters").Scan(&rows); e != nil || rows != 71 {
		t.Fatal("role count changed", rows, e)
	}
}
func TestAdventureBookStarShardActual567(t *testing.T) {
	source := os.Getenv("DNF_TEST_BOOK_ROLES")
	if source == "" {
		t.Skip("actual snapshot")
	}
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "roles.sqlite")
	if e = os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	counts, e := s.StarShardCounts567(context.Background(), 1)
	if e != nil {
		t.Fatal(e)
	}
	if counts[7] != 28 || counts[10] != 28 {
		t.Fatal("actual shard balance", counts)
	}
}
