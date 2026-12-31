package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

type cloisterRun struct {
	scene                       *tutorial.Session
	rules                       *catalog.Cloister
	week                        *catalog.CloisterWeek
	key                         string
	started, due, cleared       time.Time
	offers                      [12]byte
	floors                      byte
	rate                        uint16
	waiting, signaled, finished bool
	result                      []byte
}

func cloisterCards(rules *catalog.Cloister) [12]byte {
	pool := rules.CardWeights
	var cards [12]byte
	// The three rows of three choices precede the three selected cards.
	for i := range 9 {
		total := 0
		for _, w := range pool {
			total += w
		}
		roll := rand.IntN(total)
		for j, w := range pool {
			roll -= w
			if roll < 0 {
				cards[i] = byte(j + 1)
				pool[j] = 0
				break
			}
		}
	}
	return cards
}

func cloisterProfilePacket(c *catalog.Cloister, store *characters.Store, role int64, now time.Time, set *[7]uint32) (gamewire.RaidPacket, error) {
	w := c.Current(now)
	if w == nil {
		return gamewire.RaidPacket{}, fmt.Errorf("噩梦回廊暂未开放。")
	}
	p, err := store.CloisterGrowth(context.Background(), role, c, now, set)
	if err != nil {
		return gamewire.RaidPacket{}, err
	}
	return gamewire.RaidPacket{ID: gamewire.CloisterProfileID, Body: gamewire.CloisterProfile(w.Index, p)}, nil
}

func cloisterPackets(pp []tutorial.Packet) []gamewire.RaidPacket {
	out := make([]gamewire.RaidPacket, 0, len(pp))
	for _, p := range pp {
		out = append(out, gamewire.RaidPacket{Kind: p.Kind, ID: p.ID, Body: p.Body})
	}
	return out
}

func atCloisterBook(rules *catalog.Cloister, pos characters.Position) bool {
	if rules == nil {
		return false
	}
	if rules.DirectFromSeria {
		return pos.Town == 38 && pos.Area == 1
	}
	return pos.Town == catalog.CloisterTown && pos.Area == 0
}

// CN can send a zero ID on both book commands. Only match the observed
// solo requests at the active book. Story requests also use zero but carry
// a quest ID or options. Keep those on the standard dungeon path.
func cloisterEntryRequest(rules *catalog.Cloister, pos characters.Position, cmd uint16, b []byte) bool {
	if len(b) < 4 || cmd != 15 && cmd != 16 {
		return false
	}
	id := binary.LittleEndian.Uint32(b)
	if id != 0 {
		return id >= 400002169 && id <= 400002177
	}
	if !atCloisterBook(rules, pos) {
		return false
	}
	if cmd == 15 {
		return len(b) == 8 && [8]byte(b) == [8]byte{}
	}
	return len(b) == 32 && [32]byte(b) == [32]byte{9: 255, 10: 255}
}

func beginCloister(rules *catalog.Cloister, s *world.Session, cmd uint16, b []byte, now time.Time) (*cloisterRun, []gamewire.RaidPacket, error) {
	week := rules.Current(now)
	if week == nil || s == nil || !atCloisterBook(rules, s.Position) || s.Role.ID >= 65535 || !cloisterEntryRequest(rules, s.Position, cmd, b) {
		return nil, nil, fmt.Errorf("请从收录噩梦之书的解读面板入场。")
	}
	if err := checkCloisterBook(s); err != nil {
		return nil, nil, err
	}
	id := binary.LittleEndian.Uint32(b)
	if id != week.Dungeon.ID && id != 0 {
		return nil, nil, fmt.Errorf("本周开放的噩梦回廊已变化，请重新打开活动。")
	}
	scene, err := tutorial.NewQuestDungeon(week.Dungeon, uint16(s.Role.ID))
	if err != nil {
		return nil, nil, err
	}
	scene.Store, scene.Role = s.Store, s.Role.ID
	scene.FatigueUsed, scene.FatigueLimit = s.Role.FatigueUsed, s.Role.Fatigue
	if id == 0 {
		b = slices.Clone(b)
		binary.LittleEndian.PutUint32(b, week.Dungeon.ID)
	}
	pp, err := scene.Handle(cmd, b)
	if err != nil {
		return nil, nil, err
	}
	out := cloisterPackets(pp)
	if cmd == 15 {
		return nil, out, nil
	}
	run := &cloisterRun{rules: rules, week: week, scene: scene, started: now, key: fmt.Sprintf("%d-%016x", now.UnixNano(), rand.Uint64()), offers: cloisterCards(rules)}
	scene.Run = run.key
	out = append(out, gamewire.RaidPacket{ID: gamewire.CloisterCardsID, Body: slices.Clone(run.offers[:])})
	return run, out, nil
}

