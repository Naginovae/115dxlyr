package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"time"
)

// Original C# town entity State[39:55] is a fixed, NUL-padded GBK field.
// The 56.7 actor expansion only inserts bytes at 183, after this state.
func WithExplorerName567(body, name []byte) ([]byte, error) {
	if !IsEntry565ActorBasic(body) {
		return nil, fmt.Errorf("invalid explorer name actor profile")
	}
	const width = 16
	n := 0
	for n < len(name) && n < width {
		b := name[n]
		if b < 0x80 {
			if b < 0x20 || b == 0x7f {
				return nil, fmt.Errorf("invalid explorer name byte")
			}
			n++
			continue
		}
		if b < 0x81 || b > 0xfe || n+1 >= len(name) {
			return nil, fmt.Errorf("invalid explorer name GBK")
		}
		k := name[n+1]
		if k < 0x40 || k == 0x7f || k > 0xfe {
			return nil, fmt.Errorf("invalid explorer name GBK trail")
		}
		if n+2 > width {
			break
		}
		n += 2
	}
	out := append([]byte(nil), body...)
	clear(out[5+39 : 5+55])
	copy(out[5+39:5+55], name[:n])
	return out, nil
}
func DisplayEffectRoster567(value byte) (byte, error) {
	switch value {
	case 0:
		return 0, nil
	case 1:
		return 2, nil
	case 2:
		return 0x20, nil
	case 3:
		return 0x40, nil
	default:
		return 0, fmt.Errorf("invalid display effect")
	}
}

// Old 1.1.0 scene notification shape. Integration remains explicit opt-in
// until the matching 56.7 client acknowledges this notification.
func DisplayEffectNotice567(actor uint16, value byte) ([]byte, error) {
	if actor == 0 || actor == 0xffff {
		return nil, fmt.Errorf("invalid actor")
	}
	flags := map[byte]byte{0: 0x81, 1: 0x83, 2: 0xa1, 3: 0xc1}[value]
	if flags == 0 {
		return nil, fmt.Errorf("invalid display effect")
	}
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b, actor)
	b[2] = flags
	return b, nil
}
func ParseTitleAnimation567(b []byte) (uint32, error) {
	if len(b) != 8 && len(b) != 4 {
		return 0, fmt.Errorf("unsupported title animation request")
	}
	for _, v := range b[4:] {
		if v != 0 {
			return 0, fmt.Errorf("unknown title animation request extension")
		}
	}
	id := binary.LittleEndian.Uint32(b)
	if id == ^uint32(0) {
		return 0, fmt.Errorf("invalid title animation")
	}
	return id, nil
}
func TitleAnimationReply567(id uint32) []byte {
	b := make([]byte, 8)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:5], id)
	return b
}

// Native NameTagCn115.Entity: fixed item/expiry fields immediately before
// the creature area. The matching V7 creature writer already validates
// tail[8]==0 and reads its variable field at31. Do not overwrite modifiers.
func withNameTagTail567(tail []byte, items []characters.Item) ([]byte, error) {
	var id, expiry uint32
	for _, it := range items {
		if it.Space != 3 || it.Slot != 30 {
			continue
		}
		if id != 0 || it.Template == 0 {
			return nil, fmt.Errorf("invalid name decoration slot")
		}
		row := StoredItemRecord(it)
		id = it.Template
		expiry = binary.LittleEndian.Uint32(row[56:60])
	}
	if id == 0 {
		return tail, nil
	}
	if len(tail) < 17 || tail[8] != 0 {
		return nil, fmt.Errorf("unsupported name decoration suffix")
	}
	out := append([]byte(nil), tail...)
	if expiry != 0 && int64(expiry) <= time.Now().Unix() {
		id = 0
		expiry = 0
	}
	binary.LittleEndian.PutUint32(out[9:13], id)
	binary.LittleEndian.PutUint32(out[13:17], expiry)
	return out, nil
}
