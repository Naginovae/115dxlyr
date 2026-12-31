package gamewire

import (
	"encoding/binary"
	"os"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func judgmentRoster() RaidRoster {
	r := raidRoster214()
	r.Request.Options = [6]byte{0, 0, 0, 7, 4, 0}
	r.Request.Filter = 150
	r.Party = 3
	return r
}

func TestMichaelaJudgmentStart(t *testing.T) {
	for _, prefix := range []byte{0xa0, 0x80} {
		raw := make([]byte, 16)
		raw[0], raw[2], raw[6] = prefix, 1, 1
		if req, err := DecodeMichaelaStart(raw); err != nil || req.Action != 1 || req.NativeMode != 1 {
			t.Fatal(req, err)
		}
	}
	r := judgmentRoster()
	out, err := MichaelaJudgmentStartPackets(r)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, out, 578, 578, 578, 574, 766, 2948, 581, 658, 2089, 9)
	if out[1].Body[37] != 4 || out[1].Body[65] != r.Party || out[5].Body[12] != 0 {
		t.Fatal("judgment selector, party or stock changed")
	}
	r.Request.Options[4] = 1
	if p, err := MichaelaJudgmentStartPackets(r); err == nil || p != nil {
		t.Fatal("started hard as judgment")
	}
}

func TestJudgmentBoardAndTravel(t *testing.T) {
	const home = uint32(100005122)
	const boss = uint32(100005144)
	const name = "1P_APOSTLE_MICHAELA"
	j := &catalog.MichaelaJudgment{
		Home: home, Dungeons: map[uint32]catalog.Dungeon{home: {ID: home}, boss: {ID: boss}},
		Locations:    map[uint32]catalog.MichaelaJudgmentLocation{1: {}, 2: {Phases: []uint32{1}}},
		Objects:      map[string]catalog.MichaelaJudgmentObject{name: {ID: 601, Dungeon: boss, HP: 10000, Face: 24, Locks: []uint32{1000, 5000}, StateSymbol: 801}},
		SymbolIDs:    map[string]uint32{"[PHASE]": 102, "[UI PHASE]": 105, "[SUMMON PRESET INDEX]": 977},
		PhasePresets: [3]uint32{10, 20, 30}, BuffLimits: map[string]uint32{"chains_of_precepts": 3},
	}
	b := JudgmentBoard{Catalog: j, Phase: 1, Symbols: map[uint32]uint32{852: 1}, Layout: []catalog.MichaelaJudgmentPlacement{
		{Name: name, Location: 2, ObjectID: 601, Dungeon: boss, Phase: 1, Preset: 10, HP: 10000, LockedHP: 5000},
	}}
	r := judgmentRoster()
	now := time.Unix(1800000000, 0)
	world, err := b.WorldPackets(r, now)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, world, 570, 572, 571, 574, 578, 578, 578, 584, 570, 583, 2944, 2945, 2946, 2947, 2948, 2781)
	u32 := binary.LittleEndian.Uint32
	if world[1].Body[1] != 2 || u32(world[1].Body[7:]) != boss || u32(world[7].Body[1:]) != 9999 || u32(world[9].Body[8:]) != 1800009999 ||
		u32(world[10].Body[33:]) != 1 || u32(world[11].Body[12:]) != 601 || u32(world[11].Body[20:]) != 24 ||
		u32(world[12].Body[8:]) != 25000 || world[12].Body[88] != 1 || world[14].Body[12] != 3 || u32(world[15].Body[8:]) != 1 {
		t.Fatal("incorrect judgment opening")
	}
	r.State, r.Phase = 2, 0
	scene := michaelaTravelScene(r.Actor, boss)
	p, err := b.TravelPackets(r, home, boss, 2, scene, 13*time.Second, false)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaTravel(t, p, 2781, 571, 23, 26, 27, 3, 28, 29, 3, 571, 2785, 578, 578)
	if u32(p[11].Body[12:]) != 601 || u32(p[11].Body[20:]) != 3 || u32(p[11].Body[4:]) != 13 {
		t.Fatal("wrong engagement")
	}
	if _, err := b.TravelPackets(r, home, 100005134, 2, michaelaTravelScene(r.Actor, 100005134), 0, false); err == nil {
		t.Fatal("entered normal node")
	}
	if _, err := b.TravelPackets(r, home, boss, 2, michaelaTravelScene(r.Actor+1, boss), 0, false); err == nil {
		t.Fatal("accepted another actor")
	}
	p, err = b.RetreatPackets(r, boss, 2, nil, nil, time.Minute)
	if err != nil || len(p) != 6 || p[0].ID != 72 || p[1].Body[5] != 3 || p[2].Body[5] != 0 || p[3].ID != 2781 || u32(p[3].Body[8:]) != 1 {
		t.Fatal("retreat", err)
	}
	p, err = b.TravelPackets(r, 0, boss, 2, scene, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaTravel(t, p, 2781, 23, 26, 27, 3, 28, 29, 3, 571, 2785, 578, 578)
	p, err = b.TravelPackets(r, boss, home, 2, michaelaTravelScene(r.Actor, home), 0, false)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaTravel(t, p, 23, 26, 27, 3, 28, 29, 3, 571, 571, 2781, 578, 578)
	p, err = b.ClearPackets(r, 2)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, p, 2949, 2947, 2944, 2945, 2946, 570)
	if len(p[0].Body) != 16 || u32(p[0].Body) != 1 || u32(p[0].Body[4:]) != 601 || u32(p[0].Body[8:]) != 2 || u32(p[0].Body[12:]) != 3 || p[2].Body[28] != 1 || u32(p[3].Body[8:]) != 1 || u32(p[5].Body[5:]) != 2 {
		t.Fatal("incorrect object removal")
	}
	b.Cleared = map[uint32]bool{601: true}
	if p, err = b.RefreshPackets(r); err != nil || u32(p[2].Body) != 0 || p[1].Body[53] != 1 {
		t.Fatal("cleared object still active", err)
	}
	if _, err := b.TravelPackets(r, home, boss, 2, scene, 0, false); err == nil {
		t.Fatal("re-entered cleared node")
	}
	b.Cleared = nil
	b.Layout[0].Locked = true
	if _, err := b.TravelPackets(r, home, boss, 2, scene, 0, false); err == nil {
		t.Fatal("entered locked node")
	}
	b.Layout = append(b.Layout, b.Layout[0])
	if _, err := b.RefreshPackets(r); err == nil {
		t.Fatal("duplicate object")
	}
}

