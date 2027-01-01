package gamewire

// legacyCompactDisplayField lists only fields observed in the imported C# save.
// Mapped fields c5, cb and d0 are projected by EquipmentDetailSection. The
// other audited fields remain compatibility fallback, not a claim that their
// effects are implemented. Full inventory rows and saved states are unchanged.
// Unrelated and untrusted unknown fields still fail closed.
func legacyCompactDisplayField(slot uint16, off int) bool {
	switch off {
	case 154, 155:
		return slot == 21
	case 197:
		return slot == 12 || slot >= 14 && slot <= 18 || slot >= 38 && slot <= 45
	case 203:
		return slot == 21 || slot == 22 || slot == 23 || slot == 25
	case 208, 209, 210, 211:
		return slot == 12
	}
	return false
}
