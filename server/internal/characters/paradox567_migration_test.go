package characters

import (
	"dnflocal/internal/catalog"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParadox567MigratedMercenary(t *testing.T) {
	p := os.Getenv("DNF_TEST_PARADOX_DB")
	if p == "" {
		t.Skip("requires isolated original copy")
	}
	raw, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	isolated := filepath.Join(t.TempDir(), "original.sqlite")
	if e = os.WriteFile(isolated, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(isolated)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	var role int64
	if e = s.db.QueryRow("SELECT id FROM characters WHERE account='local-stage1' AND level=115 ORDER BY id LIMIT 1").Scan(&role); e != nil {
		t.Fatal(e)
	}
	cat, e := catalog.LoadParadox567(catalog.ParadoxSource567)
	if e != nil {
		t.Fatal(e)
	}
	b, e := s.ParadoxBoard567(ctx, role, cat, nil, time.Now(), nil)
	if e != nil {
		t.Fatal(e)
	}
	var n, bad int
	var sum uint64
	if e = s.db.QueryRow("SELECT count(*) FROM paradox_mercenary_peak_567").Scan(&n); e != nil || n != 71 {
		t.Fatal(n, e)
	}
	if e = s.db.QueryRow("SELECT count(*) FROM paradox_mercenary_peak_567 p LEFT JOIN legacy_cn110_mercenary_power_peak l ON l.character_id=p.character_id AND l.peak_points=p.points WHERE l.character_id IS NULL").Scan(&bad); e != nil || bad != 0 {
		t.Fatal(bad, e)
	}
	for _, x := range b.Peaks {
		sum += uint64(x.Points)
	}
	if len(b.Peaks) != 20 || sum != 52040 || b.Level != 11 {
		t.Fatal(sum, b.Level, len(b.Peaks))
	}
}
