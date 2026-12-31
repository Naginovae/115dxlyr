package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"
)

// ConquestRewardPackets projects the rewards already committed to the solo
// character. N35 has an 8-seat free-card section. Seat zero always starts
// with one currency row, even when only items were awarded.
func ConquestRewardPackets(actor uint16, elapsed uint32, items []LegionReward) ([]RaidPacket, error) {
	if actor == 0 || actor == math.MaxUint16 {
		return nil, fmt.Errorf("invalid conquest reward actor")
	}
	put32 := binary.LittleEndian.PutUint32
	var b []byte
	if len(items) == 0 {
		b = make([]byte, 281)
		put32(b[265:], math.MaxUint32)
		put32(b[277:], math.MaxUint32)
	} else {
		base := OrderClearReward(0, 0)
		b = base[:169:169]
		var gold uint64
		for _, reward := range items {
			if reward.Quantity == 0 || reward.Item == math.MaxUint32 {
				return nil, fmt.Errorf("invalid conquest reward")
			}
			if reward.Item <= 1 {
				gold += uint64(reward.Quantity)
				if gold > math.MaxUint32 {
					return nil, fmt.Errorf("conquest gold overflow")
				}
				continue
			}
			if b[139] == math.MaxUint8 {
				return nil, fmt.Errorf("too many conquest reward cards")
			}
			b[139]++
			b = binary.LittleEndian.AppendUint32(b, reward.Item)
			b = binary.LittleEndian.AppendUint32(b, reward.Quantity)
			b = append(b, make([]byte, 21)...)
		}
		put32(b[144:], uint32(gold))
		b = append(b, base[169:]...)
	}
	return []RaidPacket{{0, 34, OrderPlayResult(actor, elapsed)}, {0, 35, b}}, nil
}

func isConquestReward(body []byte) bool {
	if len(body) == 281 {
		// The tutorial's 281-byte reply does not have the two empty
		// ranking sentinels. Leave its existing framing untouched.
		return binary.LittleEndian.Uint32(body[265:]) == math.MaxUint32 &&
			binary.LittleEndian.Uint32(body[277:]) == math.MaxUint32
	}
	return len(body) > 373 && len(body) == 344+29*int(body[139])
}

// The cards were committed with the clear. C71 and its C1426 alias
// acknowledge a free selection without claiming or rolling anything.
func ConquestCardPackets(id uint16) []RaidPacket {
	switch id {
	case 69:
		return []RaidPacket{{1, 69, OrderCardAck(69)}}
	case 70:
		out := []RaidPacket{{1, 70, OrderCardAck(70)}}
		for range 2 {
			closed := make([]byte, 16)
			closed[0] = 9
			out = append(out, RaidPacket{0, 261, closed})
		}
		return out
	case 71, 1426:
		return []RaidPacket{{1, 71, TutorialEmptyCards()}}
	default:
		return nil
	}
}
