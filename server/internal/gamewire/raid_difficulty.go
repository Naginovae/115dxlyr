package gamewire

// The 56.5.15 picker sends UI choice 14 as 4 in the fifth byte of C656.
// The separate fame key 7 must never be treated as a request selector.
func (req RaidCreateRequest) MichaelaJudgment() bool {
	return req.Raid == 15 && req.Options == [6]byte{0, 0, 0, 7, 4, 0}
}

// Difficulty interprets C656 once for route selection, entry and rewards.
// Options[4] has a different meaning on older raids (e.g. Ozma chaos).
// Keep the original options intact for roster and formation updates.
func (req RaidCreateRequest) Difficulty() string {
	o := req.Options
	switch req.Raid {
	case 2, 3, 6, 7:
		if o[0] != 0 {
			if o[2] == 3 {
				if req.Raid == 6 || req.Raid == 7 {
					return "apc"
				}
				return ""
			}
			return "single"
		}
		if o[1] != 0 {
			if req.Raid == 6 {
				return "hard"
			}
			return ""
		}
	case 8, 11:
		if o[1] != 0 {
			return "hard"
		}
	case 12:
		return [...]string{"normal", "hard", "single", "match"}[req.NabelMode()]
	case 13:
		if o[1] != 0 || o[4] != 0 {
			return ""
		}
	case 14, 15:
		if o[4] > 4 || o[0] > 1 {
			return ""
		}
		if req.Raid == 14 {
			if o[4] == 3 {
				return "match"
			}
			if o[4] == 4 {
				return "heroes"
			}
			if o[0] != 0 || o[4] == 2 {
				return "single"
			}
			if o[1] == 2 {
				return "heroes"
			}
		}
		if o[1] > 1 || o[0] != 0 && o[4] != 2 && o[4] != 3 {
			return ""
		}
		switch o[4] {
		case 4:
			if req.MichaelaJudgment() {
				return "heroes"
			}
			return ""
		case 3:
			return "match"
		case 2:
			return "single"
		case 1:
			return "hard"
		case 0:
			if o[1] != 0 {
				return "hard"
			}
		default:
			return ""
		}
	default:
		return ""
	}
	return "normal"
}