func (r *cloisterRun) deadline() time.Time {
	if r == nil {
		return time.Time{}
	}
	if r.finished {
		return r.due
	}
	end := r.started.Add(r.rules.TimeLimit)
	if r.due.IsZero() || end.Before(r.due) {
		return end
	}
	return r.due
}
func (r *cloisterRun) finish(now time.Time) ([]gamewire.RaidPacket, error) {
	if r.finished {
		return []gamewire.RaidPacket{{ID: gamewire.CloisterResultID, Body: r.result}}, nil
	}
	end := now
	if !r.cleared.IsZero() {
		end = r.cleared
	}
	seconds := uint32(min(max(end.Sub(r.started), 0), r.rules.TimeLimit) / time.Second)
	p, res, err := r.scene.Store.FinishCloister(context.Background(), r.scene.Role, r.key, r.rules, r.started, uint32(r.floors), seconds, r.rate)
	if err != nil {
		return nil, err
	}
	r.finished = true
	r.waiting = false
	r.due = now.Add(r.rules.ResultDelay)
	r.result = gamewire.CloisterResult(r.week.Index, res)
	return []gamewire.RaidPacket{
		{ID: gamewire.CloisterProfileID, Body: gamewire.CloisterProfile(r.week.Index, p)},
		{ID: gamewire.CloisterResultID, Body: r.result},
	}, nil
}
func (r *cloisterRun) choose(card byte, now time.Time) ([]gamewire.RaidPacket, error) {
	index := slices.Index(r.rules.BuffFloors, int32(r.scene.Room.Y))
	if index < 0 || r.floors != r.scene.Room.Y || r.finished || !slices.Contains(r.offers[index*3:index*3+3], card) {
		return nil, fmt.Errorf("该增益卡不属于当前楼层。")
	}
	if !r.waiting && r.offers[9+index] != card {
		return nil, fmt.Errorf("已选择该层增益。")
	}
	if r.waiting {
		r.offers[9+index] = card
		r.waiting = false
		r.due = now.Add(r.rules.MoveDelay)
	}
	b := binary.LittleEndian.AppendUint32([]byte{1}, uint32(r.scene.Room.Y))
	b = append(b, card)
	return []gamewire.RaidPacket{{Kind: 1, ID: gamewire.CloisterSelect, Body: b}, {ID: gamewire.CloisterCardsID, Body: slices.Clone(r.offers[:])}}, nil
}

func (r *cloisterRun) move(body []byte) ([]gamewire.RaidPacket, error) {
	s := r.scene
	if len(body) != 128 || body[0] != 0 || body[1] != s.Room.Y+1 || !s.Loaded || s.PlayerDead() || s.Room.Y >= 16 || r.floors != s.Room.Y || r.waiting || r.finished {
		return nil, fmt.Errorf("请先完成当前层的战斗和选卡。")
	}
	pp, err := s.Handle(45, body)
	if err != nil {
		return nil, err
	}
	r.signaled = false
	r.due = time.Time{}
	return cloisterPackets(pp), nil
}

func (r *cloisterRun) tick(now time.Time) ([]gamewire.RaidPacket, bool, error) {
	if now.Before(r.deadline()) {
		return nil, false, nil
	}
	if r.finished {
		return nil, true, nil
	}
	if !now.Before(r.started.Add(r.rules.TimeLimit)) || r.scene.Room.Y == 16 || r.scene.PlayerDead() {
		pp, err := r.finish(now)
		return pp, false, err
	}
	if r.waiting {
		index := slices.Index(r.rules.BuffFloors, int32(r.scene.Room.Y))
		if index < 0 {
			return nil, false, fmt.Errorf("unexpected cloister card floor")
		}
		pp, err := r.choose(r.offers[index*3], now)
		return pp, false, err
	}
	// The dedicated notice asks the client to use its exit gate. Some builds
	// omit the C45 on an empty starting map. Only advance a verified clear.
	if !r.signaled {
		r.signaled = true
		r.due = now.Add(3 * time.Second)
		return []gamewire.RaidPacket{{ID: gamewire.CloisterAdvanceID}}, false, nil
	}
	b := make([]byte, 128)
	b[1] = r.scene.Room.Y + 1
	pp, err := r.move(b)
	if err == nil {
		pp = pp[1:]
	} // no command acknowledgement without a C45
	return pp, false, err
}

