package tutorial

// LegionMonsterHealth is the server's encounter model. N29/N2194 carry
// actor identities, not an HP override. A death report is not a damage delta.
type LegionMonsterHealth struct {
	Actor     uint16 `json:"actor"`
	Template  uint32 `json:"template"`
	Base      uint64 `json:"base_max_hp"`
	Maximum   uint64 `json:"max_hp"`
	Estimated bool   `json:"estimated,omitempty"`
}

func (s *Session) SetLegionHPMultiplier(multiplier byte) {
	if s.legion != nil && !s.Loaded && multiplier >= 1 && multiplier <= 10 {
		s.legion.hpMultiplier = multiplier
	}
}

// The catalog is shared, immutable and always expressed at 1x.
func (s *Session) SetLegionMonsterBases(bases map[uint32]uint64) {
	if s.legion != nil && !s.Loaded {
		s.legion.baseHP = bases
	}
}

func (s *Session) LegionHPMultiplier() byte {
	if s.legion != nil && s.legion.hpMultiplier > 0 {
		return s.legion.hpMultiplier
	}
	return 1
}

func (s *Session) LegionMonsterHP() []LegionMonsterHealth {
	if s.legion == nil {
		return nil
	}
	hp := make([]LegionMonsterHealth, 0, len(s.Room.Monsters))
	for _, m := range s.Room.Monsters {
		if m.Template == 0 || m.Team == 0 {
			continue
		}
		base := s.legion.baseHP[m.Template]
		estimated := base == 0
		if estimated {
			base = uint64(max(1, m.Level)) * 100
		}
		hp = append(hp, LegionMonsterHealth{
			Actor: uint16(4096 + m.Row), Template: m.Template, Base: base,
			Maximum: base * uint64(s.LegionHPMultiplier()), Estimated: estimated,
		})
	}
	return hp
}