type judgmentRoll struct{}

func (judgmentRoll) NextInt(n int64) (int64, error) { return n / 2, nil }

func TestJudgmentWorldFrom565Cache(t *testing.T) {
	filename := os.Getenv("DNF_TEST_JUDGMENT_CACHE")
	if filename == "" {
		t.Skip("requires 56.5.15 judgment scripts")
	}
	a, err := pvf.OpenInspectionCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	j, err := catalog.ImportMichaelaJudgment(a)
	if err != nil {
		t.Fatal(err)
	}
	layout, err := j.Layout(judgmentRoll{})
	if err != nil {
		t.Fatal(err)
	}
	r := judgmentRoster()
	b := JudgmentBoard{Catalog: j, Layout: layout, Phase: 1}
	out, err := b.WorldPackets(r, time.Unix(1800000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	u32 := binary.LittleEndian.Uint32
	if out[1].Body[1] != 22 || u32(out[10].Body) != 31 || u32(out[11].Body) != 15 || u32(out[12].Body) != 15 || out[12].Body[4+14*94+93] != 1 {
		t.Fatal("missing scripts, locations or locked inner")
	}
	for i := 0; i < 22; i++ {
		d := u32(out[1].Body[2+5*i:])
		if _, ok := j.Dungeons[d]; !ok {
			t.Fatal("foreign dungeon", d)
		}
	}
	r.State, r.Phase = 2, 0
	for _, p := range layout {
		b.Phase = p.Phase
		_, err = b.TravelPackets(r, j.Home, p.Dungeon, p.Location, michaelaTravelScene(r.Actor, p.Dungeon), 0, false)
		if (err != nil) != p.Locked {
			t.Fatal(p.Name, err)
		}
	}
	b.Phase = 3
	from, to := j.Objects["2P_TRUTH_PIERCER"].Dungeon, j.Objects["5P_LAST_SHOW"].Dungeon
	out, err = b.NextPackets(r, from, 2, 300, michaelaTravelScene(r.Actor, to), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, out, 2781, 571, 23, 26, 27, 3, 28, 29, 3, 571, 2785, 578, 578)
	if u32(out[0].Body[4:]) != 2 || u32(out[0].Body[8:]) != 300 || slices.ContainsFunc(out, func(p RaidPacket) bool { return p.ID == 28 && u32(p.Body) != to }) {
		t.Fatal("unexpected home map during closing")
	}

	instance, err := j.NewInstance(judgmentRoll{})
	if err != nil {
		t.Fatal(err)
	}
	view := func(v *catalog.MichaelaJudgmentInstance) JudgmentBoard {
		return JudgmentBoard{v.Rules, v.Nodes, v.Phase, v.Symbols, v.Cleared}
	}
	after, err := instance.Advance(195 * time.Second)
	if err != nil {
		t.Fatal(err)
	}
	out, err = view(after).RefreshPackets(r, view(instance))
	if err != nil {
		t.Fatal(err)
	}
	checkMichaelaOrder(t, out, 2945, 570, 2944, 2945, 2946, 2947)
	if u32(out[0].Body) != 1 || u32(out[0].Body[8:]) != 1 || u32(out[3].Body[12:]) != 999 || out[4].Body[88] != 0xff ||
		u32(out[3].Body[4:]) != 16 || u32(out[2].Body[8+2*25:]) != 16 {
		t.Fatal("centre was not safely replaced")
	}
	// Clearing the inner encounter transfers half of the centre HP.
	// Only 601 has a local [HP LOCK] array. The 999 dummy shares the HP
	// but must never refer to the former object's local lock index.
	for _, start := range []*catalog.MichaelaJudgmentInstance{instance, after} {
		ang := slices.IndexFunc(start.Nodes, func(p catalog.MichaelaJudgmentPlacement) bool { return j.Objects[p.Name].OpensInner })
		if ang < 0 {
			t.Fatal("missing inner opener")
		}
		angel := start.Nodes[ang]
		unlocked, err := start.Clear(angel.Location, angel.Dungeon)
		if err != nil {
			t.Fatal(err)
		}
		update, err := view(unlocked).RefreshPackets(r, view(start))
		if err != nil {
			t.Fatal(err)
		}
		checkMichaelaOrder(t, update, 570, 2944, 2945, 2946, 2947)
		if u32(update[3].Body) != 14 || update[3].Body[4+13*94+93] != 0 {
			t.Fatal("inner slot did not open")
		}
		inner, ok := unlocked.Target(100)
		if !ok {
			t.Fatal("inner target unavailable")
		}
		if _, err = view(unlocked).TravelPackets(r, j.Home, inner.ID, 100, michaelaTravelScene(r.Actor, inner.ID), time.Minute, false); err != nil {
			t.Fatal(err)
		}
		if _, err = view(unlocked).ClearPackets(r, 100); err != nil {
			t.Fatal(err)
		}
		changed, err := unlocked.Clear(100, inner.ID)
		if err != nil {
			t.Fatal(err)
		}
		update, err = view(changed).RefreshPackets(r, view(unlocked))
		if err != nil {
			t.Fatal(err)
		}
		centre := update[3].Body[4:]
		wantLock := byte(0)
		if start == after {
			wantLock = 0xff
		}
		if u32(centre[4:]) != 25000 || u32(centre[20:]) != 12500 || centre[84] != wantLock {
			t.Fatal("incorrect HP transfer or lock after clearing the inner scene", centre)
		}
	}
	for _, loc := range []uint32{2, 2, 300} {
		target, ok := after.Target(loc)
		if !ok {
			t.Fatal("missing judgment target", loc)
		}
		clear, err := view(after).ClearPackets(r, loc)
		if err != nil || len(clear[0].Body) != 16 {
			t.Fatal("bad judgment clear", loc, err)
		}
		next, err := after.Clear(loc, target.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !next.Finished() {
			update, err := view(next).RefreshPackets(r, view(after))
			if err != nil {
				t.Fatal(err)
			}
			if next.Phase == 2 && (update[0].ID != 2945 || u32(update[0].Body) != 14) {
				t.Fatal("wrong number of retired phase-one instances")
			}
			if next.Phase == 3 && update[0].ID != 570 {
				t.Fatal("removed the cleared object twice")
			}
		}
		after = next
	}
	if !after.CanSettle() {
		t.Fatal("unsettled judgment")
	}
}
