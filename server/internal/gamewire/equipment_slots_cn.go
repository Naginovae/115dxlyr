package gamewire

import (
	"fmt"

	"dnflocal/internal/characters"
)

// Earring and creature appearance use separate bytes in the fixed 252-byte
// state. The support and magic stone bits share the byte between combat
// stats and the variable-length worn section.
func SetActorDetailEquipmentSlots565(body []byte, flags byte) error {
	if !IsEntry565ActorDetail(body) {
		return fmt.Errorf("equipment slots: invalid 56.5 actor detail")
	}
	body[5+14] = (flags & characters.SlotAuraAppearance) >> 3
	body[5+15] = (flags & characters.SlotEarring) >> 4
	body[5+16] = (flags & characters.SlotCreatureAppearance) >> 5
	body[ActorDetail565EquipmentOffset-1] = flags & (characters.SlotSupport | characters.SlotMagicStone)
	return nil
}
