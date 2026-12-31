package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
)

// Actors live for one encounter. Their positions in this slice stay
// stable on a room revisit, including the rows of actors already killed.
type conquestEvents struct {
	rooms       map[[2]byte][]gamewire.ConquestSpawn
	announced   bool
	veroroStart time.Time
}

func (s *conquestSession) eventTimers(now time.Time) {
	switch s.view.Content {
	case 26:
		if s.stage != 0 || s.phase != conquestPlaying || !s.view.MajorKilled[2] && !s.view.MajorKilled[3] {
			s.view.Temple.VeroroElapsed = nil
			return
		}
		if s.extra.veroroStart.IsZero() {
			s.extra.veroroStart = now
		}
		elapsed := max(0, now.Sub(s.extra.veroroStart)/time.Second)
		seconds := min(uint32(elapsed), s.course.rule.Phase1LimitSeconds)
		s.view.Temple.VeroroElapsed = &seconds
	case 35:
		s.view.RushGauge, s.view.RushAlert = 0, 0
		if s.view.NamedKilled[1] && s.view.NamedKilled[2] {
			return
		}
		if s.view.TimeAttackFailed {
			s.view.RushAlert = 1
		} else if s.phase == conquestPlaying {
			s.view.RushGauge = s.course.rule.BossLimitSeconds
			if s.view.BossDeadline != 0 {
				s.view.RushGauge = uint32(max(0, int64(s.view.BossDeadline)-now.Unix()))
			}
		}
	}
}

func (s *conquestSession) setupEvents() {
	r := s.course.rule
	switch r.Content {
	case 26:
		s.view.MoraleLevel = 4
		for _, pool := range r.TempleCards {
			if len(pool) == 0 {
				continue
			}
			effect := pool[rand.IntN(len(pool))]
			s.view.Temple.Main = append(s.view.Temple.Main, gamewire.ConquestTempleCard{Effect: int32(effect), Active: true})
		}
	case 35:
		copy(s.view.Buffs[2:], r.NamedKillBuffs)
		s.view.RushGauge = r.BossLimitSeconds
	}
}

// Stage 1's support placement is rolled once. Retreating keeps consumed
// slots spent, even though room actors are rebuilt for the next attempt.
func (s *conquestSession) stageEvents() {
	r := s.course.rule
	if r.Content != 26 {
		return
	}
	t := &s.view.Temple
	if s.stage == 1 && len(t.Bosses) == 4 {
		return
	}
	t.Bosses, t.Supports, t.Bonus = nil, nil, nil
	d := s.scene.Dungeon
	add := func(p [2]byte, kind int32) {
		state := int32(1)
		if kind >= 25 && kind <= 30 && s.view.MajorKilled[kind-25] {
			state = 3
		}
		t.Bosses = append(t.Bosses, templeObject(p, kind, state))
	}
	switch s.stage {
	case 0:
		for i, name := range []string{"taigo", "ostry"} {
			if positions := r.TempleGrids[name]; int(d.MazeIndex) < len(positions) {
				add(positions[d.MazeIndex], int32(27+i))
			}
		}
		add(d.Boss, 25)
	case 1:
		used := map[[2]byte]bool{d.Start: true}
		for i, name := range []string{"veroro", "cenir", "vissima"} {
			var options [][2]byte
			for _, p := range r.TempleGrids[name] {
				if !used[p] && slices.ContainsFunc(d.Rooms, func(r catalog.Room) bool { return r.X == p[0] && r.Y == p[1] }) {
					options = append(options, p)
				}
			}
			if len(options) == 0 {
				continue
			}
			p := options[rand.IntN(len(options))]
			used[p] = true
			add(p, int32(29+i))
			switch i {
			case 0:
				s.view.VeroroState = 1
				t.Bonus = append(t.Bonus, templeObject(p, 17+rand.Int32N(6), 1))
			case 1:
				t.Bonus = append(t.Bonus, templeObject(p, 23+rand.Int32N(2), 1))
			}
		}
		add(d.Start, 26)
		var positions [][2]byte
		for _, room := range d.Rooms {
			p := [2]byte{room.X, room.Y}
			if room.X > 0 && !used[p] && !slices.Contains(r.TempleGrids["cannot move"], p) {
				positions = append(positions, p)
			}
		}
		kinds := []int32{5, 10, 11, 12, 13, 14, 15, 16}
		rand.Shuffle(len(kinds), func(i, j int) { kinds[i], kinds[j] = kinds[j], kinds[i] })
		rand.Shuffle(len(positions), func(i, j int) { positions[i], positions[j] = positions[j], positions[i] })
		for i, p := range positions[:min(len(positions), 3)] {
			t.Supports = append(t.Supports, templeObject(p, kinds[i], 1))
		}
	}
}

