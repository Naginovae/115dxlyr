package main

import (
	"bytes"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/hex"
	"os"
	"slices"
	"testing"
	"time"
)

func TestApocalypseGateSchedule567(t *testing.T) {
	for _, x := range []struct {
		choice  byte
		elapsed time.Duration
		want    [4]byte
	}{
		{1, 0, [4]byte{3, 1, 2, 0}}, {1, 60 * time.Second, [4]byte{3, 1, 0, 0}}, {1, 120 * time.Second, [4]byte{3, 0, 0, 0}},
		{2, 60*time.Second - time.Millisecond, [4]byte{3, 1, 2, 4}}, {2, 60 * time.Second, [4]byte{3, 1, 2, 0}}, {2, 170 * time.Second, [4]byte{3, 1, 0, 0}}, {2, 270 * time.Second, [4]byte{3, 0, 0, 0}}, {2, 300 * time.Second, [4]byte{}},
	} {
		if got := apocalypseGateBoard567(x.choice, x.elapsed); got != x.want {
			t.Fatal(x, got)
		}
	}
	v := gamewire.LegionState{Content: 107, Choice: 2, Phase: 1}
	apocalypseLatchClosed567(&v, 171*time.Second)
	apocalypseApplyGateBoard567(&v, 0)
	if v.ApocalypseGateOpen != [4]byte{1, 1, 0, 0} {
		t.Fatal("closed shortcuts reopened on retry", v.ApocalypseGateOpen)
	}
	if !slices.Equal(apocalypseFlow567(2, 4), []int32{5}) || apocalypseFlow567(1, 4) != nil {
		t.Fatal("master-specific direct flow")
	}
	if p := os.Getenv("DNF_TEST_APOCALYPSE_CTP"); p != "" {
		raw, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		h := sha256.Sum256(raw)
		if len(raw) != 9724 || hex.EncodeToString(h[:]) != "927ec9b0266ddc2818671f85ef4270917b7d4b43149051a2b65bfcf62dd0dbdd" {
			t.Fatal("actual CTP changed")
		}
	}
}
func TestApocalypseGateNativeRun567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("actual route")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	all, e := catalog.ImportLegionSolo(a)
	if e != nil {
		t.Fatal(e)
	}
	base := all[107]
	if !slices.Equal(base.Timeouts, []uint32{90, 300, 300, 300, 600, 600}) {
		t.Fatal("actual CTP clocks", base.Timeouts)
	}
	if !apocalypseRouteSupported567(base) {
		t.Fatal("actual six dungeon IDs changed")
	}
	for _, x := range []struct {
		choice  byte
		elapsed time.Duration
		target  int32
		valid   bool
		path    []int32
	}{
		{2, 59 * time.Second, 5, true, []int32{0, 1, 5}}, {2, 60 * time.Second, 5, false, nil}, {2, 169 * time.Second, 4, true, []int32{0, 1, 4, 5}}, {2, 170 * time.Second, 4, false, nil}, {2, 269 * time.Second, 3, true, []int32{0, 1, 3, 4, 5}}, {2, 270 * time.Second, 3, false, nil}, {2, 271 * time.Second, 2, true, []int32{0, 1, 2, 3, 4, 5}}, {1, 1 * time.Second, 5, false, nil}, {1, 59 * time.Second, 4, true, []int32{0, 1, 4, 5}}, {1, 60 * time.Second, 4, false, nil}, {1, 119 * time.Second, 3, true, []int32{0, 1, 3, 4, 5}}, {1, 120 * time.Second, 3, false, nil},
	} {
		rule, ok := base.WithDifficulty(x.choice)
		if !ok {
			t.Fatal("difficulty")
		}
		now := time.Now()
		role := characters.Role{ID: 1, Level: 115, Fame: 164446}
		town := &world.Session{Role: role, Transient: true, Position: characters.Position{Town: rule.Town}}
		l := legionSession{key: gamewire.RaidKey(1, 0, 0), content: 107, last: 5, step: legionCleared, paid: true, inScene: true}
		l.view = gamewire.LegionState{Content: 107, Choice: x.choice, Role: 1, Phase: 1, Status: 2, PhaseMarks: [6]uint32{1, 1}, ClearMilliseconds: [6]uint64{0, uint64(x.elapsed.Milliseconds())}}
		for i, id := range apocalypseDungeonKeys567 {
			status := int32(2)
			if i <= 1 {
				status = 1
			}
			l.view.Stages = append(l.view.Stages, gamewire.LegionStage{Index: byte(i), Status: status, Dungeon: id})
		}
		apocalypseApplyGateBoard567(&l.view, x.elapsed)
		enters, paid, settled := 0, 0, 0
		ops := legionOps{enter: func(_ catalog.LegionSolo, d catalog.Dungeon, first bool) ([]gamewire.RaidPacket, error) {
			enters++
			if first {
				paid++
			}
			return []gamewire.RaidPacket{{ID: 27, Body: make([]byte, 45)}, {ID: 28, Body: make([]byte, 10)}}, nil
		}, settle: func(_ catalog.LegionSolo) (bool, error) { settled++; return true, nil }}
		packet, e := l.view.Packet()
		if e != nil || !bytes.Equal(packet.Body[125:129], l.view.ApocalypseGateOpen[:]) {
			t.Fatal("native gate lane", e)
		}
		request := legionReq(48, int32(apocalypseDungeonKeys567[x.target]), 0)
		out, e := l.handle(now, all, role, town, 2062, request, ops)
		if (e == nil) != x.valid {
			t.Fatalf("choice=%d elapsed=%v target=%d valid=%v error=%v", x.choice, x.elapsed, x.target, x.valid, e)
		}
		if !x.valid {
			if enters != 0 || l.view.Phase != 1 || settled != 0 {
				t.Fatal("invalid gate changed run")
			}
			continue
		}
		if len(out) == 0 || out[len(out)-1].ID != 2062 || l.view.Phase != x.target || paid != 0 || settled != 0 || enters != 1 || !slices.Equal(apocalypseRouteForView567(l.view), x.path) {
			t.Fatal("gate selected wrong phase", l.view, enters, paid, settled)
		}
		for i := 2; i < int(x.target); i++ {
			if l.view.Stages[i].Status != 2 || l.view.PhaseMarks[i] != 0 || l.view.ClearMilliseconds[i] != 0 {
				t.Fatal("claimed skipped stage")
			}
		}
		if _, e = l.handle(now, all, role, town, 2062, request, ops); e != nil || enters != 1 {
			t.Fatal("gate duplicate charged/entered", e)
		}
		if x.target < 5 {
			l.enteredAt = now
			if _, e = l.clear(now.Add(time.Second), rule, ops); e != nil {
				t.Fatal(e)
			}
			if settled != 0 || l.view.Phase != x.target+1 {
				t.Fatal("settled before final / path lost", settled, l.view.Phase)
			}
		}
	}
}
func TestApocalypseRoleReplay567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("current route")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	all, e := catalog.ImportLegionSolo(a)
	if e != nil {
		t.Fatal(e)
	}
	r := all[107]
	role := characters.Role{ID: 1, Level: 115, Fame: 164446}
	town := &world.Session{Role: role, Transient: true, Position: characters.Position{Town: r.Town}}
	l := legionSession{key: gamewire.RaidKey(1, 0, 0), content: 107, paid: true, inScene: true, step: legionReady, view: gamewire.LegionState{Content: 107, Choice: 2, Role: 1, Phase: 1, PhaseMarks: [6]uint32{1}}}
	req := legionReq(16, 1, 107)
	req[0] = 1 // exact actual stage68 requests58/60
	if rawPath := os.Getenv("DNF_TEST_APOCALYPSE_ROLE_REQUEST"); rawPath != "" {
		raw, e := os.ReadFile(rawPath)
		if e != nil || !bytes.Equal(raw, req) {
			t.Fatal("actual duplicate role request differs", e)
		}
	}
	out, e := l.handle(time.Now(), all, role, town, 2356, req, legionOps{})
	if e != nil || len(out) != 1 || out[0].ID != 2356 {
		t.Fatal(e, out)
	}
	req = legionReq(16, 2, 107)
	if _, e = l.handle(time.Now(), all, role, town, 2356, req, legionOps{}); e == nil {
		t.Fatal("conflicting role changed")
	}
}

