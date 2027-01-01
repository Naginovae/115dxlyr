package gamewire

import (
	"encoding/binary"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

// MigratedWeaponImprint567 identifies the original C# engraving coupon in an
// imported equipment's intact 212-byte state at offset +208. Current saves
// retain it and native PVF confirms the rule. It does not project an unknown
// actor-basic field or invent a 56.7 town outline mapping. No bytes changed.
func MigratedWeaponImprint567(item characters.Item, def catalog.Item, rules catalog.WeaponImprints567) (catalog.WeaponImprintRule567, bool) {
	var empty catalog.WeaponImprintRule567
	if item.ID <= 0 || item.Template == 0 || def.ID != item.Template || len(item.State) != 212 || binary.LittleEndian.Uint32(item.State[2:6]) != item.Template {
		return empty, false
	}
	ticket := binary.LittleEndian.Uint32(item.State[208:212])
	r, ok := rules[ticket]
	if !ok || !r.Eligible(def) {
		return empty, false
	}
	return r, true
}