func templeObject(p [2]byte, kind, state int32) gamewire.ConquestTempleObject {
	return gamewire.ConquestTempleObject{X: int32(p[0]), Y: int32(p[1]), Type: kind, State: state}
}

func (s *conquestSession) templeGroupAvailable(room catalog.Room, g catalog.ConquestSummon) bool {
	kind := s.course.rule.TempleObjectTypes[g.Object]
	if !g.Vote && kind != 25 && kind != 26 {
		return true
	}
	return slices.ContainsFunc(s.view.Temple.Bosses, func(o gamewire.ConquestTempleObject) bool {
		return o.Type == kind && o.State == 1 && o.X == int32(room.X) && o.Y == int32(room.Y)
	})
}

func (s *conquestSession) templeGroups(room catalog.Room) (gamewire.RaidPacket, error) {
	groups := s.course.rule.TempleSummons[room.ID]
	rows := make([]gamewire.ConquestTempleGroup, len(groups))
	active := s.extra.rooms[[2]byte{room.X, room.Y}]
	for i, g := range groups {
		rows[i].Index = int32(i)
		if !s.templeGroupAvailable(room, g) || slices.ContainsFunc(active, func(a gamewire.ConquestSpawn) bool { return a.Group == int32(i) }) {
			continue
		}
		for _, m := range g.Monsters {
			rows[i].Monsters = append(rows[i].Monsters, m.Template)
		}
	}
	return gamewire.ConquestTempleGroupPacket(room.X, room.Y, rows)
}

func (s *conquestSession) eventLoad(now time.Time) ([]gamewire.RaidPacket, error) {
	if s.scene == nil || !s.scene.Loaded || s.phase != conquestPlaying {
		return nil, nil
	}
	r := s.course.rule
	room := s.scene.Room
	xy := [2]byte{room.X, room.Y}
	var out []gamewire.RaidPacket
	switch r.Content {
	case 26:
		if s.stage >= 2 {
			return nil, nil
		}
		for _, rm := range s.scene.Dungeon.Rooms {
			if len(r.TempleSummons[rm.ID]) == 0 || s.extra.announced && (rm.X != room.X || rm.Y != room.Y) {
				continue
			}
			p, err := s.templeGroups(rm)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		}
		s.extra.announced = true
	case 35:
		if i := slices.Index(r.BranchPositions, xy); i >= 0 && i < 4 {
			s.view.Crossroads[i/2] = uint32(i%2 + 1)
		}
		s.eventTimers(now)
	default:
		return nil, nil
	}
	saved := s.extra.rooms[xy]
	if len(saved) == 0 {
		return out, nil
	}
	base := int(saved[0].Actor) - 4096
	if len(room.Monsters) == base+len(saved) {
		return out, nil
	} // repeated load ACK
	if len(room.Monsters) != base {
		return nil, fmt.Errorf("conquest room %d actor base changed", room.ID)
	}
	var alive []gamewire.ConquestSpawn
	for _, actor := range saved {
		if !s.scene.Dead[actor.Actor] {
			alive = append(alive, actor)
		}
	}
	if len(alive) > 0 {
		notice, err := gamewire.ConquestSpawnPacket(room.X, room.Y, alive)
		if err != nil {
			return nil, err
		}
		out = append(out, notice)
	}
	s.appendEventActors(saved)
	return out, nil
}

