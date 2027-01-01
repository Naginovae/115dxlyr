package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

func OrderPickupNotice(object uint32, actor, slot uint16) []byte {
	return append(PickupNotice(object, actor, slot), 0xba, 0x49, 0xc8, 0xe3, 0x3c)
}

func OrderPickupAck() []byte {
	return []byte{1, 0xb2, 0xce, 0x8d, 0x59, 0x40, 0, 0}
}

// On CN the ordinary graph layout includes one empty currency entry.
// All actual abyss rewards were already created as scene objects.
func OrderClearReward(ordinary, bosses uint32) []byte {
	b := make([]byte, 373)
	binary.LittleEndian.PutUint32(b[119:], ordinary)
	binary.LittleEndian.PutUint32(b[131:], bosses)
	binary.LittleEndian.PutUint32(b[206:], ordinary+bosses)
	b[139], b[196], b[230], b[299] = 1, 1, 1, 1
	for i := 352; i <= 368; i++ {
		if i < 356 || i >= 360 {
			b[i] = 0xff
		}
	}
	copy(b[369:], []byte{0x14, 0xc2, 0xf2, 0x37})
	return b
}

func OrderPlayResult(actor uint16, elapsed uint32) []byte {
	b := append(TutorialPlayResult(actor, elapsed), 0x22, 0x49, 0x24, 0x28, 0x44, 0, 0, 0, 0)
	b[6], b[23] = 99, 34
	binary.LittleEndian.PutUint32(b[15:], ^uint32(0))
	binary.LittleEndian.PutUint32(b[27:], ^uint32(0))
	return b
}

func OrderClearNotice(elapsed uint32) []byte {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b, elapsed)
	copy(b[4:], []byte{0xa7, 0x13, 0x77, 0x3f, 0x3f})
	return b
}

// The two owner fields in an abyss drop both identify the solo player.
// The trailing flags retire the special boss even with zero visible items.
func OrderMonsterDrops(entity uint16, scene []SceneItem) []byte {
	b := MonsterDrops(entity, scene)
	for i, item := range scene {
		binary.LittleEndian.PutUint16(b[4+224*i+220:], item.Owner)
	}
	b[len(b)-3], b[len(b)-1] = 0, 1
	return b
}

// OrderNavigation encodes the solo C72 response. Option 5 acknowledges
// the prompt only. Admission is committed on the subsequent C2062.
// Layouts follow Cn115QuestAdventure.OrdinaryNavigation and server.json.
func OrderNavigation(option byte) []byte {
	b := make([]byte, 16)
	b[0], b[1], b[2] = 1, 1, option
	switch option {
	case 0:
		copy(b[3:], []byte{0x04, 0x76, 0x87, 0xc3, 0x38})
	case 1:
		copy(b[3:], []byte{0xcc, 0x29, 0x8e, 0xe2, 0x34})
	case 2, 3:
		if option == 3 {
			b[1] = 2
		}
		copy(b[3:], []byte{0xc5, 0x20, 0x24, 0x76, 0x3f})
	case 5:
	default:
		return nil
	}
	return b
}

// OrderCrossing follows CrossEndkeeperAsync. Difficulty, geometry and
// spawn coordinates are selected by the server from the previous run.
func OrderCrossing(body []byte, dungeon uint32) error {
	switch dungeon {
	case 100005014, 100005067, 100005068, 400002340:
	default:
		return fmt.Errorf("unsupported order dungeon %d", dungeon)
	}
	if len(body) != 48 || body[0] != 0xfe {
		return fmt.Errorf("invalid order crossing request")
	}
	if id := binary.LittleEndian.Uint32(body[1:]); id != 0 && id != dungeon {
		return fmt.Errorf("order crossing target %d differs from dungeon %d", id, dungeon)
	}
	return nil
}

// N2281 precedes the town placement in a seamless re-entry.
func OrderReentryState() []byte {
	b := make([]byte, 26)
	b[1], b[6] = 1, 1
	return b
}

// N23 uses area 255 while at the gate, with the player's saved coordinates
// and the ordinary CN town state. The real area remains in the town session.
func OrderGateArea(actor uint16, town uint32, x, y uint16) []byte {
	b := make([]byte, 32)
	binary.LittleEndian.PutUint16(b, actor)
	binary.LittleEndian.PutUint32(b[2:], town)
	b[6] = 0xff
	binary.LittleEndian.PutUint16(b[10:], x)
	binary.LittleEndian.PutUint16(b[12:], y)
	copy(b[14:], []byte{5, 3, 0x67, 0x0a, 0xc4, 0x8d, 0x3b})
	return b
}

