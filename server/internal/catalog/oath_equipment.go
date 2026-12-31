package catalog

// IsOathSlot identifies the CN oath page in worn space 3. Do not assign
// primers a single BodySlots entry: each instance may occupy several slots.
func IsOathSlot(slot uint16) bool {
	return slot >= 38 && slot <= 49
}

func IsOathEquipment(item Item) bool {
	return !item.Stackable && (item.Kind == "[primer]" || item.Kind == "[oath]")
}

// OathSlotFits follows Cn115EquipmentSlots.PrimerFits. Rarity 8 primers
// are confined to the last three sockets. A missing rarity must not let
// one of these items through a lower socket.
func OathSlotFits(item Item, slot uint16, level byte) bool {
	if !IsOathEquipment(item) || !IsOathSlot(slot) || level < 115 || int32(level) < item.MinimumLevel {
		return false
	}
	if item.Kind == "[oath]" {
		return slot == 49
	}
	rarity, present, valid := ordinarySingleInt(item.Source.Cells, "[rarity]")
	return present && valid && rarity >= 0 && slot <= 48 && (rarity != 8 || slot >= 46)
}