func (s *conquestSession) appendEventActors(actors []gamewire.ConquestSpawn) {
	// C45 restores a shallow copy of a catalog room. Always detach its
	// monster backing array before adding mutable encounter state.
	rows := slices.Clone(s.scene.Room.Monsters)
	for _, a := range actors {
		rows = append(rows, catalog.Monster{Row: uint32(len(rows)), Template: a.Template, Level: a.Level, Rank: a.Rank, Team: 100})
	}
	s.scene.Room.Monsters = rows
}

func (s *conquestSession) summon(actors []gamewire.ConquestSpawn) (gamewire.RaidPacket, error) {
	room := s.scene.Room
	base := len(room.Monsters)
	if base+len(actors) > 8192 {
		return gamewire.RaidPacket{}, fmt.Errorf("conquest actor slot overflow")
	}
	for i := range actors {
		actors[i].Actor = uint16(4096 + base + i)
		if s.scene.Dead[actors[i].Actor] {
			return gamewire.RaidPacket{}, fmt.Errorf("conquest actor slot already used")
		}
	}
	notice, err := gamewire.ConquestSpawnPacket(room.X, room.Y, actors)
	if err != nil {
		return gamewire.RaidPacket{}, err
	}
	s.appendEventActors(actors)
	if s.extra.rooms == nil {
		s.extra.rooms = make(map[[2]byte][]gamewire.ConquestSpawn)
	}
	xy := [2]byte{room.X, room.Y}
	s.extra.rooms[xy] = append(s.extra.rooms[xy], actors...)
	return notice, nil
}

func (s *conquestSession) eventCommand(now time.Time, id uint16, req gamewire.ConquestCommand) ([]gamewire.RaidPacket, error) {
	if s.phase != conquestPlaying || s.scene == nil || !s.scene.Loaded || s.scene.PlayerDead() || s.view.Content != req.Content {
		return nil, entryDenied("当前征讨场景尚未就绪。")
	}
	switch req.Content {
	case 35:
		return s.libraryCommand(now, id, req)
	case 26:
		if s.stage >= 2 {
			break
		}
		switch id {
		case 2269, 2272:
			return s.templeSummon(id, req)
		case 2270:
			code := uint16(1)
			if s.stage == 1 && s.consumeSupport(req.Index) {
				code = 0
			}
			return s.withBoard(now, gamewire.ConquestCommandResponse(id, req, code))
		case 2271, 2273:
			// A one-member ballot already passed in C2272. The support
			// object effect was committed by C2270, never repeat it here.
			return []gamewire.RaidPacket{gamewire.ConquestCommandResponse(id, req, 0)}, nil
		}
	}
	return nil, entryDenied("当前区域无法使用此功能。")
}