func TestApocalypseShortcutResumeAndSettlement567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("actual source")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	all, e := catalog.ImportLegionSolo(a)
	if e != nil {
		t.Fatal(e)
	}
	pools, e := catalog.ImportLegionRewards(a, all)
	if e != nil {
		t.Fatal(e)
	}
	x := replayLegion(t, all[107], 38)
	x.pool = pools[107]
	req := legionReq(16, 2, 2)
	req[6] = 107
	x.send(2355, req)
	x.send(2045, legionReq(16, 107, 0))
	x.send(2356, legionReq(16, 1, 107))
	x.send(39, nil)
	x.send(2062, legionReq(48, 100004995, 0))
	x.now = x.now.Add(5 * time.Second)
	x.send(39, nil)
	if !x.l.awaitingApocalypseGate() {
		t.Fatal("no earned gate")
	}
	x.reconnect(time.Second, true)
	if !x.l.awaitingApocalypseGate() {
		t.Fatal("reconnect lost earned gate")
	}
	x.send(2062, legionReq(48, int32(apocalypseDungeonKeys567[5]), 0))
	if x.l.readyAt.Sub(x.l.enteredAt) != 600*time.Second {
		t.Fatal("missing authored final phase clock")
	}
	if x.l.view.Phase != 5 || x.settlements != 0 || x.debits != 1 {
		t.Fatal("shortcut paid or settled too early")
	}
	x.reconnect(time.Second, true)
	if x.l.view.Phase != 5 || x.l.view.ApocalypseFlow != 4 || x.l.view.PhaseMarks[2] != 0 || x.l.view.PhaseMarks[3] != 0 || x.l.view.PhaseMarks[4] != 0 {
		t.Fatal("selected shortcut not persisted")
	}
	x.send(2045, legionReq(16, 107, 5))
	x.now = x.now.Add(10 * time.Second)
	x.send(39, nil)
	if x.settlements != 1 || x.debits != 1 || x.l.view.PhaseMarks[5] != 1 {
		t.Fatal("actual final clear did not settle once")
	}
	x.send(39, nil)
	if x.settlements != 1 {
		t.Fatal("duplicate settlement")
	}
	x.reconnect(time.Second, false)
}
