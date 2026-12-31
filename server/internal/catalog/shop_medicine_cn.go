package catalog

import (
	"dnflocal/internal/pvf"
	"errors"
)

const (
	RemyAid     uint32 = 8
	ManaJuice   uint32 = 1085
	DanjinSpeed uint32 = 490711260
)

// Match the exact CN cash scripts, including their localized descriptions.
// The original template remains authoritative for ownership and cooldowns.
// 13::explain_8 and 13::explain_1085 specify 30% of max HP+MP and MP
// respectively. The matching native recovery scripts have no additional
// effects, and unlike solo_ade, ade_managm has no cooldown.
func CNShopMedicine(a *pvf.Archive, id uint32, s Script) (ShopMedicine, error) {
	var zero ShopMedicine
	bad := func() (ShopMedicine, error) { return zero, ErrUnsupportedMedicine }
	if a == nil || !shopTag(s, "[attach type]", "[account]") || !shopTag(s, "[usable job]", "[all]") ||
		!shopTag(s, "[minimum level]", 1) {
		return bad()
	}
	for _, cell := range s.Cells {
		if cell.Type != 3 {
			continue
		}
		switch cell.Text {
		case "[action type]", "[need material]", "[use action packet]", "[stat change]", "[hp recovery]", "[mp recovery]", "[maximum level]", "[booster info]", "[total usable count]":
			return bad()
		}
		if pvf.IsItemExpiryTag(cell.Text) {
			return bad()
		}
	}
	m := ShopMedicine{Template: id, MinimumLevel: 1}
	var path string
	switch id {
	case RemyAid:
		if s.Path != "stackable/cash/hands_remy.stk" || !shopTag(s, "[explain]", "<13::explain_8>") ||
			!shopTag(s, "[cooltime group]", 2) || !shopTag(s, "[cool time]", 10000) {
			return bad()
		}
		path = "stackable/hands_remygm.stk"
		m.Group, m.CooldownMS, m.RecoveryEffect = 2, 10000, 1118
	case ManaJuice:
		if s.Path != "stackable/ade_mana.stk" || !shopTag(s, "[explain]", "<13::explain_1085>") ||
			section(s.Cells, "[cool time]") != nil || section(s.Cells, "[cooltime group]") != nil {
			return bad()
		}
		path = "stackable/ade_managm.stk"
		m.RecoveryEffect = 1119
	case DanjinSpeed:
		// 13::chn_explain_490711260. The effect belongs to this selection,
		// never to the account. Reusing it cannot extend the 5-minute timer.
		if s.Path != "stackable/cash/chn_490711260.stk" || !shopTag(s, "[explain]", "<13::chn_explain_490711260>") ||
			!shopTag(s, "[stackable type]", "[expert town potion]", 0) || !shopTag(s, "[cooltime group]", int(id)) ||
			!shopTag(s, "[action usable place]", "[village]", "[seria room]", "[dont use assult]") {
			return bad()
		}
		m.TownSpeedPercent, m.TownSpeedSeconds = 20, 300
		return m, nil
	default:
		return bad()
	}
	if !shopTag(s, "[stackable type]", "[waste]", 0) || section(s.Cells, "[action usable place]") != nil {
		return bad()
	}
	effect, err := ResolveScript(a, path)
	if errors.Is(err, pvf.ErrFileNotFound) {
		return bad()
	}
	if err != nil {
		return zero, err
	}
	if !shopTag(effect, "[stackable type]", "[waste]", 1) ||
		!shopTag(effect, "[mp recovery]", "%", 30, 1000, "myself") ||
		section(effect.Cells, "[active status recovery]") != nil || section(effect.Cells, "[stat change]") != nil ||
		section(effect.Cells, "[action type]") != nil {
		return bad()
	}
	if id == RemyAid {
		if !shopTag(effect, "[name]", "<13::name_1118>") || !shopTag(effect, "[hp recovery]", "%", 30, 1000, "myself") ||
			!shopTag(effect, "[cooltime group]", 2) || !shopTag(effect, "[cool time]", 10000) {
			return bad()
		}
	} else if !shopTag(effect, "[name]", "<13::name_1119>") || section(effect.Cells, "[hp recovery]") != nil ||
		section(effect.Cells, "[cool time]") != nil || section(effect.Cells, "[cooltime group]") != nil {
		return bad()
	}
	return m, nil
}

func shopTag(s Script, tag string, values ...any) bool {
	tokens := section(s.Cells, tag)
	if len(tokens) != len(values) {
		return false
	}
	for i, v := range values {
		cell := tokens[i]
		switch want := v.(type) {
		case int:
			if cell.Type != 0 || int(cell.Value) != want {
				return false
			}
		case string:
			if cell.Text != want && cell.Reference != want {
				return false
			}
		default:
			return false
		}
	}
	return true
}