func (s *conquestSession) templeSummon(id uint16, req gamewire.ConquestCommand) ([]gamewire.RaidPacket, error) {
	r, room := s.course.rule, s.scene.Room
	isVote := id == 2272
	mapID := req.ID
	if isVote {
		mapID = req.Map
		if req.VoteKind != 1 && req.VoteKind != 2 {
			return gamewire.ConquestTempleVotePackets(req, true), nil
		}
	}
	if (mapID != 0 && mapID != room.ID) || req.X != int32(room.X) || req.Y != int32(room.Y) {
		return nil, entryDenied("只能召唤当前房间的怪物。")
	}
	groups := r.TempleSummons[room.ID]
	index := int(req.Group)
	if isVote && (index < 0 || index >= len(groups) || !groups[index].Vote) {
		index = slices.IndexFunc(groups, func(g catalog.ConquestSummon) bool {
			return g.Vote && req.ID >= 1 && req.ID <= 4 && r.TempleObjectTypes[g.Object] == int32(req.ID)+26
		})
	}
	if index < 0 || index >= len(groups) {
		return nil, entryDenied("当前房间没有该召唤组。")
	}
	g := groups[index]
	out := []gamewire.RaidPacket{gamewire.ConquestCommandResponse(id, req, 0)}
	if isVote {
		out = gamewire.ConquestTempleVotePackets(req, true)
	}
	actors := s.extra.rooms[[2]byte{room.X, room.Y}]
	if slices.ContainsFunc(actors, func(a gamewire.ConquestSpawn) bool { return a.Group == int32(index) }) {
		return out, nil
	}
	if !s.templeGroupAvailable(room, g) {
		return nil, entryDenied("当前召唤点未激活。")
	}
	var spawn []gamewire.ConquestSpawn
	for _, m := range g.Monsters {
		var rank byte
		switch templeMajor(r, m.Template) {
		case 0, 5, 6:
			rank = 3
		case 1, 2, 3, 4:
			rank = 2
		}
		spawn = append(spawn, gamewire.ConquestSpawn{Template: m.Template, Rank: rank, Level: r.SummonLevel, SpawnX: m.X, SpawnY: m.Y, Group: int32(index)})
	}
	n, err := s.summon(spawn)
	if err != nil {
		return nil, err
	}
	menu, err := s.templeGroups(room)
	if err != nil {
		return nil, err
	}
	return append(out, n, menu), nil
}

func (s *conquestSession) libraryCommand(now time.Time, id uint16, req gamewire.ConquestCommand) ([]gamewire.RaidPacket, error) {
	r, room := s.course.rule, s.scene.Room
	xy := [2]byte{room.X, room.Y}
	slot := slices.Index(r.BuffPositions, xy)
	if slot >= 0 {
		slot /= 2
	}
	if id == 2392 {
		if slot < 0 || slot > 1 || slot != int(req.Index) {
			return nil, entryDenied("请在对应的记忆房间选择增益。")
		}
		s.view.BuffActive[slot] = true
		return s.board(now)
	}
	if id != 2372 || req.ID == 0 {
		return nil, entryDenied("无效的召唤请求。")
	}
	actors := s.extra.rooms[xy]
	rank := byte(2)
	switch {
	case slot >= 0 && slot < 2:
		if s.view.BuffActive[slot] || r.BookMonsters[s.view.NamedMonsters[slot+1]] != req.ID {
			return nil, entryDenied("记忆之书与当前房间不符。")
		}
	case slices.Contains(r.BranchPositions, xy):
		if !slices.Contains(r.ScrollMonsters, req.ID) || len(actors) >= 64 {
			return nil, entryDenied("当前岔路无法召唤该怪物。")
		}
		rank = 0
		for _, a := range actors {
			if a.Template == req.ID && a.SpawnX == req.X && a.SpawnY == req.Y {
				return nil, nil
			}
		}
	default:
		i := slices.Index(r.NamedPositions, xy)
		if i < 0 || i >= len(s.view.NamedMonsters) || s.view.NamedMonsters[i] != req.ID || s.view.NamedKilled[i] {
			return nil, entryDenied("当前轮换没有该精英怪物。")
		}
	}
	if rank == 2 && slices.ContainsFunc(room.Monsters, func(m catalog.Monster) bool { return m.Template == req.ID }) {
		// An event-position actor already included in N29 must not also
		// be allocated a second entity on C2372.
		return nil, nil
	}
	n, err := s.summon([]gamewire.ConquestSpawn{{Template: req.ID, Rank: rank, Level: byte(min(200, max(1, s.scene.Dungeon.Basis))), SpawnX: req.X, SpawnY: req.Y}})
	if err != nil {
		return nil, err
	}
	return []gamewire.RaidPacket{n}, nil
}

