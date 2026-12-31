package catalog

// Revival belongs to the current physical map, including a layered map.
// Unknown maps must never authorize a debit.
func (d Dungeon) Revival(room Room) (allowed, free bool) {
	if room.ID == 0 || len(room.Source.Cells) == 0 || d.ID == DestinyDungeonID || d.ID == Destiny3DungeonID {
		return false, false
	}
	if hasSection(d.Source.Cells, "[auto revival dungeon]") {
		return true, true
	}
	return !hasSection(room.Source.Cells, "[disable rebirth]"), false
}
