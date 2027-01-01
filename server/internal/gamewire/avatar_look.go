package gamewire

import (
	"encoding/binary"

	"dnflocal/internal/characters"
)

// CN NOTI1437 uses a shared index: twelve worn parts, then the avatar
// inventory. Always send all twelve pairs, including cleared parts.
func AvatarSourcePositions(items []characters.Item, clearEmpty bool) []byte {
	const parts = 12
	var b [1 + 3*parts]byte
	b[0] = parts
	for i := range parts {
		b[1+i*3] = byte(i)
		binary.LittleEndian.PutUint16(b[2+i*3:], 0xffff)
	}
	found := false
	for _, it := range items {
		if it.Space != 3 || it.Slot >= parts || it.AvatarLook == nil || it.AvatarLook.Template == 0 || it.AvatarLook.Slot >= 0xffff-parts {
			continue
		}
		binary.LittleEndian.PutUint16(b[2+it.Slot*3:], parts+it.AvatarLook.Slot)
		found = true
	}
	if !found && !clearEmpty {
		return nil
	}
	return b[:]
}

func AvatarMoveAck(m characters.BagMove) []byte {
	body := ItemMoveAck(m.FromSpace, m.FromSlot, m.ToSpace, m.ToSlot)
	if m.ClearAppearance {
		body[15] = 1
	}
	return body
}
