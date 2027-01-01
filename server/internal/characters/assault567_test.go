package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestAssaultActualOptions567(t *testing.T) {
	path := os.Getenv("DNF_TEST_ASSAULT_567")
	if path == "" {
		t.Skip("actual current source needed")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	p, e := catalog.LoadAssaultPlan567(a)
	if e != nil {
		t.Fatal(e)
	}
	if p.World != 49 || p.Town != 54 || p.Area != 2 || p.GateLevel != 83 || len(p.Missions) != 11 || len(p.Days) != 7 {
		t.Fatal(p)
	}
	for d := byte(0); d < 7; d++ {
		if n := len(p.Available(d, 7300, 0, 0, 95)); n != 5 {
			t.Fatal(d, n)
		}
		if n := len(p.Available(d, 7327, 2, 0, 95)); n != 0 {
			t.Fatal("early hidden")
		}
		x := p.Available(d, 7327, 3, 0, 95)
		if len(x) != 1 || x[0].Dungeon != p.Days[d].Hidden {
			t.Fatal(x)
		}
		if n := len(p.Available(d, 7327, 3, 1, 95)); n != 0 {
			t.Fatal("hidden cap")
		}
	}
	ctx, s, x, y, _ := guildFixture(t)
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET level=95 WHERE id IN(?,?)", x.ID, y.ID); e != nil {
		t.Fatal(e)
	}
	at := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	pos := Position{Town: 54, Area: 2}
	if _, e = s.ChooseAssault567(ctx, x.ID, p, "source", pos, at, 7300, "bad"); e == nil {
		t.Fatal("tutorial gate bypass")
	}
	if e = s.MarkTutorialComplete(ctx, x.ID, "source"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChooseAssault567(ctx, x.ID, p, "source", pos, at, 7300, "bad"); e == nil {
		t.Fatal("quest bypass")
	}
	if _, e = s.db.Exec("INSERT INTO quests VALUES(?,6119,'source','completed',0)", x.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.ChooseAssault567(ctx, x.ID, p, "source", Position{Town: 54, Area: 1}, at, 7300, "bad"); e == nil {
		t.Fatal("wrong gate accepted")
	}
	if _, e = s.ChooseAssault567(ctx, x.ID, p, "source", pos, at, 7327, "bad"); e == nil {
		t.Fatal("hidden bypass")
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,121,10161610,50)", x.ID); e != nil {
		t.Fatal(e)
	}
	res, e := s.ChooseAssault567(ctx, x.ID, p, "source", pos, at, 7300, "choose")
	if e != nil || res.Mission.Root != 7300 || res.Mission.Ticket != 10161610 || res.Mission.Cost != 10 || res.Mission.Fatigue != 10 {
		t.Fatal(res, e)
	}
	again, e := s.ChooseAssault567(ctx, x.ID, p, "source", pos, at, 7300, "choose")
	if e != nil || !again.Replay || again.Mission != res.Mission {
		t.Fatal(again, e)
	}
	if _, e = s.ChooseAssault567(ctx, y.ID, p, "source", pos, at, 7300, "choose"); e == nil {
		t.Fatal("foreign character")
	}
	var qty int
	if e = s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND template=10161610", x.ID).Scan(&qty); e != nil || qty != 50 {
		t.Fatal("selection charged", qty, e)
	}
}
