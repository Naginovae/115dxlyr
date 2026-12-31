package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestLocalMichaelaEntry(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to the CN scripts.db")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	home, e := catalog.ImportMichaelaHome(a)
	if e != nil {
		t.Fatal(e)
	}
	stages, e := catalog.ImportMichaelaStages(a)
	if e != nil {
		t.Fatal(e)
	}
	if home.ID != 100005122 || home.MinimumFame != 98455 || home.MinimumLevel != 115 || !home.NoFatigue || !home.NoExperience || len(home.Rooms) != 1 || home.Rooms[0].ID != 100016969 || home.Boss != [2]byte{255, 255} {
		t.Fatalf("invalid staging room %d", home.ID)
	}
	wc, e := catalog.LoadWorld(filepath.Join(filepath.Dir(path), "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	table, e := world.LoadChannelTownTable(a, &wc)
	if e != nil {
		t.Fatal(e)
	}
	pos, ok, reason := table.ProjectPosition(characters.Position{}, 121, 115, 1, true, nil)
	if !ok {
		t.Fatal(reason)
	}
	routes := localRaidChannels{types: []uint32{121}, table: table, wc: &wc}
	raw, e := hex.DecodeString("f4000000000000003202f40000f4000000000000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	landed, e := gamewire.DecodeAreaChange(raw)
	if e != nil || !routes.arrivalReport(121, pos, landed) {
		t.Fatalf("arrival %+v: %v", pos, e)
	}
	landed.X++
	if routes.arrivalReport(121, pos, landed) {
		t.Fatal("movement incorrectly consumed as landing")
	}
	role := characters.Role{ID: 2, Name: "214", Level: 115, Awakening: 3, Profession: 11, Growth: 1, Fame: 120760, Fatigue: 156, FatigueUsed: 22}
	town := &world.Session{Transient: true, Position: pos, Role: role, Catalog: &wc}
	raw, e = hex.DecodeString("f400000001000000e001f00005f4000000000000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = town.Handle(36, raw); e != nil || town.Position.Area != 1 {
		t.Fatalf("portal %v %v", town.Position, e)
	}
	before := town.Position
	ch := channel.Config{ServerID: 2, ChannelID: 80, Type: 121}
	now := time.Date(2026, 12, 28, 15, 48, 52, 0, time.Local)
	create, e := hex.DecodeString("0f03000000323134000000070000000000000000000000000000000000000000")
	if e != nil {
		t.Fatal(e)
	}
	start := make([]byte, 16)
	start[2] = 1
	leave := make([]byte, 8)
	leave[0] = 2
	for _, mode := range []byte{0, 2} {
		m := raidSession{rule: catalog.RaidRecruitment{Raid: 15, Parties: 3, HardParties: 3}}
		create[12] = mode
		if mode == 2 {
			create[8] = 1
		}
		send := func(id uint16, b []byte) []gamewire.RaidPacket {
			t.Helper()
			p, err := m.handle(now, ch, home, role, town, id, b)
			if err != nil {
				t.Fatalf("command %d: %v", id, err)
			}
			return p
		}
		for i := 0; i < 6; i++ {
			p := send(656, create)
			if len(p) != 2 || p[0].ID != 578 || p[0].Kind != 0 || p[1].ID != 656 || p[1].Kind != 1 || !bytes.Equal(p[1].Body, []byte{1, 2, 0, 80, 2}) || m.roster.State != 0 {
				t.Fatalf("create %d: %+v", i, p)
			}
		}
		formation := make([]byte, 16)
		formation[4], formation[8] = 2, 1
		send(661, formation)
		send(2089, start)
		if m.roster.State != 1 || !m.readyAt.Equal(now.Add(4*time.Second)) {
			t.Fatal("countdown not armed")
		}
		if _, _, e = m.enter(now.Add(3*time.Second), home, role.ID, town.Position); e == nil {
			t.Fatal("early entry")
		}
		send(657, leave)
		if _, _, e = m.enter(now.Add(5*time.Second), home, role.ID, town.Position); e == nil || !m.readyAt.IsZero() {
			t.Fatal("stale entry")
		}
		send(656, create)
		send(2089, start)
		if p := send(2089, start); len(p) != 1 || p[0].ID != 2089 {
			t.Fatal("duplicate start")
		}
		scene, p, e := m.enter(now.Add(4*time.Second), home, role.ID, town.Position)
		if e != nil {
			t.Fatal(e)
		}
		var ids []uint16
		for _, packet := range p {
			ids = append(ids, packet.ID)
			if packet.ID == 28 && (binary.LittleEndian.Uint32(packet.Body) != home.ID || packet.Body[8] != 255) {
				t.Fatal("bad scene header")
			}
			if packet.ID == 29 && binary.LittleEndian.Uint32(packet.Body[32:]) != 100016969 {
				t.Fatal("wrong map")
			}
			if packet.ID == 36 || packet.ID == 14 {
				t.Fatal("unexpected raid charge")
			}
		}
		if !slices.Equal(ids[len(ids)-8:], []uint16{23, 26, 27, 3, 28, 29, 3, 571}) || !scene.Active || scene.Completed || m.roster.State != 2 {
			t.Fatalf("scene %v", ids)
		}
		if _, e = scene.Handle(37, make([]byte, 16)); e != nil || !scene.Loaded {
			t.Fatalf("load %v", e)
		}
		if _, e = scene.Handle(46, make([]byte, 16)); e == nil {
			t.Fatal("settled a staging room")
		}
		if _, _, err := m.enter(now.Add(8*time.Second), home, role.ID, town.Position); err == nil {
			t.Fatal("second scene installation")
		}
		travelTime := now.Add(9 * time.Second)
		if _, _, err := m.travel(travelTime, scene, town, home, stages, 2367, []byte{28, 0, 0, 0, 0, 0, 0, 0}); err == nil {
			t.Fatal("admitted later phase")
		}
		if mode == 0 {
			for i, loc := range []byte{2, 4, 5, 7, 9, 10, 13, 14, 16, 18, 19} {
				next, packets, err := m.travel(travelTime, scene, town, home, stages, 2367, []byte{0, loc, 0, 0, 0, 0, 0, 0})
				if err != nil || next == nil || !next.Raid || len(next.Room.Monsters) != 1 || m.location != uint32(loc) || packets[0].ID != 2367 {
					t.Fatalf("node %d: %v", loc, err)
				}
				if s, ack, err := m.travel(travelTime, next, town, home, stages, 2367, make([]byte, 16)); err != nil || s != nil || len(ack) != 1 {
					t.Fatalf("loading ack %d: %v", loc, err)
				}
				if _, err = next.Handle(37, make([]byte, 16)); err != nil {
					t.Fatal(err)
				}
				next.Gameplay = &catalog.Gameplay{}
				death := make([]byte, 64)
				binary.LittleEndian.PutUint32(death, 4096+next.Room.Monsters[0].Row)
				binary.LittleEndian.PutUint16(death[4:], uint16(role.ID))
				ko, err := next.Handle(39, death)
				if err != nil || len(ko) != 2 || !next.RaidRoomCleared || next.Completed || len(next.Drops) != 0 {
					t.Fatalf("unexpected node completion %d: %v %v", loc, ko, err)
				}
				if _, err = next.Settlement(46, make([]byte, 16)); err == nil {
					t.Fatal("ordinary settlement in raid")
				}
				id, payload := uint16(2367), []byte{1, 0, 0, 0, 0, 0, 0, 0}
				switch i % 3 {
				case 1:
					id, payload = 42, nil
				case 2:
					id, payload = 46, make([]byte, 16)
				}
				scene, packets, err = m.travel(travelTime, next, town, home, stages, id, payload)
				if err != nil || scene == nil || scene.Dungeon.ID != home.ID || m.location != 0 || len(packets) == 0 {
					t.Fatalf("home after %d: %v", loc, err)
				}
				if _, err = scene.Handle(37, make([]byte, 16)); err != nil {
					t.Fatal(err)
				}
			}
		} else {
			for loc := byte(100); loc <= 130; loc += 10 {
				if _, ok := gamewire.MichaelaTarget(uint32(loc), true, m.started); !ok {
					continue
				}
				if _, _, err := m.travel(travelTime, scene, town, home, nil, 2367, []byte{loc, 0, 0, 0, 0, 0, 0, 0}); err == nil || m.location != 0 {
					t.Fatal("unavailable solo room changed scene")
				}
			}
		}
		if p := michaelaTownPackets(role, town.Position, true); len(p) != 5 || p[1].ID != 42 || p[3].ID != 24 || m.roster.Key == 0 || before != town.Position {
			t.Fatal("return altered position or group")
		}
		if p := send(657, leave); len(p) != 4 || p[0].ID != 574 || p[3].ID != 657 || m.roster.Key != 0 {
			t.Fatal("did not disband")
		}
	}
}
func TestLocalMichaelaAdmission(t *testing.T) {
	m := raidSession{rule: catalog.RaidRecruitment{Raid: 15, Parties: 3, HardParties: 3}}
	r := characters.Role{ID: 2, Name: "214", Level: 115, Fame: 98455}
	c := channel.Config{Type: 121, ServerID: 2, ChannelID: 80}
	home := catalog.Dungeon{ID: 100005122, NoFatigue: true, MinimumLevel: 115, MinimumFame: 98455, Rooms: []catalog.Room{{ID: 100016969}}}
	p := make([]byte, 32)
	p[0], p[1], p[5] = 15, 1, 'a'
	town := world.Session{Transient: true, Role: r, Position: characters.Position{Town: 244, Area: 1}}
	for i := 0; i < 6; i++ {
		bad, place, ch, body := r, town, c, bytes.Clone(p)
		switch i {
		case 0:
			bad.Level--
		case 1:
			bad.Fame--
		case 2:
			place.Transient = false
		case 3:
			ch.Type = 22
		case 4:
			body[0] = 14
		case 5:
			body[10] = 255 // invalid selector after the one-byte title
		}
		if _, e := m.handle(time.Now(), ch, home, bad, &place, 656, body); e == nil || m.roster.Key != 0 {
			t.Fatalf("admitted invalid case %d", i)
		}
	}
	// Mode 4 has a distinct balance table. It must not reserve a hard team
	// or prevent the next verified C656 from creating one on this connection.
	m.routes = map[string][]catalog.Dungeon{"normal": {{ID: 100005130}}, "hard": {{ID: 100005137}}}
	copy(p[6:], []byte{0, 1, 0, 7, 4, 0})
	if packets, err := m.handle(time.Now(), c, home, r, &town, 656, p); err == nil || len(packets) != 0 || m.roster.Key != 0 || len(m.course) != 0 {
		t.Fatal("reserved a different raid for an unverified selection")
	}
	p[10] = 1 // 214's hard selection on 2/80
	packets, err := m.handle(time.Now(), c, home, r, &town, 656, p)
	if err != nil || len(packets) != 2 || packets[0].ID != 578 || packets[1].ID != 656 ||
		m.roster.Request.Difficulty() != "hard" || m.roster.State != 0 || len(m.course) != 1 || m.course[0].ID != 100005137 {
		t.Fatalf("hard recruitment failed after invalid selection: %v", err)
	}
}

// 214 recruited in 244/1 on Dec 29, then crossed into 244/2 to talk to the
// start NPC. There was no C661 or C2089 on that connection. Test the roster
// at that exact boundary, before simulating any subsequent start request.
func TestLocalMichaelaRecruitmentPortal(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to the CN scripts.db")
	}
	wc, err := catalog.LoadWorld(filepath.Join(filepath.Dir(path), "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	home, err := catalog.ImportMichaelaHome(a)
	if err != nil {
		t.Fatal(err)
	}
	role := characters.Role{ID: 2, Name: "214", Level: 115, Awakening: 3, Profession: 11, Growth: 1, Fame: 120760}
	town := &world.Session{Transient: true, Position: characters.Position{Town: 244, Area: 0, X: 562, Y: 244}, Role: role, Catalog: &wc}
	ch := channel.Config{ServerID: 2, ChannelID: 80, Type: 121}
	m := raidSession{rule: catalog.RaidRecruitment{Raid: 15, Parties: 3, HardParties: 3}}
	now := time.Date(2026, 12, 29, 9, 36, 38, 0, time.Local)
	raw := func(hexBody string) []byte {
		t.Helper()
		b, err := hex.DecodeString(hexBody)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	request := func(id uint16, hexBody string) []gamewire.RaidPacket {
		t.Helper()
		p, err := m.handle(now, ch, home, role, town, id, raw(hexBody))
		if err != nil {
			t.Fatalf("C%d: %v", id, err)
		}
		return p
	}
	sync := func() []gamewire.RaidPacket {
		t.Helper()
		p, err := m.syncLobby(ch, role.ID, town)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if _, err = town.Handle(36, raw("f400000001000000e001f00005f4000000000000000000000000000000000000")); err != nil || len(sync()) != 0 {
		t.Fatal("entry", err)
	}
	create := request(656, "0f03000000323134000000070000000000000000000000000000000000000000")
	if len(create) != 2 || create[0].ID != 578 || len(create[0].Body) != 237 || create[0].Body[89] != 1 || create[0].Body[182] != 1 {
		t.Fatal("wrong initial roster")
	}
	const inspect = "01020050020000000000000000000000"
	if request(1353, inspect)[0].Body[44] != 1 {
		t.Fatal("wrong initial inspection")
	}
	for _, query := range []string{"0000000000000000", "0100000000000000"} {
		if p := request(650, query); len(p) != 1 || p[0].ID != 585 || !bytes.Equal(p[0].Body, raw("010000000200010000")) {
			t.Fatal("entry cost")
		}
	}
	for _, b := range []string{"ad022d0106680000", "9b032d0106680000", "89042d0106680000"} {
		if _, err = town.Handle(35, raw(b)); err != nil || len(sync()) != 0 {
			t.Fatal("same-area movement", err)
		}
	}
	portal := raw("f4000000020000003f00710105f4000000010000000000000000000000000000")
	move, err := town.Handle(36, portal)
	if err != nil || len(move) != 3 || move[1].ID != 23 || move[2].ID != 24 || town.Position.Area != 2 {
		t.Fatal("waiting room", err)
	}
	changed := sync()
	want := bytes.Clone(create[0].Body)
	want[89], want[182] = 2, 2
	if len(changed) != 1 || changed[0].ID != 578 || changed[0].Kind != 0 || !bytes.Equal(changed[0].Body, want) {
		t.Fatal("leader and member must both reach area 2")
	}
	if len(sync()) != 0 || request(1353, inspect)[0].Body[44] != 2 || !m.readyAt.IsZero() {
		t.Fatal("unexpected replay, stale inspection, or automatic start")
	}
	if _, err = town.Handle(36, portal); err == nil || len(sync()) != 0 {
		t.Fatal("repeated portal changed roster")
	}
	start := request(2089, "00000100000000000000000000000000")
	if len(start) != 10 || start[8].ID != 2089 || m.roster.Party != 1 || m.roster.Area != 2 {
		t.Fatal("failed solo start")
	}
	scene, _, err := m.enter(now.Add(gamewire.MichaelaStartDelay), home, role.ID, town.Position)
	if err != nil || scene == nil || !scene.Raid || scene.Room.ID != 100016969 || len(sync()) != 0 {
		t.Fatal("failed to load waiting room", err)
	}
}

func TestLocalMichaelaLobbyIsolation(t *testing.T) {
	c := channel.Config{ServerID: 2, ChannelID: 80, Type: 121}
	r := gamewire.RaidRoster{Key: gamewire.RaidKey(2, 2, 80), Request: gamewire.RaidCreateRequest{Raid: 15, Title: []byte("214")}, Actor: 2, Level: 115, Name: "214", Area: 1, Party: 3, Phase: -1}
	town := world.Session{Transient: true, Role: characters.Role{ID: 2}, Position: characters.Position{Town: 244, Area: 2}}
	for n := 0; n < 7; n++ {
		s, place, ch := raidSession{roster: r}, town, c
		switch n {
		case 0:
			place.Role.ID = 3
		case 1:
			place.Position.Town = 241
		case 2:
			place.Transient = false
		case 3:
			ch.ChannelID++
		case 4:
			ch.Type = 22
		case 5:
			s.roster.State = 1
		case 6:
			s.roster.State = 2
		}
		if p, err := s.syncLobby(ch, 2, &place); err != nil || len(p) != 0 || s.roster.Area != 1 {
			t.Fatalf("case %d changed roster", n)
		}
	}
	s := raidSession{roster: r}
	if p, err := s.syncLobby(c, 2, &town); err != nil || len(p) != 1 || s.roster.Party != 3 {
		t.Fatal("lost manual party", err)
	}
	town.Position.Area = 1
	if p, err := s.syncLobby(c, 2, &town); err != nil || len(p) != 1 || s.roster.Area != 1 {
		t.Fatal("return to recruiting area", err)
	}
	s.leave()
	if p, err := s.syncLobby(c, 2, &town); err != nil || len(p) != 0 {
		t.Fatal("restored disbanded raid")
	}
}
