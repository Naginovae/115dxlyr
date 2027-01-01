package catalog

import "fmt"

// Exact old self-repair material ledger order. Account-bound ordinary items
// are NOT all shared currencies; only these 17 native pseudo-slots are.
var SharedMaterialIDs = [...]uint32{3033, 3034, 3035, 3036, 3037, 3262, 10100115, 10100116, 10099773, 10099774, 10099775, 10158124, 10361512, 10361513, 10361514, 10361515, 10361516}

const SharedMaterialSpace byte = 36

func SharedMaterialSlot(id uint32) (uint16, bool) {
	for i, v := range SharedMaterialIDs {
		if id == v {
			return uint16(363 + i), true
		}
	}
	return 0, false
}
func ValidateSharedMaterials(lookup func(uint32) (Item, bool)) error {
	if lookup == nil {
		return fmt.Errorf("shared material source unavailable")
	}
	for _, id := range SharedMaterialIDs {
		v, ok := lookup(id)
		if !ok || !v.Stackable || v.Kind != "[material]" {
			return fmt.Errorf("invalid native shared material %d", id)
		}
	}
	return nil
}
