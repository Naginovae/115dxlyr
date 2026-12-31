package gamewire

import (
	"encoding/binary"
	"fmt"
)

type Destiny3Combat [16]byte

func PackDestiny3Combat(attributes map[string]float32) (Destiny3Combat, error) {
	stats, err := PackedStats(attributes)
	if err != nil {
		return Destiny3Combat{}, err
	}
	return Destiny3Combat(stats), nil
}

// Apply runs on a channel-stamped copy of a full N2 detail.
// Leave equipment, skill pages, resistances, temporary speed and bag weights
// intact. The trial has no server-spawned combat waves to adjust via N29.
func (combat Destiny3Combat) Apply(body []byte) error {
	if !IsEntry565ActorDetail(body) || combat == (Destiny3Combat{}) {
		return fmt.Errorf("invalid destiny III actor detail")
	}
	const offset = actorDetail565CombatLengthOffset + 4
	copy(body[offset:offset+len(combat)], combat[:])
	return nil
}

// DecodeDestiny3Entry validates C1944. The 56.5.15 client sends no fields
// here. In particular the server must obtain the dungeon from the event.
func DecodeDestiny3Entry(body []byte) error {
	if len(body) != 0 {
		return fmt.Errorf("unexpected destiny III entry payload (%d bytes)", len(body))
	}
	return nil
}

// Destiny3EntryReply is the S1944 success body. The first four bytes after
// the status are reserved. Each phase has one raw (grid, preset) pair.
func Destiny3EntryReply(boards [5][2]byte) []byte {
	b := make([]byte, 15)
	b[0] = 1
	for i, board := range boards {
		copy(b[5+2*i:], board[:])
	}
	return b
}

// DecodeDestiny3Node reads a padded C1945. Phase and node are zero-based.
// Byte 0 is unspecified. Byte 7 indicates membership in a list of marked
// nodes built when the board loads. A marked node is not a replay. The
// client counters are not authoritative for rewards.
func DecodeDestiny3Node(b []byte) (phase, node int, marked bool, err error) {
	if len(b) != 16 || binary.LittleEndian.Uint32(b[12:]) != 0 {
		return 0, 0, false, fmt.Errorf("invalid destiny III node size or padding")
	}
	if b[1] >= 5 || b[2] >= 16 || b[7] > 1 {
		return 0, 0, false, fmt.Errorf("invalid destiny III node report")
	}
	return int(b[1]), int(b[2]), b[7] == 1, nil
}

// DecodeDestiny3Result reads the zero-based phase in C1895. The second
// word and any frame padding must be zero.
func DecodeDestiny3Result(b []byte) (phase int, err error) {
	if len(b) != 8 && len(b) != 16 {
		return 0, fmt.Errorf("invalid destiny III result length %d", len(b))
	}
	p := binary.LittleEndian.Uint32(b)
	if p >= 5 || binary.LittleEndian.Uint32(b[4:]) != 0 ||
		len(b) == 16 && binary.LittleEndian.Uint64(b[8:]) != 0 {
		return 0, fmt.Errorf("invalid destiny III result report")
	}
	return int(p), nil
}

// C2501 carries a single choice. C2502 is a two-byte report (the first
// byte is unspecified, the second is the completed group of three waves).
// C2503 sends a zero byte and expects two bytes after the status.
func DecodeDestiny3Endless(op uint16, b []byte) (byte, error) {
	if len(b) != 8 && len(b) != 16 {
		return 0, fmt.Errorf("invalid destiny III C%d length %d", op, len(b))
	}
	size, value := 1, b[0]
	switch op {
	case 2501:
		if value > 1 {
			return 0, fmt.Errorf("invalid destiny III continuation")
		}
	case 2502:
		size, value = 2, b[1]
		if value == 0 {
			return 0, fmt.Errorf("invalid destiny III floor")
		}
	case 2503:
		if value != 0 {
			return 0, fmt.Errorf("invalid destiny III endless result")
		}
	default:
		return 0, fmt.Errorf("unrecognized destiny III command %d", op)
	}
	for _, pad := range b[size:] {
		if pad != 0 {
			return 0, fmt.Errorf("invalid destiny III C%d padding", op)
		}
	}
	return value, nil
}

// Destiny3ResultReply is S1895, not the older event's N2047. Its 57-byte
// result follows the success flag and includes a sixth, optional reward
// slot and one trailing zero byte.
func Destiny3ResultReply(completed int, earned uint32, rewards [5][2]uint32) []byte {
	b := make([]byte, 58)
	b[0] = 1
	put := binary.LittleEndian.PutUint32
	put(b[1:], uint32(completed))
	put(b[5:], earned)
	const empty = 0xffffffff
	for i, pair := range rewards {
		id, count := pair[0], pair[1]
		if id == 0 || id == empty || count == 0 {
			id, count = empty, 0
		}
		put(b[9+8*i:], id)
		put(b[13+8*i:], count)
	}
	put(b[49:], empty)
	return b
}

// DecodeDestiny3Choice reads the 16-byte C1897 report. Keep the four words
// opaque until their meaning is verified. These are not clear or loot claims.
func DecodeDestiny3Choice(body []byte) ([4]uint32, error) {
	var words [4]uint32
	if len(body) != 4*len(words) {
		return words, fmt.Errorf("invalid destiny III choice length %d", len(body))
	}
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(body[4*i:])
	}
	return words, nil
}
