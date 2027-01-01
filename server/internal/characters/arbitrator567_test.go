package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"testing"
)

func TestArbitrator567ChargeCommitReplay(t *testing.T) {
	p := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if p == "" {
		t.Skip("actual cache needed")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportArbitrator567(a)
	if e != nil {
		t.Fatal(e)
	}
	s, id := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`INSERT INTO quests VALUES(?,21237,?,'completed',0)`, id, catalog.Arbitrator567Source); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`INSERT INTO stackable_items VALUES(?,121,10345004,150)`, id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ArbitratorProgress567(ctx, id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`INSERT INTO arbitrator_progress567 VALUES(?,100,999999,0)`, id); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2000; i++ {
		x, e := arbRoll567(r, ArbitratorProgress567{Gauge: 100})
		if e != nil {
			t.Fatal(e)
		}
		if len(x.Rewards) == 0 || !x.Rewards[0].Equipment || binary.LittleEndian.Uint32(x.Rewards[0].State[2:]) != x.Rewards[0].Template {
			t.Fatal("invalid source reward")
		}
	}
	x, e := s.BeginArbitrator567(ctx, id, "a", 0, 0, r)
	if e != nil {
		t.Fatal(e)
	}
	if x.Receipt.Spent != 12 || x.Receipt.Items[0].Quantity != 78 {
		t.Fatalf("charge %+v", x.Receipt)
	}
	y, e := s.BeginArbitrator567(ctx, id, "a", 0, 0, r)
	if e != nil || y.Receipt.Charged {
		t.Fatalf("replay %+v %v", y, e)
	}
	if _, e = s.BeginArbitrator567(ctx, id, "b", 0, 0, r); e == nil {
		t.Fatal("parallel admitted")
	}
	if len(x.Rewards) == 0 {
		t.Fatal("pity lost")
	}
	z, e := s.FinishArbitrator567(ctx, id, "a")
	if e != nil || z.After.Safety != 1000000 {
		t.Fatalf("finish %+v %v", z, e)
	}
	if _, e = s.FinishArbitrator567(ctx, id, "a"); e != nil {
		t.Fatal(e)
	}
	item, e := s.CollectArbitrator567(ctx, id, "a", 8192)
	if e != nil || item.Template != x.Rewards[0].Template || len(item.State) != 212 {
		t.Fatalf("claim %+v %v", item, e)
	}
	if _, e = s.CollectArbitrator567(ctx, id, "a", 8192); e == nil {
		t.Fatal("duplicate claim")
	}
	if _, e = s.RecoverArbitrator567(ctx, id); e != nil {
		t.Fatal(e)
	}
}
