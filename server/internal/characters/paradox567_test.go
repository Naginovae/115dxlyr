package characters

import (
	"dnflocal/internal/catalog"
	"testing"
	"time"
)

func TestParadox567DailyAndDiscovery(t *testing.T) {
	s, r := dungeonEntryStore(t, 156)
	ctx := t.Context()
	other, e := s.Create(ctx, "ParadoxOther", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET level=115 WHERE id IN (?,?)", r, other.ID); e != nil {
		t.Fatal(e)
	}
	cat, e := catalog.LoadParadox567(catalog.ParadoxSource567)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 31, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))
	points := map[int64]uint32{r: 50000}
	b, e := s.ParadoxBoard567(ctx, r, cat, points, now, nil)
	if e != nil || b.Level != 11 || b.Center != 1 || b.Side != 3 || b.Discovery != 5 {
		t.Fatal(b, e)
	}
	q := ParadoxDiscover567{Region: 0, Area: 0, Cell: 0}
	b, e = s.ParadoxBoard567(ctx, other.ID, cat, nil, now, &q)
	if e != nil || b.Discovery != 4 || b.Visible&1 == 0 {
		t.Fatal(b, e)
	}
	b, e = s.ParadoxBoard567(ctx, r, cat, nil, now, &q)
	if e != nil || b.Discovery != 4 || b.Level != 11 {
		t.Fatal("duplicate or peak lost", b, e)
	}
	q.Region = 3
	if _, e = s.ParadoxBoard567(ctx, r, cat, nil, now, &q); e == nil {
		t.Fatal("stale region accepted")
	}
	q.Region = 0
	b, e = s.ParadoxBoard567(ctx, r, cat, nil, now.Add(-time.Minute), nil)
	if e != nil || b.Discovery != 4 {
		t.Fatal("clock rollback", b, e)
	}
	b, e = s.ParadoxBoard567(ctx, r, cat, nil, now.Add(24*time.Hour), nil)
	if e != nil || b.Center != 2 || b.Side != 6 || b.Discovery != 9 {
		t.Fatal("daily refill", b, e)
	}
}
