package quest

import (
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
)

// The first script's issuer is a virtual NPC. Its [go guide] names Seria
// (2) in 38/1. The courier quest starts with 913 but ends with 914.
func (s *Session) atAscension567(id uint32, accept bool) bool {
	if s.InDungeon || s.World == nil || s.World.Transient || s.Role.ID <= 0 || s.World.Role.ID != s.Role.ID {
		return false
	}
	p := s.World.Position
	atIssuer := func() bool { return p.Town == catalog.Ascension567Town && p.Area == 1 && s.HasNPC(400001913) }
	switch id {
	case 26606:
		return accept && p.Town == 38 && p.Area == 1 && s.HasNPC(2)
	case 26607:
		return atIssuer()
	case 26608:
		if !accept {
			return p.Town == catalog.Ascension567Town && p.Area == 0 && s.HasNPC(400001914)
		}
		return atIssuer()
	case 26609:
		// The journal offers 登仙前夜 immediately after the courier hands
		// both cups to 914 in the outer room. Only acceptance may happen
		// there. Its actual meet/finish target remains 913 in the inner room.
		if accept && p.Town == catalog.Ascension567Town && p.Area == 0 {
			return s.HasNPC(400001914)
		}
		return atIssuer()
	}
	return false
}

// The 56.7 journal polls C33(reason 0x10) while walking between rooms.
// Echo only outstanding, accepted objectives. A poll cannot advance them.
func (s *Session) ascensionWalkPoll567(id uint32, body []byte) ([]Packet, bool, error) {
	if id != 26608 && id != 26609 || len(body) != 16 || binary.LittleEndian.Uint32(body[4:]) != 0x10 ||
		!s.atAscension567(id, true) || s.atAscension567(id, false) {
		return nil, false, nil
	}
	states, err := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if err != nil {
		return nil, true, err
	}
	for _, state := range states {
		if uint32(state.ID) == id && state.Status == "accepted" && state.Remaining > 0 {
			ack := binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16([]byte{1}, state.ID), state.Remaining)
			return []Packet{{"ascension_walk_pending", 1, 33, ack}}, true, nil
		}
	}
	return nil, false, nil
}

func (s *Session) ascensionHandoff567(out []Packet) []Packet {
	if s.Role.ID <= 0 || s.Role.ID >= 65535 {
		return out
	}
	notice, err := gamewire.SystemNotice(uint16(s.Role.ID), "已接取「登仙前夜」。请通过区域传送门返回司天鉴，找清虚子·明渊完成任务。")
	if err != nil {
		return out
	}
	return append(out, Packet{"ascension_handoff_guide", 0, 12, notice})
}

func (s *Session) checkAscension567(op uint16, d catalog.QuestDefinition) error {
	if op == 32 {
		if s.InDungeon {
			return fmt.Errorf("请离开剧情地图后再放弃任务。")
		}
		return nil
	}
	if d.ID == 26606 && op != 31 {
		return fmt.Errorf("请先在登仙录剧情地图完成剧情。")
	}
	if !s.atAscension567(d.ID, op == 31) {
		return fmt.Errorf("请在登仙录任务指定的 NPC 处操作。")
	}
	ctx := context.Background()
	src := s.Catalog.Source.Checksum
	if op == 31 && d.ID == 26608 {
		ok, err := s.Store.Ascension567CanContinue(ctx, s.Role.ID, src)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("请使用领取任务物品的角色继续登仙录剧情。")
		}
	}
	// The normal progress writer is intentionally a no-op for absent rows.
	// Do not acknowledge NPC polls as successful without an accepted quest.
	if op == 33 {
		qs, err := s.Store.Quests(ctx, s.Role.ID, src)
		if err != nil {
			return err
		}
		for _, q := range qs {
			if uint32(q.ID) == d.ID && q.Status == "accepted" {
				return nil
			}
		}
		return fmt.Errorf("请先接取登仙录任务。")
	}
	return nil
}

// AscensionScenePending567 permits a retry after disconnect or retreat. This
// reads the account-projected quest state without starting or advancing it.
func (s *Session) AscensionScenePending567() (bool, error) {
	if s == nil || s.Catalog == nil || s.Store == nil || s.Role.ID <= 0 {
		return false, nil
	}
	d := s.Catalog.Quests[26606]
	if !d.Ascension567Active() || d.Kind != "[look cinematic]" || !objective(d) || uint32(s.Role.Level) < d.MinimumLevel {
		return false, nil
	}
	qs, err := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if err != nil {
		return false, err
	}
	for _, q := range qs {
		if q.ID == 26606 {
			return q.Status == "accepted", nil
		}
	}
	return false, nil
}

// CompleteAscensionScene567 is called only by the owner of 400002429 when
// scene 400000092 has finished. Ordinary C33/C34 and map clears never write
// this objective. A failed settlement leaves the accepted quest retryable.
func (s *Session) CompleteAscensionScene567() ([]Packet, error) {
	pending, err := s.AscensionScenePending567()
	if err != nil {
		return nil, err
	}
	if !pending || !s.InDungeon || s.World == nil || s.World.Transient || s.World.Role.ID != s.Role.ID ||
		s.World.Position.Town != 38 || s.World.Position.Area != 1 || !s.HasNPC(2) {
		return nil, fmt.Errorf("登仙录剧情地图任务未在进行中。")
	}
	ctx := context.Background()
	if err = s.Store.ProgressQuest(ctx, s.Role.ID, 26606, s.Catalog.Source.Checksum); err != nil {
		return nil, err
	}
	return s.finishQuest(ctx, 26606, s.Catalog.Quests[26606], nil)
}
