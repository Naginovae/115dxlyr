package main

import "dnflocal/internal/characters"

// Accept only the ordinary avatar inventory and worn-avatar addresses in a
// loaded local dungeon. All other equipment, vault and creature requests still
// go to the original dungeon handler and remain subject to its restrictions.
func dungeonAvatarMove567(plain []byte) bool {
	move, err := characters.DecodeBagMove(plain)
	if err != nil || move.Amount > 1 {
		return false
	}
	avatarEndpoint := func(space byte, slot uint16) bool {
		return space == 1 || (space == 3 && slot < 12)
	}
	return avatarEndpoint(move.FromSpace, move.FromSlot) && avatarEndpoint(move.ToSpace, move.ToSlot) &&
		(move.FromSpace == 1 || move.ToSpace == 1)
}

// During combat the authoritative per-slot and clone-source packets still
// follow the committed transaction. The old town full-body packets would
// overwrite the live scene model, so the caller sends one fresh mode1 and
// one resolved mode0 after those inventory deltas.
func dungeonAvatarMoveFrames567(frames []entryPacket) []entryPacket {
	var out []entryPacket
	for _, p := range frames {
		switch p.Name {
		case "avatar_slot_updated", "migrated_avatar_bag", "migrated_avatar_source_positions":
			out = append(out, p)
		}
	}
	return out
}