func OrderGateNotice() []byte {
	b := make([]byte, 16)
	copy(b[1:], []byte{0x3e, 0x74, 0x5e, 0x7a, 0x40})
	return b
}

// MenuTayberrsAsync uses the quest selection envelope with its first
// three bytes cleared. C2062 instead sends the ordinary profile's N27.
// Both envelopes come from deploy/config/adventure-protocol.json.
func OrderGateSelection() []byte {
	b := make([]byte, 56)
	b[3], b[21], b[27], b[42] = 1, 1, 1, 1
	copy(b[46:], []byte{0xc6, 0x31, 0x4a, 0x4c, 0x3e})
	return b
}

func OrderReentrySelection() []byte {
	b := make([]byte, 56)
	b[1], b[2], b[3], b[21], b[27], b[42] = 1, 0xc3, 1, 21, 1, 1
	copy(b[46:], []byte{0xd0, 0xca, 0x0d, 0x7a, 0x3c})
	return b
}

// OrderCardAck uses the non-awarding, solo tuner replies from server.json.
// The real fatigue balance is sent separately via N36.
func OrderCardAck(cmd uint16) []byte {
	switch cmd {
	case 69:
		return []byte{1, 0xb2, 0xce, 0x8d, 0x59, 0x40, 0, 0}
	case 70:
		b := make([]byte, 32)
		copy(b, TutorialCardLayout(1))
		copy(b[17:], []byte{0xd9, 0x91, 0xe6, 0x5d, 0x41})
		return b
	case 71:
		b := make([]byte, 40)
		copy(b, TutorialEmptyCards())
		copy(b[33:], []byte{0x9b, 0xa4, 0x36, 0x62, 0x3d})
		return b
	default:
		return nil
	}
}

// N488 is a single GBK dstring following a zero byte.
func OrderNotice(text string) ([]byte, error) {
	return appendMailText([]byte{0}, text, 256)
}

// The CN base configuration has no active omens. Byte 68 changes
// immediately before N31 when the objective has been completed.
func OrderAbyssState(cleared bool) []byte {
	b := make([]byte, 69)
	if cleared {
		b[68] = 1
	}
	return b
}

func OrderAbyssCounter() []byte {
	b := make([]byte, 20)
	b[16] = 10
	return b
}

func orderGradeValid(n int) bool {
	return n >= 40 && n <= 45 || n == 70 || n == 71
}

func OrderAbyssGrade(primer, oath int) []byte {
	if !orderGradeValid(primer) || !orderGradeValid(oath) {
		return nil
	}
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, uint32(primer))
	binary.LittleEndian.PutUint32(b[4:], uint32(oath))
	return b
}

func OrderBoundaryReward(primer, oath, bonus int) []byte {
	grades := OrderAbyssGrade(primer, oath)
	if grades == nil || int(int32(bonus)) != bonus {
		return nil
	}
	return append(binary.LittleEndian.AppendUint32(nil, uint32(bonus)), grades...)
}

// N1363 stores a GBK name of at most 16 bytes, rounded to eight bytes
// with room for a three-byte trailer. Stop before a partial character.
func OrderSettlementName(name string) ([]byte, error) {
	b := make([]byte, 24)
	n, _, err := simplifiedchinese.GBK.NewEncoder().Transform(b[4:20], []byte(name), true)
	if err != nil && err != transform.ErrShortDst {
		return nil, err
	}
	if bytes.IndexByte(b[4:4+n], 0) >= 0 {
		return nil, fmt.Errorf("invalid order settlement character name")
	}
	binary.LittleEndian.PutUint32(b, uint32(n))
	return b[:max(16, (4+n+3+7)&^7)], nil
}

// N2830/N2831 native Endkeeper layouts, matching the existing C# protocol
// and 56.7.15 packet lengths. The state is frozen for the admitted run.
func OrderOmenState(held [4]uint32, cleared bool) []byte {
	b := OrderAbyssState(cleared)
	for i, id := range held {
		binary.LittleEndian.PutUint32(b[4*i:], id)
		if id != 0 && !cleared {
			b[16] = 4
		}
	}
	return b
}
func OrderOmenCounter(held [4]uint32, count uint32) []byte {
	b := make([]byte, 20)
	for i, id := range held {
		binary.LittleEndian.PutUint32(b[4*i:], id)
	}
	binary.LittleEndian.PutUint32(b[16:], count)
	return b
}
