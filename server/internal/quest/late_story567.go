package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
)

func (s *Session) checkLateStory567(op uint16, d catalog.QuestDefinition) error {
	if op == 32 {
		return fmt.Errorf("late story quest cannot be abandoned")
	}
	if d.ID == catalog.EpilogueQuest567 {
		if op == 31 || op == 34 {
			if s.World == nil || s.World.Transient || s.InDungeon {
				return fmt.Errorf("epilogue requires town")
			}
			if op == 31 && !s.HasNPC(100003106) || op == 34 && !s.HasNPC(100001881) {
				return fmt.Errorf("epilogue requires authored NPC")
			}
		}
		return nil
	}
	if op == 33 {
		return fmt.Errorf("silent truth needs the actual scene completion")
	}
	if op == 31 {
		level, e := s.Store.OathReinforceLevel567(context.Background(), s.Role.ID)
		if e != nil || level < 9 {
			return fmt.Errorf("silent truth requires character oath reinforcement 9")
		}
	}
	if op == 34 && (s.World == nil || s.World.Transient || s.InDungeon || s.World.Position.Town != 252 || s.World.Position.Area != 0) {
		return fmt.Errorf("silent truth requires return to source town")
	}
	return nil
}
func (s *Session) SilentTruthPending567() (bool, error) {
	if s == nil || s.Store == nil || s.Catalog == nil || s.World == nil || s.World.Transient || s.World.Role.ID != s.Role.ID || s.Role.Level < 115 || !s.Catalog.Quests[catalog.SilentTruthQuest567].LateStory567() {
		return false, nil
	}
	p := s.World.Position
	if p.Town != 252 || p.Area != 0 || !world.Contains([4]int32{68, 40, 1500, 500}, p.X, p.Y) {
		return false, nil
	}
	level, e := s.Store.OathReinforceLevel567(context.Background(), s.Role.ID)
	if e != nil || level < 9 {
		return false, e
	}
	states, e := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if e != nil {
		return false, e
	}
	for _, q := range states {
		if q.ID == catalog.SilentTruthQuest567 && q.Status == "accepted" && q.Remaining > 0 {
			return true, nil
		}
	}
	return false, nil
}

// Called only after the channel observes movie2877 from the actual own scene.
func (s *Session) ConfirmSilentTruth567(body []byte) ([]Packet, error) {
	q, e := gamewire.QuestID(33, body)
	if e != nil || q != catalog.SilentTruthQuest567 || len(body) != 16 || binary.LittleEndian.Uint32(body[4:]) != 0 || body[8] != 0 {
		return nil, fmt.Errorf("invalid silent truth callback")
	}
	if s.World == nil || s.World.Transient || s.World.Position.Town != 252 || s.World.Position.Area != 0 || !s.Catalog.Quests[catalog.SilentTruthQuest567].LateStory567() {
		return nil, fmt.Errorf("silent truth scene owner unavailable")
	}
	level, e := s.Store.OathReinforceLevel567(context.Background(), s.Role.ID)
	if e != nil || level < 9 {
		return nil, fmt.Errorf("silent truth oath missing")
	}
	states, e := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if e != nil {
		return nil, e
	}
	active := false
	for _, v := range states {
		if v.ID == q && v.Status == "accepted" {
			active = true
			if v.Remaining > 0 {
				if e = s.Store.ProgressQuest(context.Background(), s.Role.ID, q, s.Catalog.Source.Checksum); e != nil {
					return nil, e
				}
			}
			break
		}
	}
	if !active {
		return nil, fmt.Errorf("silent truth not accepted")
	}
	ack := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16([]byte{1}, q), 0)
	out := []Packet{{"silent_truth_scene_confirmed", 1, 33, ack}}
	refresh, e := s.Refresh()
	return append(out, refresh...), e
}
