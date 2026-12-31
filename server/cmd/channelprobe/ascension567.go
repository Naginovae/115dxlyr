package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

const ascensionIntro567 = 26606
const ascensionDungeon567 = 400002429

// Seria's original "move town" option also serves as the retry path if
// the previous session ended while quest 26606 was still active.
func ascensionRetry567(s *world.Session, op uint16, body []byte, qs *quest.Session) bool {
	if op != 36 || s.Position.Town != 38 || s.Position.Area != 1 || s.Transient || qs.World != s {
		return false
	}
	m, err := gamewire.DecodeAreaChange(body)
	if err != nil || m.Town != catalog.Ascension567Town || m.Area != 0 || m.PreviousTown != 38 || m.PreviousArea != 1 {
		return false
	}
	pending, err := qs.AscensionScenePending567()
	return err == nil && pending
}

func ascensionLanding567(s *world.Session, area uint32) (characters.Position, error) {
	if s == nil || s.Catalog == nil || s.Role.Level < 115 || s.Transient ||
		s.Position.Town != 38 || s.Position.Area != 1 || area > 1 {
		return characters.Position{}, fmt.Errorf("登仙录需115级角色在赛丽亚房间进入。")
	}
	to := s.Catalog.Areas[catalog.AreaKey(catalog.Ascension567Town, area)]
	x, y, ok := to.Ascension567Landing()
	if !ok {
		return characters.Position{}, fmt.Errorf("登仙录落点不可用。")
	}
	origin := s.Position
	p := characters.Position{Town: catalog.Ascension567Town, Area: area, X: x, Y: y, Return: &origin}
	return p, s.Validate(p)
}

// The original town disables save points and pre-town writes. Preserve the
// full Seria return chain in memory and use normal portal validation inside.
func ascensionTown567(s *world.Session, op uint16, body []byte) ([]world.Packet, error) {
	inside := s.Position.Town == catalog.Ascension567Town
	if s.Transient || s.Catalog == nil || s.Store == nil || s.Role.ID <= 0 {
		return nil, fmt.Errorf("invalid ascension transfer state")
	}
	var next characters.Position
	var ack []world.Packet
	if op == 36 {
		m, err := gamewire.DecodeAreaChange(body)
		if err != nil || m.PreviousTown != s.Position.Town || uint32(m.PreviousArea) != s.Position.Area {
			return nil, fmt.Errorf("invalid ascension transfer origin")
		}
		if !inside {
			if m.Town != catalog.Ascension567Town || m.Area != 0 {
				return nil, fmt.Errorf("请通过赛丽亚的区域移动进入登仙录。")
			}
			states, err := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
			if err != nil {
				return nil, err
			}
			var unlocked, finished bool
			for _, q := range states {
				if q.ID == ascensionIntro567 {
					unlocked = q.Status == "completed"
				}
				if q.ID == 26609 {
					finished = q.Status == "completed"
				}
			}
			if !unlocked || finished {
				return nil, fmt.Errorf("请先完成登仙录开场剧情，已完成全部任务的账号无需再次进入。")
			}
			next, err = ascensionLanding567(s, 0)
			if err != nil {
				return nil, err
			}
		} else if m.Town != catalog.Ascension567Town && !m.IsCurrentAreaSentinel() {
			if m.Town != 38 || m.Area != 1 || s.Position.Area != 0 {
				return nil, fmt.Errorf("请从登仙录外区的 NPC 返回赛丽亚房间。")
			}
			op = 1418
		}
		ack = []world.Packet{{Name: "ascension_town_transfer", Kind: 1, ID: 36, Body: []byte{1}}}
	} else if !inside || op != 35 && (op != 1418 || len(body) != 0) {
		return nil, fmt.Errorf("unexpected ascension transfer")
	}
	if op == 1418 {
		back := s.Position.Return
		if !inside || back == nil || back.Town != 38 || back.Area != 1 {
			return nil, fmt.Errorf("missing ascension return point")
		}
		if err := s.Validate(*back); err != nil {
			return nil, err
		}
		next = *back
	} else if inside {
		visit := *s
		visit.Transient = true
		packets, err := visit.Handle(op, body)
		if err == nil {
			s.Position = visit.Position
		}
		return packets, err
	}
	s.Position = next
	return append(ack, s.Placement()...), nil
}