func templeMajor(r catalog.Conquest, template uint32) int {
	if alias := r.TempleAliases[template]; alias != 0 {
		template = alias
	}
	for i, name := range [...]string{"Camirak", "Rubra", "Taigo", "Ostry", "Veroro", "Cenir", "Vissima"} {
		if template != 0 && r.TempleMajor[name] == template {
			return i
		}
	}
	return -1
}

func (s *conquestSession) addMorale(level, exp uint32) {
	exp += s.view.MoraleExp
	s.view.MoraleLevel = min(100, s.view.MoraleLevel+level+exp/100)
	s.view.MoraleExp = exp % 100
	if s.view.MoraleLevel == 100 {
		s.view.MoraleExp = 0
	}
}

func (s *conquestSession) eventKill(template uint32) {
	r := s.course.rule
	switch r.Content {
	case 35:
		if i := slices.Index(s.view.NamedMonsters[:], template); i >= 0 {
			s.view.NamedKilled[i] = true
			if i > 0 {
				s.view.BuffActive[1+i] = true
			}
			if s.view.NamedKilled[1] && s.view.NamedKilled[2] {
				s.view.RushGauge, s.view.RushAlert = 0, 0
			}
		}
	case 26:
		gain, ok := r.TempleMorale[template]
		if !ok {
			gain = r.TempleMorale[r.TempleAliases[template]]
		}
		s.addMorale(gain[0], gain[1])
		i := templeMajor(r, template)
		if i < 0 {
			return
		}
		s.view.MajorKilled[i] = true
		t := &s.view.Temple
		for slot, o := range t.Bosses {
			if i < 6 && o.Type == int32(25+i) {
				t.Bosses[slot].State = 3
			}
		}
		card := -1
		switch i {
		case 0, 1:
			card = i
		case 4:
			s.view.VeroroState = 2
		case 5:
			card = 2
			// This named uses boss rank in the map, but the stage still
			// ends through C2268 or the scripted phase timer.
			if s.stage == 1 {
				s.scene.RaidRoomCleared = false
			}
		}
		if card >= 0 && card < len(t.Main) {
			t.Main[card].Active = false
		}
	}
}

func (s *conquestSession) consumeSupport(kind int32) bool {
	t := &s.view.Temple
	for _, slots := range [][]gamewire.ConquestTempleObject{t.Supports, t.Bonus} {
		for i, slot := range slots {
			if slot.State != 1 || slot.Type != kind {
				continue
			}
			if kind >= 17 && kind <= 22 && s.view.VeroroState != 2 || (kind == 23 || kind == 24) && !s.view.MajorKilled[5] {
				return false
			}
			switch kind {
			case 5:
				s.addMorale(6, 0)
			case 6:
				s.addMorale(9, 0)
			case 10, 11, 12, 13, 14, 15, 17, 18, 19, 20:
				s.addMorale(3, 0)
			case 16, 21:
				if !s.scene.AddConquestCoins(2) {
					return false
				}
				s.bonusCoins += 2
				s.addMorale(3, 0)
			case 22:
				s.addMorale(5, 0)
			case 23:
				if len(t.Main) < 4 || len(s.course.rule.TempleCards) < 4 {
					return false
				}
				pool := slices.DeleteFunc(slices.Clone(s.course.rule.TempleCards[3]), func(v uint32) bool { return int32(v) == t.Main[3].Effect })
				if len(pool) == 0 {
					return false
				}
				t.Main[3] = gamewire.ConquestTempleCard{Effect: int32(pool[rand.IntN(len(pool))]), Active: true}
				t.CardAction = 2
			case 24:
				pool := s.course.rule.TempleSubCards
				if len(pool) == 0 {
					return false
				}
				t.Sub = make([]gamewire.ConquestTempleCard, 4)
				for j := range 3 {
					t.Sub[j].Effect = -1
				}
				t.Sub[3] = gamewire.ConquestTempleCard{Effect: int32(pool[rand.IntN(len(pool))]), Active: true}
				t.CardAction = 1
			default:
				return false
			}
			slots[i].State = 2
			return true
		}
	}
	return false
}
