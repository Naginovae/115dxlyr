package catalog

import "dnflocal/internal/pvf"

// Slot order is the town equipment order in space 3. Skin, aura and
// weapon avatars have separate slots and do not contribute to this set.
var artifactParts567 = [...]string{
	"[hat avatar]", "[hair avatar]", "[face avatar]", "[coat avatar]",
	"[pants avatar]", "[shoes avatar]", "[breast avatar]", "[waist avatar]",
}

// [job] values indexed by list/character.lst, including the two professions
// sharing the male swordman and female mage avatar collections.
var artifactJobs567 = [...]string{
	"[swordman]", "[fighter]", "[gunner]", "[mage]", "[priest]", "[at gunner]",
	"[thief]", "[at fighter]", "[at mage]", "[demonic swordman]", "[creator mage]",
	"[at swordman]", "[knight]", "[demonic lancer]", "[at priest]", "[gun blader]",
	"[archer]", "[imperial knight]",
}

// ArtifactAvatar567 returns the town model type for a complete worn outfit.
// Callers supply authoritative appearance templates, resolving a clone only
// through an owned, valid appearance link. Type 0 is a valid beast outfit.
func (l *PVFEquipmentLookup) ArtifactAvatar567(profession, level byte, slots [8]uint32) (int8, bool) {
	if int(profession) >= len(artifactJobs567) || level == 0 {
		return -1, false
	}
	var outfit int8 = -1
	for i, id := range slots {
		if id == 0 {
			return -1, false
		}
		item, ok := l.Item(id)
		if !ok || item.ID != id || item.Stackable || item.Kind != artifactParts567[i] {
			return -1, false
		}
		kind, ok := artifactType567(item.Source.Cells, artifactJobs567[profession], level)
		if !ok || i != 0 && kind != outfit {
			return -1, false
		}
		outfit = kind
	}
	return outfit, true
}

// [part set index] is shared by different outfits. The town entity uses
// [unique avatar type], distinct from both the effect index and motion ID.
func artifactType567(cells []pvf.Token, job string, level byte) (int8, bool) {
	var minimum, correction, kind int32
	var seenType, seenMinimum, seenCorrection, seenJobs bool
	for i, tag := range cells {
		if tag.Type != 3 {
			continue
		}
		var seen *bool
		var number *int32
		switch tag.Text {
		case "[usable job]":
			if seenJobs {
				return -1, false
			}
			seenJobs = true
			allowed := false
			for _, v := range cells[i+1:] {
				if v.Type == 3 {
					break
				}
				if v.Type != 6 || v.Text == "" {
					return -1, false
				}
				allowed = allowed || v.Text == job || v.Text == "[all]"
			}
			if !allowed {
				return -1, false
			}
			continue
		case "[minimum level]":
			seen, number = &seenMinimum, &minimum
		case "[correction equipped level]":
			seen, number = &seenCorrection, &correction
		case "[unique avatar type]":
			seen, number = &seenType, &kind
		default:
			continue
		}
		if *seen || i+1 >= len(cells) || cells[i+1].Type != 0 || i+2 < len(cells) && cells[i+2].Type != 3 {
			return -1, false
		}
		*seen, *number = true, cells[i+1].Value
	}
	if !seenType || kind < 0 || kind > 127 || minimum < 0 || int64(level) < int64(minimum)+int64(correction) {
		return -1, false
	}
	return int8(kind), true
}
