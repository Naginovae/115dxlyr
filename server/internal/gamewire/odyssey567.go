package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"time"
	"unicode/utf8"
)

// The mode byte is 124 bytes into the variable appearance suffix,
// 13 bytes before the star board. Apply it before the 56.7 header expansion.
func WithOdyssey567(b []byte, role characters.Role) ([]byte, error) {
	if role.Mode != characters.CharacterModeOdyssey {
		return b, nil
	}
	at, e := ActorEmblemOffset567(b)
	if e != nil {
		return nil, e
	}
	if role.ID <= 0 || role.ID >= 65535 || binary.LittleEndian.Uint16(b[183:]) != uint16(role.ID) {
		return b, nil
	}
	out := append([]byte(nil), b...)
	out[at-13] = role.Mode
	return out, nil
}

const odysseyAccountSize = 8 + 50*36

func OdysseyAccount567(rows []characters.Role, now time.Time) ([]byte, error) {
	b := make([]byte, odysseyAccountSize)
	var count, monthly uint32
	for _, r := range rows {
		if r.Mode != characters.CharacterModeOdyssey {
			continue
		}
		if count == 50 {
			break
		}
		name, err := characters.EncodeName(r.Name)
		// Only the journal label has a 29-byte GBK limit. Keep the original
		// roster identity and never cut a multibyte character in half.
		for len(name) >= 30 {
			_, n := utf8.DecodeLastRuneInString(r.Name)
			r.Name = r.Name[:len(r.Name)-n]
			name, err = characters.EncodeName(r.Name)
		}
		if err != nil || len(name) == 0 || r.Level == 0 {
			return nil, fmt.Errorf("invalid Odyssey account role %d", r.ID)
		}
		if t, e := time.Parse(time.RFC3339Nano, r.CreatedAt); e == nil && t.In(now.Location()).Format("2006-01") == now.Format("2006-01") {
			monthly++
		}
		row := b[8+36*count:][:36]
		row[1] = r.Profession
		binary.LittleEndian.PutUint16(row[2:], uint16(r.Level))
		row[4], row[5] = r.Growth, r.Awakening
		copy(row[6:], name)
		count++
	}
	binary.LittleEndian.PutUint32(b, monthly)
	binary.LittleEndian.PutUint32(b[4:], count)
	return b, nil
}

func OdysseyProgress567(done []uint32) ([]byte, error) {
	if len(done) > 70 {
		return nil, fmt.Errorf("Odyssey journal exceeds 70 entries")
	}
	b := make([]byte, 70*4)
	seen := map[uint32]bool{}
	for i, id := range done {
		if id == 0 || seen[id] {
			return nil, fmt.Errorf("invalid Odyssey journal id %d", id)
		}
		seen[id] = true
		binary.LittleEndian.PutUint32(b[4*i:], id)
	}
	return b, nil
}