// The episode town owns the movement packet and returns early from the
// channel loop. Push changed quest triggers here, without waiting for an
// unrelated action to reach the normal dirty-state flush.
func ascensionPosition567(qs *quest.Session) ([]quest.Packet, error) {
	qs.InDungeon = false
	if err := qs.SettlePosition(); err != nil || !qs.Dirty {
		return nil, err
	}
	return qs.Refresh()
}

func prepareAscension567(d *catalog.Dungeon, qs *quest.Session) (*tutorial.Session, error) {
	if d == nil || d.ID != ascensionDungeon567 || d.QuestID != ascensionIntro567 || !d.NoFatigue || !d.NoExperience ||
		qs == nil || qs.World == nil || qs.InDungeon || qs.Role.ID <= 0 || qs.Role.ID >= 65535 ||
		qs.Role.ID != qs.World.Role.ID || qs.Role.Mode == characters.CharacterModeOdyssey {
		return nil, fmt.Errorf("invalid ascension entry")
	}
	if _, err := ascensionLanding567(qs.World, 1); err != nil {
		return nil, err
	}
	pending, err := qs.AscensionScenePending567()
	if err != nil || !pending {
		return nil, fmt.Errorf("请先接取登仙录前置任务。")
	}
	scene, err := tutorial.NewQuestDungeon(*d, uint16(qs.Role.ID))
	if err != nil {
		return nil, err
	}
	scene.CinematicOnly = true
	scene.Role, scene.Store, scene.Gameplay = qs.Role.ID, qs.Store, qs.Gameplay
	scene.FatigueUsed, scene.FatigueLimit = qs.Role.FatigueUsed, qs.Role.Fatigue
	return scene, nil
}

// Seria's C36 retry has no automatic selection. A fresh quest acceptance
// instead sends C15 and C16 itself, so that path must not start a map here.
func enterAscension567(d *catalog.Dungeon, qs *quest.Session) (*tutorial.Session, []tutorial.Packet, error) {
	scene, err := prepareAscension567(d, qs)
	if err != nil {
		return nil, nil, err
	}
	packets, err := scene.StartAfterResult()
	if err != nil {
		return nil, nil, err
	}
	qs.InDungeon = true
	return scene, packets, nil
}

// On 56.7 a fast cinematic end may arrive as C42, C45, C33. Return to
// town immediately on C42. Only the same loaded scene, a matching transition
// and the following quest confirmation can settle this short-lived receipt.
type ascensionExit567 struct {
	session    *quest.Session
	role       int64
	until      time.Time
	transition bool
}

func (r *ascensionExit567) record(scene *tutorial.Session, qs *quest.Session, now time.Time) {
	*r = ascensionExit567{}
	if scene == nil || qs == nil || !scene.Active || !scene.Loaded || !scene.CinematicOnly || scene.PlayerDead() ||
		scene.Role != qs.Role.ID || scene.Dungeon.ID != ascensionDungeon567 || scene.Dungeon.QuestID != ascensionIntro567 ||
		scene.Room.ID < 400008225 || scene.Room.ID > 400008227 || scene.Room.X != 0 || scene.Room.Y != 0 {
		return
	}
	*r = ascensionExit567{session: qs, role: scene.Role, until: now.Add(3 * time.Second)}
}

func (r *ascensionExit567) observe(qs *quest.Session, op uint16, p []byte, now time.Time) bool {
	if r.session == nil {
		return false
	}
	if qs != nil && r.session == qs && r.role == qs.Role.ID && now.Before(r.until) {
		switch op {
		case 1270, 1716:
			return false
		case 45:
			if !r.transition && len(p) == 128 && p[0] == 0 && p[1] == 0 && p[10] == 1 && p[104] == 4 &&
				binary.LittleEndian.Uint32(p[119:]) == ascensionDungeon567 {
				r.transition = true
				return false
			}
		case 33:
			id, err := gamewire.QuestID(33, p)
			if r.transition && err == nil && id == ascensionIntro567 {
				*r = ascensionExit567{}
				return true
			}
		}
	}
	*r = ascensionExit567{}
	return false
}

func ownsAscension567(scene *tutorial.Session, qs *quest.Session) bool {
	return scene != nil && scene.CinematicOnly && scene.Active && scene.Normal && !scene.Raid &&
		scene.Dungeon.ID == ascensionDungeon567 && scene.Dungeon.QuestID == ascensionIntro567 &&
		qs != nil && qs.World != nil && qs.Role.ID == scene.Role && qs.World.Role.ID == scene.Role &&
		int64(scene.Actor) == scene.Role
}

