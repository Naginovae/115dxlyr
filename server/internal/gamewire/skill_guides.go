package gamewire

import (
	"encoding/binary"
	"fmt"
	"slices"
)

// C1532 is a count followed by (reserved byte, skill id, delta) records.
// The transport has already been decoded and may retain alignment bytes.
func DecodeSkillGuidesCN(body []byte) (map[uint16]byte, error) {
	if len(body) < 8 || len(body) > 1040 || len(body)%8 != 0 || body[0] == 0 {
		return nil, fmt.Errorf("invalid C1532 envelope")
	}
	end := 1 + int(body[0])*4
	if end > len(body) || len(body) > end+16 {
		return nil, fmt.Errorf("invalid C1532 size")
	}
	changes := make(map[uint16]byte, int(body[0]))
	for i := 1; i < end; i += 4 {
		id := binary.LittleEndian.Uint16(body[i+1:])
		if body[i] != 0 || body[i+3] == 0 || changes[id] != 0 {
			return nil, fmt.Errorf("invalid C1532 entry for skill %d", id)
		}
		changes[id] = body[i+3]
	}
	return changes, nil
}

// N1485 restores a sorted, per-character list of shown counts. Even an
// empty list must reset the previous character's counters on selection.
func SkillGuideSnapshotCN(counts map[uint16]byte) ([]byte, error) {
	if len(counts) > 255 {
		return nil, fmt.Errorf("too many skill guides")
	}
	ids := make([]uint16, 0, len(counts))
	for id, n := range counts {
		if n == 0 || n > 5 {
			return nil, fmt.Errorf("invalid guide counter for skill %d", id)
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	body := make([]byte, (1+len(ids)*3+15)&^15)
	body[0] = byte(len(ids))
	for i, id := range ids {
		binary.LittleEndian.PutUint16(body[1+3*i:], id)
		body[3+3*i] = counts[id]
	}
	return body, nil
}
