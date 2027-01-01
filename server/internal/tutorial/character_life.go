package tutorial

import (
	"context"
	"errors"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Every paid legion encounter has its own coin budget and receipt key.
// A regular raid has no legionLife and keeps its original revival rules.
type legionLife struct {
	limit, used   int
	waitForPhase  bool
	worldBossWipe bool
	hpMultiplier  byte
	baseHP        map[uint32]uint64
}

// RaidCoinsUsed counts successful revivals in this scene, not requests.
func (s *Session) RaidCoinsUsed() int {
	if s.legion == nil {
		return 0
	}
	return s.legion.used
}

// World boss donor gives 64 revivals and a ten-second wipe grace even if coins remain.
func (s *Session) SetWorldBossLife(run string, limit int) {
	s.SetLegionLife(run, limit, false)
	if s.legion != nil {
		s.legion.worldBossWipe = true
	}
}
func (s *Session) SetLegionLife(run string, limit int, waitForPhase bool) {
	if s.Raid && s.Active && !s.Loaded && s.legion == nil && run != "" && limit >= 0 {
		s.Run = run
		s.legion = &legionLife{limit: limit, waitForPhase: waitForPhase}
	}
}

// LegionDefeatAt becomes nonzero only after all permitted revives have
// been used. A pending phase transition can delay a wipe for ten seconds.
func (s *Session) LegionDefeatAt() time.Time {
	if s.PlayerDead() && s.Raid && s.legion != nil && !s.RaidRoomCleared && s.life.mapID == s.Room.ID {
		return s.life.returnAt
	}
	return time.Time{}
}

// RaidReviveBudget belongs to the paid run, not an individual map or retry.
type RaidReviveBudget struct{ Limit, Used int }

func (s *Session) SetRaidReviveBudget(b *RaidReviveBudget) {
	if s != nil && s.Raid && s.Active && s.legion == nil && b != nil && b.Limit >= -1 {
		s.raidRevive = b
	}
}
func (s *Session) HandleRaidTagDeath(sequence uint16, request []byte) bool {
	if s == nil || s.raidRevive == nil || !s.Raid || !s.Active || !s.Loaded || s.Completed || s.RaidRoomCleared || s.ResultPackets != nil || s.Actor == 0 || s.Actor == 65535 || s.Role != int64(s.Actor) || s.Room.ID == 0 || (len(request) != 1 && len(request) != 8) {
		return false
	}
	for _, x := range request {
		if x != 0 {
			return false
		}
	}
	life := &s.life
	if life.generation != 0 && int16(sequence-life.sequence) <= 0 {
		return true
	}
	if life.dead {
		life.sequence = sequence
		return true
	}
	if life.generation == ^uint32(0) {
		return false
	}
	*life = playerLife{dead: true, generation: life.generation + 1, mapID: s.Room.ID, sequence: sequence}
	return true
}

type playerLife struct {
	dead              bool
	hasPosition       bool
	generation        uint32
	mapID             uint32
	x, y              uint16
	sequence          uint16
	returnAt          time.Time
	purchaseAt        time.Time
	purchaseSeq       uint16
	purchaseConfirmed bool
	purchaseUsed      bool
}

func (s *Session) PlayerDead() bool { return s != nil && s.Active && s.life.dead }

// RaidExitLife restores the participant only as part of leaving a battle.
// Preparing the notification cannot heal a player if the transition fails.
func (s *Session) RaidExitLife() []byte {
	if !s.PlayerDead() || !s.Raid || s.life.mapID != s.Room.ID || !s.life.hasPosition {
		return nil
	}
	return gamewire.CharacterLifeState(s.Actor, true, s.life.x, s.life.y)
}

// Solo recovery belongs to one death in one ordinary room. Re-entering
// the dungeon, changing rooms, clearing it or reviving cancels the timer.
func (s *Session) soloDeath() bool {
	return s.PlayerDead() && s.Normal && !s.Raid && !s.Odyssey && !s.Training && s.Dungeon.ID != catalog.Destiny3DungeonID && s.Loaded &&
		s.Actor != 0 && int64(s.Actor) == s.Role && !s.Completed && s.ResultPackets == nil && s.Room.ID == s.life.mapID
}

const SoloDeathTimeout = 30 * time.Second

func (s *Session) RevivalPurchaseReplay(sequence uint16) bool {
	return s != nil && s.life.purchaseConfirmed && sequence == s.life.purchaseSeq
}

func (s *Session) DeathDeadline() time.Time {
	if !s.soloDeath() {
		return time.Time{}
	}
	if !s.life.purchaseAt.IsZero() {
		return s.life.purchaseAt
	}
	return s.life.returnAt
}

// Only the single coin offered by the death dialog can request this
// fallback. A normal CMD41 or a return to town always takes precedence.
func (s *Session) CanBuyRevival(sequence uint16) bool {
	if !s.soloDeath() || s.life.purchaseConfirmed || s.Store == nil || s.Run == "" ||
		int16(sequence-s.life.sequence) <= 0 {
		return false
	}
	allowed, free := s.Dungeon.Revival(s.Room)
	return allowed && !free
}

// Called only after the shop has delivered one coin. Some CN clients
// send only CMD64, then heartbeats, without following up with CMD41.
func (s *Session) PurchasedRevival(sequence uint16, now time.Time) {
	if s.CanBuyRevival(sequence) {
		s.life.purchaseConfirmed = true
		s.life.purchaseSeq = sequence
		s.life.purchaseAt = now.Add(2 * time.Second)
	}
}

// RecoverDeath never buys an item. It uses a coin already delivered by
// the shop or reports that the caller should perform an ordinary return.
func (s *Session) RecoverDeath(now time.Time) (packets []Packet, returnToTown bool, err error) {
	at := s.DeathDeadline()
	if at.IsZero() || now.Before(at) {
		return nil, false, nil
	}
	if s.life.purchaseAt.IsZero() {
		return nil, true, nil
	}
	s.life.purchaseAt = time.Time{}
	packets, err = s.revive(s.life.purchaseSeq, true)
	if len(packets) > 0 && packets[0].ID == 41 {
		packets = packets[1:] // No CMD41 was received.
	}
	return packets, false, err
}

// Exit must invalidate all in-room actions, including a pending resurrection.
// The town origin is held by the separate world session.
func (s *Session) Exit() {
	s.Active, s.Loaded, s.Gate = false, false, false
	s.life = playerLife{}
}

func (s *Session) lifeState() Packet {
	name := "player_death"
	if !s.life.dead {
		name = "player_revived"
	}
	return Packet{name, 0, 32, gamewire.CharacterLifeState(s.Actor, !s.life.dead, s.life.x, s.life.y)}
}

func (s *Session) reviveDenied(message string) []Packet {
	out := []Packet{{"player_revive_refused", 1, 41, gamewire.ReviveFailure()}}
	if message != "" {
		if b, err := gamewire.SystemNotice(s.Actor, message); err == nil {
			out = append(out, Packet{"player_revive_notice", 0, 12, b})
		}
	}
	return out
}

// HandleLife processes only the selected actor on a loaded map. Sequence is
// the client's 16-bit frame sequence. A repeated request must not revive the
// next death or charge another coin, even at the same pair of coordinates.
func (s *Session) HandleLife(cmd, sequence uint16, request []byte) ([]Packet, error) {
	return s.HandleLifeAt(cmd, sequence, request, time.Now())
}

// HandleLifeAt keeps death deadlines on the same clock as the encounter.
func (s *Session) HandleLifeAt(cmd, sequence uint16, request []byte, now time.Time) ([]Packet, error) {
	if cmd != 40 && cmd != 41 {
		return nil, fmt.Errorf("unknown life command %d", cmd)
	}
	if s == nil || !s.Active || !s.Loaded || s.Completed || s.RaidRoomCleared || s.ResultPackets != nil || s.Actor == 0 || s.Actor == 0xffff || s.Role != int64(s.Actor) || s.Room.ID == 0 {
		return nil, fmt.Errorf("life request outside owned active room")
	}
	life := &s.life
	if cmd == 40 {
		x, y, err := gamewire.DeathPosition(request)
		if err != nil {
			return nil, err
		}
		if life.generation != 0 && int16(sequence-life.sequence) <= 0 {
			return nil, nil
		}
		if !life.dead {
			if life.generation == ^uint32(0) {
				return nil, fmt.Errorf("death count exceeded")
			}
			*life = playerLife{dead: true, generation: life.generation + 1, mapID: s.Room.ID, x: x, y: y, sequence: sequence, hasPosition: true}
			if s.soloDeath() {
				life.returnAt = now.Add(SoloDeathTimeout)
			} else if s.Raid && s.legion != nil && s.legion.worldBossWipe {
				life.returnAt = now.Add(10 * time.Second)
			} else if s.Raid && s.legion != nil && s.legion.used >= s.legion.limit {
				life.returnAt = now.Add(time.Second)
				if s.legion.waitForPhase {
					life.returnAt = now.Add(10 * time.Second)
				}
			}
		}
		if !life.hasPosition {
			life.x, life.y, life.hasPosition, life.sequence = x, y, true, sequence
		}
		// Re-announcing a death never changes its coordinates or charge key.
		return []Packet{s.lifeState()}, nil
	}

	actor, err := gamewire.ReviveTarget(request)
	if err != nil || actor != s.Actor || life.generation == 0 || life.mapID != s.Room.ID {
		return s.reviveDenied(""), nil
	}
	if !life.dead && (sequence == life.sequence || life.purchaseUsed && int16(sequence-life.sequence) > 0) {
		// A delayed CMD41 may follow a completed purchase fallback. Just
		// acknowledge it. Replaying N32 would heal a fighting character.
		ack := Packet{"player_revive_ack", 1, 41, gamewire.ReviveSuccess(s.Actor)}
		if life.purchaseUsed || s.legion != nil || s.raidRevive != nil {
			return []Packet{ack}, nil
		}
		return []Packet{s.lifeState(), ack}, nil
	}
	if !life.dead || int16(sequence-life.sequence) <= 0 || s.legion != nil && s.legion.worldBossWipe && !life.returnAt.IsZero() && !now.Before(life.returnAt) {
		return s.reviveDenied(""), nil
	}
	return s.revive(sequence, false)
}

func (s *Session) revive(sequence uint16, purchased bool) ([]Packet, error) {
	allowed, free := s.Dungeon.Revival(s.Room)
	if s.Dungeon.ID == catalog.Destiny3DungeonID && s.destiny3LifeEnabled {
		allowed = s.destiny3LifeUsed < s.destiny3Lives && !purchased
		free = true
	}
	if s.Training {
		allowed, free = true, true
	}
	if s.Raid {
		allowed = !purchased && (s.legion != nil && s.legion.used < s.legion.limit || s.raidRevive != nil && (s.raidRevive.Limit < 0 || s.raidRevive.Used < s.raidRevive.Limit))
		free = false
	}
	if !allowed {
		return s.reviveDenied("当前房间无法使用复活币，请选择返回。"), nil
	}
	var update *Packet
	if !free && !s.Odyssey {
		if s.Store == nil || s.Run == "" {
			return nil, fmt.Errorf("revive owner missing")
		}
		receipt, err := s.Store.SpendReviveCoin(context.Background(), s.Role, s.Run, s.life.generation)
		if errors.Is(err, characters.ErrNoReviveCoin) {
			return s.reviveDenied("复活币不足，请选择返回城镇。未扣除点券。"), nil
		}
		if err != nil {
			return nil, err
		}
		if receipt.Charged {
			if s.raidRevive != nil {
				s.raidRevive.Used++
			}
			update = &Packet{"revive_coin_updated", 0, 14, gamewire.ReviveCoinUpdate(receipt.Remaining)}
		}
	}
	if s.legion != nil {
		s.legion.used++
	}
	if s.Dungeon.ID == catalog.Destiny3DungeonID && s.destiny3LifeEnabled {
		s.destiny3LifeUsed++
	}
	s.life.dead, s.life.sequence, s.life.purchaseUsed = false, sequence, purchased
	var packets []Packet
	if s.life.hasPosition {
		packets = append(packets, s.lifeState())
	}
	if !purchased {
		packets = append(packets, Packet{"player_revive_ack", 1, 41, gamewire.ReviveSuccess(s.Actor)})
	}
	if update != nil {
		packets = append(packets, *update)
	}
	return packets, nil
}

// C41 is the already-supported native revival packet. Only the verified
// account extra lives can be spent; never use normal coins in the III event.
// Default disabled until client-local vs server-assisted revival is verified.
func (s *Session) EnableDestiny3Life567(extra uint32) error {
	if s.Dungeon.ID != catalog.Destiny3DungeonID || !s.Active || s.Loaded || extra > 3 || s.destiny3LifeEnabled {
		return fmt.Errorf("invalid destiny III event life budget")
	}
	s.destiny3LifeEnabled = true
	s.destiny3Lives = extra
	return nil
}
