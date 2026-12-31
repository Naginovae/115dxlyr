package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// Replay the first phase route, death and retreat reported by 214. A new
// database owns the coin balance. The game save is never opened by this test.
func TestLocalMichaelaRetreat(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to the CN scripts.db")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	raw := func(s string) []byte {
		t.Helper()
		b, err := hex.DecodeString(s)
		check(err)
		return b
	}
	a, err := pvf.OpenScriptCache(path)
	check(err)
	defer a.Close()
	home, err := catalog.ImportMichaelaHome(a)
	check(err)
	stages, err := catalog.ImportMichaelaStages(a)
	check(err)
	ctx := t.Context()
	db, err := characters.Open(filepath.Join(t.TempDir(), "retreat.db"), characters.Policy{InitialFatigue: 156})
	check(err)
	defer db.Close()
	check(db.OpenGameplay(ctx))
	_, err = db.Create(ctx, "Earlier", 0, make([]byte, 10))
	check(err)
	role, err := db.Create(ctx, "214", 11, make([]byte, 10))
	check(err)
	role.Level, role.Growth, role.Awakening, role.Fame = 115, 1, 3, 120760
	_, err = db.GrantBagItem(ctx, role.ID, "test-coins", 1, 50, 999, "[etc]")
	check(err)
	town := &world.Session{Transient: true, Role: role, Store: db, Position: characters.Position{Town: 244, Area: 2, X: 457, Y: 297}}
	now := time.Date(2026, 12, 29, 9, 44, 41, 0, time.Local)
	actor := uint16(role.ID)
	key := gamewire.RaidKey(actor, 2, 80)
	m := raidSession{started: now, roster: gamewire.RaidRoster{
		Key: key, Request: gamewire.RaidCreateRequest{Raid: 15, Title: []byte("214"), Options: [6]byte{0, 0, 0, 7}},
		Actor: actor, Name: role.Name, Level: role.Level, Fame: role.Fame, Party: 1, State: 2, Area: 2,
	}}
	death := raw("D0021301000000000000000000000000")
	retreat := raw("01020100000000000000000000000000")
	alive := gamewire.CharacterLifeState(actor, true, 720, 275)
	load := func(s *tutorial.Session) {
		t.Helper()
		if s == nil || !s.Active || !s.Raid || s.Role != role.ID || s.PlayerDead() {
			t.Fatal("missing living raid scene")
		}
		s.Store = db
		_, err := s.Handle(37, make([]byte, 16))
		check(err)
	}
	lobby, _, err := m.scene(home, town.Position)
	check(err)
	load(lobby)
	for _, tc := range []struct {
		node byte
		dead bool
	}{{19, true}, {19, false}, {2, true}} {
		now = now.Add(7 * time.Second)
		move := raw("9013000000000000")
		move[1] = tc.node
		battle, _, err := m.travel(now, lobby, town, home, stages, 2367, move)
		check(err)
		load(battle)
		if m.location != uint32(tc.node) || tc.node == 19 && (battle.Dungeon.ID != 100005130 || battle.Room.ID != 100016898) {
			t.Fatal("wrong battle node")
		}
		now = now.Add(25 * time.Second)
		if tc.dead {
			_, err = battle.HandleLife(40, 84, death)
			check(err)
			if !battle.PlayerDead() {
				t.Fatal("C40 did not set the actor's death state")
			}
		}
		for _, bad := range [][]byte{nil, {1, 2}, raw("01000100000000000000000000000000")} {
			s, _, _ := m.travel(now, battle, town, home, stages, 72, bad)
			if s != nil || !battle.Active || battle.PlayerDead() != tc.dead || m.location != uint32(tc.node) || battle.RaidRoomCleared || battle.Completed {
				t.Fatal("invalid action moved or cleared the raid")
			}
		}
		now = now.Add(time.Second)
		next, out, err := m.travel(now, battle, town, home, stages, 72, retreat)
		check(err)
		if next != nil || battle.Active || battle.PlayerDead() || battle.RaidRoomCleared || battle.Completed || battle.ResultPackets != nil || len(battle.Drops) != 0 {
			t.Fatal("retreat must leave the scene without clearing it")
		}
		if !m.atCamp || m.location != 0 || m.roster.Key != key || m.roster.State != 2 || m.roster.Party != 1 {
			t.Fatal("retreat lost the raid or kept an occupied node")
		}
		packet := func(kind byte, id uint16) []byte {
			t.Helper()
			if len(out) == 0 || out[0].Kind != kind || out[0].ID != id {
				t.Fatalf("node %d dead=%t missing %d/%d at remaining length %d", tc.node, tc.dead, kind, id, len(out))
			}
			b := out[0].Body
			out = out[1:]
			return b
		}
		if !bytes.Equal(packet(1, 72), gamewire.OrderNavigation(2)) {
			t.Fatal("wrong retreat acknowledgement")
		}
		if tc.dead && !bytes.Equal(packet(0, 32), alive) {
			t.Fatal("retreat did not restore the death position")
		}
		for _, op := range []byte{3, 0} {
			want := gamewire.MichaelaEntered(battle.Dungeon.ID, actor)
			want[5] = op
			if !bytes.Equal(packet(0, 571), want) {
				t.Fatalf("wrong participant operation %d", op)
			}
		}
		if !bytes.Equal(packet(0, 36), gamewire.FatigueState(role.FatigueUsed, role.Fatigue)) ||
			!bytes.Equal(packet(0, 23), gamewire.UserArea(actor, 244, 2, 457, 297)) ||
			!bytes.Equal(packet(0, 24), gamewire.AreaUsers(actor, 244, 2, 457, 297)) ||
			!bytes.Equal(packet(0, 3), []byte{1, byte(actor), byte(actor >> 8), 0}) {
			t.Fatal("incorrect town placement")
		}
		u32 := binary.LittleEndian.Uint32
		if move := packet(0, 2781); len(move) != 17 || u32(move) != uint32(actor) || u32(move[4:]) != uint32(tc.node) || u32(move[8:]) != 1 {
			t.Fatal("wrong squad location")
		}
		for _, op := range []uint32{2, 3} {
			b := packet(0, 578)
			if len(b) < 8 || u32(b) != key || u32(b[4:]) != op {
				t.Fatal("wrong roster refresh")
			}
		}
		if tick := packet(0, 570); len(tick) != 17 || tick[0] != 2 || u32(tick[1:]) != 981 || u32(tick[9:]) != 995 || len(out) != 0 {
			t.Fatal("invalid retreat tail")
		}
		next, out, err = m.travel(now, nil, town, home, stages, 72, retreat)
		check(err)
		if next != nil || !bytes.Equal(packet(1, 72), gamewire.OrderNavigation(2)) || len(out) != 0 || m.location != 0 || !m.atCamp {
			t.Fatal("duplicate retreat changed state")
		}
		if tc.dead && tc.node == 19 {
			// The town client can select the combat node directly. There
			// should be no leave notification for an absent dungeon.
			direct, entry, err := m.travel(now, nil, town, home, stages, 2367, move)
			check(err)
			load(direct)
			entered := 0
			for _, p := range entry {
				if p.ID == 571 {
					if !bytes.Equal(p.Body, gamewire.MichaelaEntered(100005130, actor)) {
						t.Fatal("spurious participant removal on direct re-entry")
					}
					entered++
				}
			}
			if entered != 1 || m.location != 19 || m.atCamp {
				t.Fatal("missing direct re-entry")
			}
			_, err = direct.HandleLife(40, 91, death)
			check(err)
			lobby, out, err = m.travel(now, direct, town, home, stages, 42, nil)
			check(err)
			if !bytes.Equal(packet(0, 32), alive) || !bytes.Equal(packet(1, 42), []byte{1}) {
				t.Fatal("C42 did not restore life before acknowledging")
			}
			var info, room bool
			for _, p := range out {
				switch p.ID {
				case 28:
					info = len(p.Body) >= 4 && u32(p.Body) == home.ID
				case 29:
					room = len(p.Body) >= 36 && u32(p.Body[32:]) == 100016969
				}
			}
			if !info || !room {
				t.Fatal("missing staging map after C42")
			}
		} else {
			lobby, _, err = m.travel(now, nil, town, home, stages, 2367, raw("0100000000000000"))
			check(err)
		}
		coins, err := db.NormalizeReviveCoins(ctx, role.ID)
		check(err)
		if coins != 50 {
			t.Fatalf("retreat changed coins to %d", coins)
		}
		load(lobby)
		if lobby.Dungeon.ID != 100005122 || lobby.Room.ID != 100016969 || m.atCamp || m.location != 0 {
			t.Fatal("wrong staging room after retreat")
		}
	}
}
