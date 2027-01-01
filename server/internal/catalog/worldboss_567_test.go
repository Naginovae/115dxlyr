package catalog

import (
	"dnflocal/internal/pvf"
	"math"
	"os"
	"testing"
	"time"
)

func TestWorldBoss567Rules(t *testing.T) {
	if _, err := LoadWorldBoss567("other source"); err == nil {
		t.Fatal("accepted wrong source")
	}
	r, err := LoadWorldBoss567(WorldBoss567Source)
	if err != nil {
		t.Fatal(err)
	}
	rot, mode, practice, ok := r.Dungeon(100000755)
	if !ok || mode != 0 || practice || rot.ClearMap != 100008895 || rot.Boss != 109018624 {
		t.Fatal(rot, mode, practice, ok)
	}
	_, mode, practice, ok = r.Dungeon(100000758)
	if !ok || mode != 1 || !practice {
		t.Fatal(mode, practice)
	}
	if r.Fame != 44929 || r.BasisLevel != 145 || r.Fatigue != 0 || r.Score(0, 20_000_000_000) != 20_000 || r.Score(0, math.MaxUint64) != 14_000_000 {
		t.Fatal("incorrect actual rules")
	}
	a := r.ContributionRewards(0, 100_000_000_000)
	if len(a) != 3 || a[0].Count != 7 || a[1].Count != 7 || a[2].Count != 14 || len(r.ContributionRewards(1, math.MaxUint64)) != 0 {
		t.Fatal(a)
	}
	for _, x := range []struct {
		rot, mode, rank, total int
		item                   uint32
	}{
		{1, 0, 1, 1, 10420164}, {2, 0, 1, 40, 10420163}, {3, 0, 1, 500, 10420162}, {1, 1, 1, 1, 10413648}, {2, 1, 11, 60, 10413579}, {3, 0, 141, 199, 0}, {1, 0, 11, 200, 10420165}, {1, 1, 4201, 5999, 0},
	} {
		got, ok := r.RankReward(x.rot, x.mode, x.rank, x.total)
		if got.Item != x.item || ok != (x.item != 0) {
			t.Fatal(x, got, ok)
		}
	}
	now := time.Date(2026, 12, 31, 21, 59, 59, 0, time.UTC)
	if WorldBossDaily(now) != "2026-12-31" || WorldBossDaily(now.Add(time.Second)) != "2027-01-01" {
		t.Fatal("wrong daily reset")
	}
	award, err := WorldBossAwardAt("2026-12-31")
	if err != nil || award.Format("2006-01-02 15:04") != "2027-01-09 06:00" {
		t.Fatal(award, err)
	}
}

func TestWorldBossActualMapAdmission(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires current script cache")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	c, r, err := ImportWorldBossRoute(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Stages) != 12 || r == nil {
		t.Fatal(c)
	}
	for _, st := range c.Stages {
		if len(st.Mazes) == 0 {
			t.Fatal(st.DungeonID)
		}
	}
}

func TestWorldBossActualPrizeBoxes(t *testing.T) {
	r, e := LoadWorldBoss567(WorldBoss567Source)
	if e != nil {
		t.Fatal(e)
	}
	for id, groups := range r.Boxes {
		draw := make(orderRolls, len(groups))
		out, e := r.RollPrizeBox(id, &draw)
		if e != nil || len(out) != len(groups) {
			t.Fatal(id, out, e)
		}
		for _, v := range out {
			if _, ok := r.BoxItems[v.Item]; !ok {
				t.Fatal(v)
			}
		}
	}
	out, e := r.RollPrizeBox(10420164, &orderRolls{0, 0, 0, 0})
	if e != nil || len(out) != 4 || out[3] != (WorldBossReward{10413563, 300}) {
		t.Fatal(out, e)
	}
	out, e = r.RollPrizeBox(10420161, &orderRolls{0, 0, 0})
	if e != nil || len(out) != 3 || out[0] != (WorldBossReward{10407640, 115}) || out[2] != (WorldBossReward{10413563, 100}) {
		t.Fatal(out, e)
	}
}
