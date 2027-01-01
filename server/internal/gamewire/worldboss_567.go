package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Prior 12/29 self-repair wire reference. The nonzero reply layouts are not
// activated on 56.7.15 until a real client capture validates them.
type WorldBossDamageSync struct {
	Flag           byte
	Dungeon        uint32
	Current, Total uint64
}

func DecodeWorldBossDamage(body []byte) (WorldBossDamageSync, error) {
	if len(body) < 21 || len(body) > 48 {
		return WorldBossDamageSync{}, fmt.Errorf("invalid world boss damage body")
	}
	return WorldBossDamageSync{body[0], binary.LittleEndian.Uint32(body[1:]), binary.LittleEndian.Uint64(body[5:]), binary.LittleEndian.Uint64(body[13:])}, nil
}
func DecodeWorldBossScore(body []byte) (uint64, error) {
	if len(body) < 8 || len(body) > 80 {
		return 0, fmt.Errorf("invalid world boss score body")
	}
	return binary.LittleEndian.Uint64(body), nil
}

// C2353 is the native reward claim (0 record, 1 health), not difficulty selection.
func DecodeWorldBossClaim(body []byte) (uint32, error) {
	if len(body) < 4 || len(body) > 16 {
		return 0, fmt.Errorf("invalid world boss claim body")
	}
	n := binary.LittleEndian.Uint32(body)
	if n > 1 {
		return 0, fmt.Errorf("invalid world boss claim type")
	}
	return n, nil
}
func WorldBossMode(mode uint32) []byte { return binary.LittleEndian.AppendUint32(nil, mode) }
func WorldBossGauge(normalRot uint32, normal uint64, challengeRot uint32, challenge uint64) []byte {
	b := binary.LittleEndian.AppendUint32(nil, normalRot)
	b = binary.LittleEndian.AppendUint64(b, normal)
	b = binary.LittleEndian.AppendUint32(b, challengeRot)
	return binary.LittleEndian.AppendUint64(b, challenge)
}
func WorldBossState(phase, outcome uint32, elapsed int64, coins uint32) []byte {
	b := binary.LittleEndian.AppendUint32(nil, phase)
	b = binary.LittleEndian.AppendUint32(b, outcome)
	b = binary.LittleEndian.AppendUint64(b, uint64(elapsed))
	return binary.LittleEndian.AppendUint32(b, coins)
}
func WorldBossResult(damage uint64, dungeon, elapsed uint32) []byte {
	b := make([]byte, 120)
	binary.LittleEndian.PutUint32(b, dungeon)
	binary.LittleEndian.PutUint32(b[4:], elapsed)
	binary.LittleEndian.PutUint64(b[8:], damage)
	binary.LittleEndian.PutUint64(b[112:], damage)
	return b
}
func WorldBossRecord(mode uint32, best, total, contribution uint64, rank, pop uint32, hasRecord, hasAward bool) []byte {
	b := make([]byte, 38)
	binary.LittleEndian.PutUint32(b, mode)
	binary.LittleEndian.PutUint64(b[4:], best)
	binary.LittleEndian.PutUint64(b[12:], total)
	binary.LittleEndian.PutUint64(b[20:], contribution)
	binary.LittleEndian.PutUint32(b[28:], rank)
	binary.LittleEndian.PutUint32(b[32:], pop)
	if hasRecord {
		b[36] = 1
	}
	if hasAward {
		b[37] = 1
	}
	return b
}

func WorldBossTownInfo(mode uint32, hasNormal, hasChallenge bool) []byte {
	b := make([]byte, 502)
	for i := 0; i < 6; i++ {
		off := i * 0x52
		binary.LittleEndian.PutUint32(b[off+1:], ^uint32(0))
		b[off+5] = 0xff
		binary.LittleEndian.PutUint32(b[off+7:], mode)
	}
	if hasNormal {
		b[492] = 1
	}
	if hasChallenge {
		b[493] = 1
	}
	return b
}

// Exact stage60 C72 result acknowledgement preceding genuine state1 exit.
func IsWorldBossResultAck567(p []byte) bool {
	if len(p) != 16 || p[0] != 2 || p[1] != 2 || p[2] > 1 {
		return false
	}
	for _, b := range p[3:] {
		if b != 0 {
			return false
		}
	}
	return true
}
func WorldBossResultAck567() RaidPacket {
	b := OrderNavigation(2)
	b[1] = 2
	return RaidPacket{1, 72, b}
}
