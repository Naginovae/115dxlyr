package characters

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
)

func TestDestiny3GrowthPersistence(t *testing.T) {
	s, role, alt, r := destiny3SettlementStore(t)
	ctx := t.Context()
	// Wednesday 23:59 UTC is Thursday after the reset. Exercise both sides.
	at := time.Date(2026, 12, 30, 21, 59, 59, 0, time.UTC)
	source := strings.Repeat("d", 64)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.OpenQuests(ctx))
	must(s.EnableDestiny3Quests(destiny3QuestCatalog(source)))
	// Simulate a legacy cumulative receipt plus two valid III receipts.
	// Only the latter may grant scripted equipment on first profile sync.
	_, err := s.SettleDestiny3(ctx, role, "old", 1, 20, at, r)
	must(err)
	for i, id := range []int64{role, alt} {
		_, err = s.SettleDestiny3Stage(ctx, id, fmt.Sprintf("run%d", i), 1, 600, at, r, source)
		must(err)
	}
	r.Relics = map[uint32]uint32{}
	for i := uint32(0); i < 24; i++ {
		r.Relics[490042923+i] = 400311069 + i
	}
	for i := range r.Blessing {
		r.Blessing[i] = catalog.Destiny3Blessing{MaxRank: 5, Cost: 1000}
	}
	profile := func(id int64, change *Destiny3Change) Destiny3Profile {
		t.Helper()
		p, err := s.Destiny3Profile(ctx, id, at, r, source, change)
		must(err)
		return p
	}
	p := profile(alt, nil)
	if p.Total != 1220 || p.Weekly != 1220 || p.Owned[0] == 0 || p.Owned[1] == 0 || p.Owned[2] != 0 {
		t.Fatal("invalid backfill", p)
	}
	effect := r.Relics[p.Owned[0]]
	p = profile(role, &Destiny3Change{Slot: 2, Effect: effect})
	p = profile(role, &Destiny3Change{Ranks: &[8]uint32{1}})
	if p.Equipped[2] != effect || p.Bless[0] != 1 || p != profile(alt, nil) {
		t.Fatal("failed to persist account build", p)
	}
	for _, bad := range []Destiny3Change{
		{Slot: 3, Effect: effect}, {Slot: 1, Effect: effect}, {Slot: 2, Effect: p.Owned[0]},
		{Ranks: &[8]uint32{1, 1}}, {Ranks: &[8]uint32{6}}, {Ranks: &[8]uint32{0xffffffff}},
	} {
		if _, err = s.Destiny3Profile(ctx, role, at, r, source, &bad); err == nil || profile(role, nil) != p {
			t.Fatal("bad change applied", bad, err)
		}
	}
	if _, err = s.Destiny3Profile(ctx, role, at, r, "wrong", nil); err == nil {
		t.Fatal("wrong III source accepted")
	}
	p = profile(alt, &Destiny3Change{Ranks: &[8]uint32{}})
	p = profile(alt, &Destiny3Change{Slot: 2})
	if p.Total != 1220 || p.Bless != [8]uint32{} || p.Equipped != [3]uint32{} {
		t.Fatal("invalid reset", p)
	}
	// Equipment, energy and mail must roll back together on a failed drop.
	_, err = s.db.Exec(`CREATE TRIGGER fail_relic BEFORE INSERT ON destiny3_relics BEGIN SELECT RAISE(IGNORE); END`)
	must(err)
	if _, err = s.SettleDestiny3Stage(ctx, role, "run0", 2, 1100, at, r, source); err == nil || profile(role, nil) != p {
		t.Fatal("partial boss payment", err)
	}
	_, err = s.db.Exec(`DROP TRIGGER fail_relic`)
	must(err)
	out, err := s.SettleDestiny3Stage(ctx, role, "run0", 2, 1100, at, r, source)
	must(err)
	if out.Points != 500 || !out.Paid[1] {
		t.Fatal("failed to retry", out)
	}
	p = profile(alt, nil)
	if p.Total != 1720 || p.Weekly != 1720 || p.Owned[2] == 0 || p.Owned[3] != 0 {
		t.Fatal("wrong retry credit", p)
	}
	at = at.Add(time.Second)
	if fresh := profile(role, nil); fresh.Weekly != 0 || fresh.Total != p.Total || fresh.Owned != p.Owned {
		t.Fatal("weekly reset damaged profile", fresh)
	}
	for i := 0; i < 6; i++ {
		out, err = s.SettleDestiny3Stage(ctx, role, fmt.Sprintf("week%d", i), 1, 10060, at, r, source)
		must(err)
		fresh := profile(alt, nil)
		if fresh.Total != min(1720+uint32(i+1)*10000, r.MaxAngel) || out.Points > 10000 || fresh.Weekly != out.Points {
			t.Fatal(i, fresh, out)
		}
		at = at.AddDate(0, 0, 7)
	}
}
