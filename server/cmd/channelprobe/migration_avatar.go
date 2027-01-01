package main

import (
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
)

// Validated against the PVF part type and both original owned item instances.
func validMigratedAvatarLook(i characters.Item) uint32 {
	if i.AvatarLook == nil || i.Space != 3 || i.Slot >= 12 {
		return 0
	}
	base, bc, b := cloneAvatarClassifier(i.Template)
	look, lc, l := cloneAvatarClassifier(i.AvatarLook.Template)
	if !b || !l || !bc || lc || base != look || uint16(base) != i.Slot {
		return 0
	}
	return i.AvatarLook.Template
}
func validatedMigratedLooks(items []characters.Item) []characters.Item {
	out := append([]characters.Item(nil), items...)
	for j := range out {
		if validMigratedAvatarLook(out[j]) == 0 {
			out[j].AvatarLook = nil
		}
	}
	return out
}

// Refresh the current native avatar inventory and original clone source indices.
// The 37-byte source-position packet is the old CN source model, to be verified
// on the matching 56.7 client; actual worn clone and inventory remain unchanged.
func migratedAvatarPackets(items []characters.Item) []entryPacket {
	hasAvatar, hasLegacy := false, false
	for _, i := range items {
		if i.Space == 1 || i.Space == 3 && i.Slot < 12 {
			hasAvatar = true
			_, clone, _ := cloneAvatarClassifier(i.Template)
			hasLegacy = hasLegacy || i.LegacyImported || clone
		}
	}
	if !hasAvatar {
		return nil
	}
	rows := spaceRowsFor(items, 1)
	pos := make([]byte, 37)
	pos[0] = 12
	for s := 0; s < 12; s++ {
		pos[1+3*s] = byte(s)
		binary.LittleEndian.PutUint16(pos[2+3*s:], 0xffff)
	}
	for _, i := range items {
		if validMigratedAvatarLook(i) != 0 {
			binary.LittleEndian.PutUint16(pos[2+3*int(i.Slot):], i.AvatarLook.Slot+12)
		}
	}
	packets := []entryPacket{{"migrated_avatar_bag", 0, 13, gamewire.AvatarInventoryList(0, rows)}}
	if hasLegacy {
		packets = append(packets, entryPacket{"migrated_avatar_source_positions", 0, 1437, pos})
	}
	return packets
}
