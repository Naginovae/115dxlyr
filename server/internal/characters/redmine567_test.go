package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

func TestRedMine567Durable(t *testing.T) {
	p, d := os.Getenv("DNF_TEST_CONQUEST_CACHE"), os.Getenv("DNF_TEST_RED_MINE_SOURCE")
	if p == "" || d == "" {
		t.Skip("exact local source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportRedMine567(a, d)
	if e != nil {
		t.Fatal(e)
	}
	s, owner := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if e = s.OpenMail(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.openMailAssets(ctx); e != nil {
		t.Fatal(e)
	}
	var team [4]RedMineTeamMember567
	team[0] = RedMineTeamMember567{owner, 80000}
	for i := 1; i < 4; i++ {
		x, e := s.Create(ctx, fmt.Sprintf("Mine%d", i), 0, make([]byte, 10))
		if e != nil {
			t.Fatal(e)
		}
		team[i] = RedMineTeamMember567{x.ID, 80000}
	}
	if _, e = s.db.Exec("UPDATE characters SET level=115,awakening=3"); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 31, 8, 0, 0, 0, time.FixedZone("CN", 8*3600))
	bad := team
	bad[3] = bad[2]
	if _, e = s.RedMineForm567(ctx, owner, 2, bad, r, now); e == nil {
		t.Fatal("duplicate allowed")
	}
	if _, e = s.RedMineForm567(ctx, owner, 2, team, r, now); e != nil {
		t.Fatal(e)
	}
	if _, e = s.RedMineForm567(ctx, owner, 0, team, r, now); e == nil {
		t.Fatal("cross tier reuse")
	}
	if _, e = s.RedMineClaim567(ctx, owner, []uint32{0}, r, now); e == nil {
		t.Fatal("unearned claim")
	}
	_, preset := catalog.RedMineWeek567(now)
	for stage := uint32(0); stage < 4; stage++ {
		key := fmt.Sprint(stage)
		st, e := s.RedMineStart567(ctx, owner, 2, key, r, now)
		if e != nil {
			t.Fatal(e)
		}
		if st.Tiers[2].Stage != stage {
			t.Fatal("wrong stage")
		}
		route := r.Presets[preset][2][stage]
		d := r.Dungeons[route.Dungeon]
		if _, e = s.RedMineBossDeath567(ctx, owner, 2, key, stage, d.ID, d.ClearMap, 9999, 0, r, now); e == nil {
			t.Fatal("fake death")
		}
		n := 0
		for _, room := range d.Rooms {
			if room.ID != d.ClearMap {
				continue
			}
			for _, m := range room.Monsters {
				if !slices.Contains(room.BossFocusRows, m.Row) {
					continue
				}
				n++
				st, e = s.RedMineBossDeath567(ctx, owner, 2, key, stage, d.ID, room.ID, m.Row, m.Template, r, now.Add(time.Second))
				if e != nil {
					t.Fatal(e)
				}
			}
		}
		if n == 0 || st.Tiers[2].Stage != stage+1 || len(st.Pouches) != int(stage+1) || st.Pouches[stage].Bag != route.Bag {
			t.Fatalf("source stage no clear: %+v", st)
		}
		if _, e = s.RedMineBossDeath567(ctx, owner, 2, key, stage, d.ID, d.ClearMap, 0, 0, r, now); e == nil {
			t.Fatal("old scene replay accepted")
		}
		now = now.Add(2 * time.Second)
	}
	st, e := s.RedMineClaim567(ctx, owner, []uint32{0, 3}, r, now)
	if e != nil || st.Claims != 2 || st.BindRemain != 5 {
		t.Fatal(st, e)
	}
	if _, e = s.RedMineClaim567(ctx, owner, []uint32{0}, r, now); e == nil {
		t.Fatal("duplicate claim")
	}
	var mails int
	if e = s.db.QueryRow("SELECT count(*) FROM mail_text_v106 WHERE request_key LIKE 'redmine567:%'").Scan(&mails); e != nil || mails != 2 {
		t.Fatal(mails, e)
	}
	if st, e = s.RedMineWeek567(ctx, team[1].ID, now); e != nil || st.Claims != 2 {
		t.Fatal("same account persistence", st, e)
	}
	if st, e = s.RedMineWeek567(ctx, owner, now.AddDate(0, 0, 7)); e != nil || st.Claims != 0 || len(st.Pouches) != 0 {
		t.Fatal("week reset", st, e)
	}
}
