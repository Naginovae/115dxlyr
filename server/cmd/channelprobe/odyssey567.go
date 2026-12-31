package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
	"slices"
	"time"
)

type odysseyPlay567 struct {
	config  characters.OdysseyRules567
	store   *characters.Store
	runtime *odysseyRuntime
	done    []uint32
	dirty   bool
}

func (p *odysseyPlay567) apply(ctx context.Context, r *characters.Role, id uint32, town bool) (characters.OdysseyState567, error) {
	state, e := p.store.SettleOdyssey567(ctx, r.ID, p.config, id, town)
	if e != nil {
		return state, e
	}
	r.Level, r.Awakening, r.Mode, r.Options = state.Role.Level, state.Role.Awakening, state.Role.Mode, state.Role.Options
	p.done = state.Completed
	p.dirty = true
	return state, nil
}

func (p *odysseyPlay567) progress(r characters.Role, send func(byte, uint16, []byte) error) error {
	roles, e := p.store.List(context.Background())
	if e != nil {
		return e
	}
	account, e := gamewire.OdysseyAccount567(roles, time.Now())
	if e != nil {
		return e
	}
	if e = send(0, 2849, account); e != nil {
		return e
	}
	if r.Mode == characters.CharacterModeOdyssey {
		b, e := gamewire.OdysseyProgress567(p.done)
		if e != nil {
			return e
		}
		if e = send(0, 2850, b); e != nil {
			return e
		}
	}
	p.dirty = false
	return nil
}

func tutorialArrived567(job byte, flags []byte) bool {
	return slices.Contains(flags, byte(31)) || (job == 9 || job == 10) && slices.Contains(flags, byte(66))
}

// Keep the native C15/C16 for the profession intro. Once in town a zero
// selector and a tier-specific selector both dispatch to the Odyssey table.
func odysseyIntro567(s *tutorial.Session, r *characters.Role, id uint32) bool {
	return s != nil && r != nil && s.Role == r.ID && !s.Normal && !s.Graduated && !s.Raid && s.Route.Dungeon == id && id != 0
}
func (p *odysseyPlay567) scene(r *characters.Role, q *quest.Session, request []byte, base string) (*tutorial.Session, error) {
	if r == nil || r.Mode != characters.CharacterModeOdyssey || q == nil || q.Role.ID != r.ID || q.World == nil || q.World.Role.ID != r.ID || p.config.Journal == nil {
		return nil, fmt.Errorf("invalid Odyssey session")
	}
	d, e := p.runtime.Choose(request, r.Level)
	if e != nil {
		return nil, e
	}
	s, e := tutorial.NewQuestDungeon(d, uint16(r.ID))
	if e != nil {
		return nil, e
	}
	s.Odyssey = true
	s.Store = p.store
	s.Role = r.ID
	s.Gameplay = p.config.Gameplay
	s.OdysseyDrops = p.runtime.Drops
	s.FatigueLimit, s.FatigueUsed = r.Fatigue, r.FatigueUsed
	s.Run = fmt.Sprintf("%s-odyssey-%d-%d", base, r.ID, time.Now().UnixNano())
	s.OnClear = func(mapID uint32) error {
		if !s.Active || !s.Loaded || s.Role != r.ID || s.Room.ID != mapID {
			return fmt.Errorf("Odyssey clear owner changed")
		}
		if err := q.ClearMap(mapID); err != nil {
			return err
		}
		_, err := p.apply(context.Background(), r, d.ID, false)
		if err != nil {
			return err
		}
		q.Role.Level, q.World.Role.Level = r.Level, r.Level
		q.Role.Awakening, q.World.Role.Awakening = r.Awakening, r.Awakening
		q.Dirty = true
		return nil
	}
	return s, nil
}

// Only trust the destination in the source journal. Unrelated C36 routes
// continue through the existing town handler with its original restrictions.
func (p *odysseyPlay567) move(t *world.Session, r gamewire.AreaChange) ([]world.Packet, bool, error) {
	if t == nil || t.Transient || t.Role.Mode != characters.CharacterModeOdyssey || r.Flag != 5 || p.config.Journal == nil {
		return nil, false, nil
	}
	n, matched, allowed := p.config.Journal.Destination(r.Town, r.Area, p.done)
	if !matched {
		return nil, false, nil
	}
	if !allowed || t.Position.Town != r.PreviousTown || t.Position.Area != uint32(r.PreviousArea) || p.runtime.Rules.OdysseyTownBanned(int32(n.Town), int32(n.Area)) {
		return nil, true, fmt.Errorf("请先完成奥德赛前一个节点的全部地下城。")
	}
	if _, ok := t.Catalog.Areas[catalog.AreaKey(n.Town, n.Area)]; !ok {
		return nil, true, fmt.Errorf("奥德赛目的区域未加载。")
	}
	pos := characters.Position{Town: n.Town, Area: n.Area, X: n.X, Y: n.Y}
	if err := t.Validate(pos); err != nil {
		return nil, true, fmt.Errorf("奥德赛目的区域未解锁，请先完成前置章节。")
	}
	if err := t.Store.SavePosition(context.Background(), t.Role.ID, t.Catalog.Source.Checksum, pos); err != nil {
		return nil, true, err
	}
	t.Position = pos
	return append([]world.Packet{{Name: "odyssey_move_ack", Kind: 1, ID: 36, Body: []byte{1}}}, t.Placement()...), true, nil
}

func (p *odysseyPlay567) next(s *tutorial.Session, cmd uint16, b []byte, level byte) (uint32, error) {
	if s == nil || !s.Odyssey || !s.Active || !s.Completed || s.ResultPackets == nil || p.config.Journal == nil || level >= p.config.Journal.MaxLevel {
		return 0, fmt.Errorf("请先结算并返回城镇。")
	}
	switch cmd {
	case 2062:
		if len(b) == 48 && (binary.LittleEndian.Uint32(b[5:]) == 0 || binary.LittleEndian.Uint32(b[5:]) == 2) {
			id := binary.LittleEndian.Uint32(b[1:])
			if t, ok := p.runtime.tierOf(id); ok && t.Level <= uint32(level) {
				return id, nil
			}
		}
	case 72:
		if len(b) >= 2 && len(b) <= 16 && b[0] == 1 && (len(b) == 2 || b[2] <= 1) {
			if b[1] == 0 {
				return s.Dungeon.ID, nil
			}
		}
	}
	return 0, fmt.Errorf("奥德赛目标关卡未开放，请从战况表重新选择。")
}

// A visit to the actual first journal gate also identifies older characters
// who already left their profession tutorial but have no saved skip flag.
func (p *odysseyPlay567) firstGate(t *world.Session) bool {
	if t == nil || t.Transient || t.Role.Mode != characters.CharacterModeOdyssey || p.config.Journal == nil || len(p.config.Journal.Nodes) == 0 {
		return false
	}
	n := p.config.Journal.Nodes[0]
	return t.Position.Town == n.Town && t.Position.Area == n.Area
}