func (r *cloisterRun) handles(cmd uint16) bool {
	switch cmd {
	case 37, 39, 45, 46, 69, 70, 71, 72, 117, gamewire.CloisterSelect, gamewire.CloisterContinue, gamewire.CloisterReport:
		return true
	}
	return false
}

func (r *cloisterRun) handle(cmd uint16, b []byte, now time.Time) ([]gamewire.RaidPacket, error) {
	s := r.scene
	if r.finished {
		if cmd == gamewire.CloisterReport {
			return []gamewire.RaidPacket{{Kind: 1, ID: cmd, Body: []byte{1}}, {ID: gamewire.CloisterResultID, Body: r.result}}, nil
		}
		return nil, nil
	}
	switch cmd {
	case 37:
		loaded := s.Loaded
		pp, err := s.Handle(37, b)
		if err != nil {
			return nil, err
		}
		if !loaded {
			switch s.Room.Y {
			case 0:
				r.due = now.Add(r.rules.MoveDelay)
			case 16:
				r.due = now.Add(2 * time.Second)
			}
		}
		return cloisterPackets(pp), nil
	case 39:
		if len(b) < 64 || len(b) > 4096 || !s.Loaded || s.PlayerDead() || s.Room.Y == 0 || len(s.Room.Monsters) != 1 || binary.LittleEndian.Uint16(b) != 4096 {
			return nil, fmt.Errorf("invalid cloister death")
		}
		if s.Room.Y == 16 {
			// The final room contains a scripted marker, not a sixteenth scoring boss.
			if r.floors != 15 {
				return nil, fmt.Errorf("missing cloister floor")
			}
			return []gamewire.RaidPacket{{Kind: 1, ID: 39, Body: []byte{1}}}, nil
		}
		if r.floors == s.Room.Y {
			return []gamewire.RaidPacket{{Kind: 1, ID: 39, Body: []byte{1}}}, nil
		}
		if r.floors+1 != s.Room.Y {
			return nil, fmt.Errorf("cloister floor sequence mismatch")
		}
		death := slices.Clone(b)
		death[2], death[3] = 0, 0
		pp, err := s.Handle(39, death)
		if err != nil {
			return nil, err
		}
		if !s.Dead[4096] {
			return nil, fmt.Errorf("cloister kill not recorded")
		}
		r.floors = s.Room.Y
		r.due = now.Add(r.rules.MoveDelay)
		if r.floors == 15 {
			r.cleared = now
		}
		if slices.Contains(r.rules.BuffFloors, int32(r.floors)) {
			r.waiting = true
			r.due = now.Add(r.rules.BuffTimeout + r.rules.MoveDelay)
		}
		return cloisterPackets(pp), nil
	case 45:
		return r.move(b)
	case gamewire.CloisterSelect:
		card, err := gamewire.CloisterCard(b)
		if err != nil {
			return nil, err
		}
		return r.choose(card, now)
	case gamewire.CloisterContinue:
		if len(b) != 0 {
			return nil, fmt.Errorf("invalid cloister continue")
		}
		pp := []gamewire.RaidPacket{{Kind: 1, ID: cmd, Body: []byte{1}}}
		if s.Loaded && r.floors == s.Room.Y && !r.waiting && s.Room.Y < 16 {
			r.due = now
		}
		return pp, nil
	case gamewire.CloisterReport:
		rate, err := gamewire.CloisterRate(b)
		if err != nil {
			return nil, err
		}
		r.rate = rate
		pp := []gamewire.RaidPacket{{Kind: 1, ID: cmd, Body: []byte{1}}}
		if s.PlayerDead() || s.Room.Y == 16 || !now.Before(r.started.Add(r.rules.TimeLimit)) {
			res, err := r.finish(now)
			return append(pp, res...), err
		}
		return pp, nil
	case 117:
		if len(b) < 4 || binary.LittleEndian.Uint16(b) != s.Actor || binary.LittleEndian.Uint16(b[2:]) != 4096 || s.Room.Y == 0 || r.floors < min(s.Room.Y, 15) {
			return nil, nil
		}
		return []gamewire.RaidPacket{{ID: 115, Body: []byte{1, 1, 0, 16}}}, nil
	case 46, 69, 70, 71, 72:
		// Never run the ordinary loot, XP or flip-card settlement here.
		return nil, nil
	}
	return nil, fmt.Errorf("invalid cloister operation")
}
