package tutorial

import (
	"bytes"
	"fmt"

	"dnflocal/internal/catalog"
)

func (s *Session) prepareOdyssey() error {
	if s.odysseyMaze != nil {
		return nil
	}
	if !s.Normal || s.Order != nil || s.Raid || s.CinematicOnly || s.Store == nil || s.Gameplay == nil {
		return fmt.Errorf("invalid odyssey owner")
	}
	maze, err := catalog.ConfigureOdysseyMaze(&s.Dungeon)
	if err != nil {
		return err
	}
	if s.OdysseyDrops != nil && !s.OdysseyDrops.Supports(maze.Group) {
		return fmt.Errorf("odyssey dungeon %d has no drop group %d", s.Dungeon.ID, maze.Group)
	}
	s.odysseyMaze = &maze
	return nil
}

func (s *Session) odysseyExit(to [2]byte) bool {
	m := s.odysseyMaze
	if m == nil || s.Completed || !m.Exits[catalog.ConquestWarp{From: [2]byte{s.Room.X, s.Room.Y}, To: to}] {
		return false
	}
	if m.GateHunt == 0 || to != m.Gate {
		return true
	}
	for _, base := range s.Dungeon.Rooms {
		for _, r := range append([]catalog.Room{base}, base.LayerRooms...) {
			for _, monster := range r.Monsters {
				if monster.Template == m.GateHunt && s.RoomDead[r.ID][uint16(4096+monster.Row)] {
					return true
				}
			}
		}
	}
	return false
}

type odysseyMoveRequest struct {
	body             [128]byte
	room, generation uint32
}

func (s *Session) odysseyRoomClear() bool {
	for _, m := range s.Room.Monsters {
		id := uint16(4096 + m.Row)
		if !s.Dead[id] && !s.odysseyMaze.NonBlocking[s.Room.ID][id] {
			return false
		}
	}
	for _, a := range s.Room.AICharacters {
		if !a.Friendly && !s.Dead[uint16(12288+a.Row)] {
			return false
		}
	}
	return true
}

// Scripted warps can arrive before the final death in the source room.
// Retain only the request (not the destination state) until that death;
// another room or a death/revival invalidates an outstanding move.
func (s *Session) odysseyMove(b [128]byte) ([]Packet, error) {
	fail := func() ([]Packet, error) { return []Packet{{"odyssey_move_refused", 1, 45, make([]byte, 8)}}, nil }
	from, to := [2]byte{s.Room.X, s.Room.Y}, [2]byte{b[0], b[1]}
	layer := from == to
	if s.odysseyMaze == nil || s.Completed || s.odysseyClearPending != nil || (layer && b[10] != 1) || (!layer && (b[10] != 0 || !s.odysseyExit(to))) {
		return fail()
	}
	warp := s.odysseyMaze.Warps[catalog.ConquestWarp{From: from, To: to}]
	if !s.odysseyRoomClear() {
		if !warp && !layer {
			return fail()
		}
		s.odysseyMovePending = &odysseyMoveRequest{body: b, room: s.Room.ID, generation: s.life.generation}
		return nil, nil
	}
	s.odysseyMovePending = nil
	var packets []Packet
	var err error
	if layer {
		packets, err = s.changeLayer(b[:])
	} else {
		packets, err = s.moveRoom(to[0], to[1], true)
	}
	if err != nil {
		return fail()
	}
	for _, p := range packets {
		if p.ID != 29 {
			continue
		}
		if warp || layer {
			if !bytes.Equal(b[100:118], make([]byte, 18)) {
				copy(p.Body[13:31], b[100:118])
			}
		} else {
			switch {
			case to[0] < from[0]:
				p.Body[17] = 0
			case to[0] > from[0]:
				p.Body[17] = 1
			case to[1] < from[1]:
				p.Body[17] = 2
			default:
				p.Body[17] = 3
			}
			p.Body[18] = 5
		}
	}
	return packets, nil
}

func (s *Session) odysseyTarget(entity uint16) bool {
	if s.odysseyMaze == nil || s.Room.ID != s.Dungeon.ClearMap {
		return false
	}
	if entity >= 4096 && entity < 12288 && int(entity-4096) < len(s.Room.Monsters) {
		monster := s.Room.Monsters[entity-4096]
		if s.odysseyMaze.Hunt != 0 {
			return monster.Template == s.odysseyMaze.Hunt
		}
		return monster.Team != 0 && !s.odysseyMaze.NonBlocking[s.Room.ID][entity]
	}
	return s.odysseyMaze.Hunt == 0 && entity >= 12288 && int(entity-12288) < len(s.Room.AICharacters) && !s.Room.AICharacters[entity-12288].Friendly
}

// Hunts are satisfied by all copies of the authored target. Other rank-3
// actors often belong to a cutscene and need not die. The one maze without
// a hunt uses the remaining hostile scene actors as its clear condition.
func (s *Session) odysseyReady() bool {
	if !s.Loaded || !s.odysseyTarget(s.BossTarget) {
		return false
	}
	for _, m := range s.Room.Monsters {
		if id := uint16(4096 + m.Row); s.odysseyTarget(id) && !s.Dead[id] {
			return false
		}
	}
	for _, a := range s.Room.AICharacters {
		if id := uint16(12288 + a.Row); s.odysseyTarget(id) && !s.Dead[id] {
			return false
		}
	}
	return true
}

func (s *Session) odysseyRetired(entity uint16, packets []Packet) ([]Packet, error) {
	if next := s.odysseyMovePending; next != nil && !s.Completed && !s.odysseyTarget(entity) && s.odysseyRoomClear() {
		s.odysseyMovePending = nil
		if next.room == s.Room.ID && next.generation == s.life.generation && !s.PlayerDead() {
			more, err := s.odysseyMove(next.body)
			return append(packets, more...), err
		}
	}
	if s.Completed || !s.odysseyTarget(entity) {
		return packets, nil
	}
	s.BossTarget = entity
	retrying := s.odysseyClearPending != nil
	more, err := s.completeBoss()
	if err != nil {
		// A failed receipt did not deliver any packets. Keep the original
		// death and ground objects, never reroll on a repeated C39/C117.
		if !retrying {
			s.odysseyClearPending = packets
		}
		return nil, err
	}
	if retrying {
		return more, nil
	}
	return append(packets, more...), err
}
