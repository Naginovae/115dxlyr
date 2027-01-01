package catalog

// NativeBaseFallback567 preserves the previous 115 native item default
// behavior (Cn110FameR22.cs), only for current scripts without an explicit
// fame value/table. These constants are native-reference compatibility, not
// numbers present in the 56.7 PVF. Explicit current script values always win.
func NativeBaseFallback567(def Item) uint32 {
	if len(def.Source.Cells) == 0 || def.Stackable {
		return 0
	}
	for _, t := range def.Source.Cells {
		if t.Type == 3 {
			switch t.Text {
			case "[fame value exclusion]", "[fame value]", "[fame table]", "[unique option fame value]":
				return 0
			}
		}
	}
	switch def.Kind {
	case "[hat avatar]", "[hair avatar]", "[face avatar]", "[breast avatar]", "[coat avatar]", "[pants avatar]", "[waist avatar]", "[shoes avatar]", "[skin avatar]":
		grade, present, valid := ordinarySingleInt(def.Source.Cells, "[grade]")
		if !present || !valid {
			return 0
		}
		switch grade {
		case 0, 1, 2:
			return 69
		case 3:
			return 88
		case 4:
			return 116
		case 5:
			return 154
		case 6, 7:
			return 51
		}
	case "[odd]":
		mount := section(def.Source.Cells, "[mounting slot]")
		if len(mount) != 1 || mount[0].Type != 6 || mount[0].Text != "[real]" {
			return 0
		}
		rarity, present, valid := ordinarySingleInt(def.Source.Cells, "[rarity]")
		if !present || !valid || rarity < 0 || rarity > 8 {
			return 0
		}
		switch rarity {
		case 3:
			return 45
		case 4:
			return 93
		case 6:
			return 67
		default:
			return 30
		}
	}
	return 0
}

// The verified current quick-slot charm is all-job, level 1. Other
// job-/level-restricted charms need an explicit role context before inclusion.
func QuickCharmFameEligible567(def Item) bool {
	if def.Kind != "[charm]" || def.Stackable || def.MinimumLevel != 1 {
		return false
	}
	jobs := section(def.Source.Cells, "[usable job]")
	return len(jobs) == 1 && jobs[0].Type == 6 && jobs[0].Text == "[all]"
}