func ascensionProgressAck567() quest.Packet {
	ack := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16([]byte{1}, ascensionIntro567), 0)
	return quest.Packet{Name: "ascension_cinematic_confirmed", Kind: 1, ID: 33, Body: ack}
}

// On the uninterrupted route C33 comes between the first C45 and C37.
// Release the pending client action, but do not commit the quest or move
// the player out of the second layer.
func ascensionMidScene567(scene *tutorial.Session, qs *quest.Session, body []byte) bool {
	id, err := gamewire.QuestID(33, body)
	return err == nil && id == ascensionIntro567 && ownsAscension567(scene, qs) &&
		scene.Room.ID == 400008226 && !scene.PlayerDead()
}

// The real last-layer exit is C39(4096) followed by C72(1,2,1). There
// is no second C33 and the cinematic deliberately has no reward cards.
func ascensionExitAction567(body []byte) bool {
	if len(body) != 16 || body[0] != 1 || body[1] != 2 || body[2] != 1 {
		return false
	}
	for _, v := range body[3:] {
		if v != 0 {
			return false
		}
	}
	return true
}

func ascensionResult567(scene *tutorial.Session, qs *quest.Session, body []byte) ([]quest.Packet, error) {
	if !ascensionExitAction567(body) || !ownsAscension567(scene, qs) || !scene.Loaded || scene.PlayerDead() ||
		scene.Room.ID != 400008227 || scene.Room.ID != scene.Dungeon.ClearMap || scene.BossTarget != 4096 ||
		!scene.Dead[4096] || len(scene.Room.Monsters) == 0 || scene.Room.Monsters[0].Template != 75099 {
		return nil, fmt.Errorf("登仙录剧情未结束，请从赛丽亚处重新进入。")
	}
	return commitAscension567(qs)
}

// Use the result-window return order (C72, N3, N23/N24), not C42
// abandonment. Completing 26606 already includes the quest refresh.
func ascensionReturn567(scene *tutorial.Session, qs *quest.Session, body []byte) ([]quest.Packet, error) {
	if !ascensionExitAction567(body) || !ownsAscension567(scene, qs) {
		return nil, fmt.Errorf("invalid ascension exit")
	}
	reward, err := ascensionResult567(scene, qs, body)
	state := binary.LittleEndian.AppendUint16([]byte{1}, scene.Actor)
	out := []quest.Packet{
		{Name: "ascension_exit_ack", Kind: 1, ID: 72, Body: []byte{1, 1, 2}},
		{Name: "ascension_town_state", Kind: 0, ID: 3, Body: append(state, 0)},
	}
	qs.InDungeon = false
	for _, p := range qs.World.Placement() {
		out = append(out, quest.Packet{Name: p.Name, Kind: p.Kind, ID: p.ID, Body: p.Body})
	}
	if err != nil {
		// An interrupted scene must still let the client leave and retry.
		restore, e := qs.Refresh()
		if e == nil {
			out = append(out, restore...)
		}
	}
	scene.Exit()
	return append(out, reward...), err
}

// Some paths report C33 on the already loaded final map instead.
func finishAscension567(scene *tutorial.Session, qs *quest.Session, body []byte) ([]quest.Packet, error) {
	id, err := gamewire.QuestID(33, body)
	if err != nil || id != ascensionIntro567 || !ownsAscension567(scene, qs) || !scene.Loaded ||
		scene.Room.ID != 400008227 || scene.Room.ID != scene.Dungeon.ClearMap || scene.PlayerDead() {
		return nil, fmt.Errorf("登仙录剧情尚未完成。")
	}
	return settleAscension567(qs)
}

func settleAscension567(qs *quest.Session) ([]quest.Packet, error) {
	result, err := commitAscension567(qs)
	if err != nil {
		return nil, err
	}
	return append([]quest.Packet{ascensionProgressAck567()}, result...), nil
}

func commitAscension567(qs *quest.Session) ([]quest.Packet, error) {
	next, err := ascensionLanding567(qs.World, 1)
	if err != nil {
		return nil, err
	}
	previous := qs.InDungeon
	qs.InDungeon = true
	result, err := qs.CompleteAscensionScene567()
	if err != nil {
		qs.InDungeon = previous
		return nil, err
	}
	qs.World.Position = next
	qs.InDungeon = false
	return result, nil
}
