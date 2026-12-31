package catalog

import (
	"dnflocal/internal/pvf"
	"errors"
)

// A shop section alone is not an effect. [recoveryitem] also sells
// megaphones and some older items whose CN scripts declare no effect.
var ErrUnsupportedMedicine = errors.New("no supported shop medicine effect")

type ShopMedicine struct {
	Template, MinimumLevel, CooldownMS, Group uint32
	// A few CN cash scripts contain the description but omit the native
	// actor effect. Only the use response can select a verified equivalent.
	RecoveryEffect                     uint32
	TownSpeedPercent, TownSpeedSeconds uint32
}

func ParseShopMedicine(id uint32, s Script) (ShopMedicine, error) {
	var m ShopMedicine
	reject := func() (ShopMedicine, error) { return ShopMedicine{}, ErrUnsupportedMedicine }
	tokens := func(tag string) []pvf.Token { return section(s.Cells, tag) }
	kind := tokens("[stackable type]")
	jobs := tokens("[usable job]")
	if id == 0 || len(kind) != 2 || kind[0].Text != "[waste]" || kind[1].Value != 0 ||
		len(jobs) != 1 || jobs[0].Text != "[all]" {
		return reject()
	}
	for _, cell := range s.Cells {
		if cell.Type != 3 {
			continue
		}
		switch cell.Text {
		case "[action type]", "[action usable place]", "[need material]", "[use action packet]",
			"[booster info]", "[total usable count]", "[maximum level]":
			return reject()
		}
		if pvf.IsItemExpiryTag(cell.Text) {
			return reject()
		}
	}
	m.Template = id
	for name, dst := range map[string]*uint32{"[minimum level]": &m.MinimumLevel, "[cool time]": &m.CooldownMS, "[cooltime group]": &m.Group} {
		v := tokens(name)
		if name == "[minimum level]" && v == nil {
			continue
		}
		if len(v) != 1 || v[0].Type != 0 || v[0].Value <= 0 {
			return reject()
		}
		*dst = uint32(v[0].Value)
	}
	effect := false
	for _, tag := range []string{"[hp recovery]", "[mp recovery]"} {
		v := tokens(tag)
		if len(v) == 0 {
			continue
		}
		if len(v) != 4 || v[0].Text != "%" || v[1].Type != 0 || v[1].Value <= 0 || v[1].Value > 100 ||
			v[2].Type != 0 || v[2].Value < 0 || v[3].Text != "myself" {
			return reject()
		}
		effect = true
	}
	if v := tokens("[active status recovery]"); len(v) != 0 &&
		(len(v) != 3 || v[0].Text != "any" || v[1].Value <= 0 || v[2].Text != "myself") {
		return reject()
	}
	if v := tokens("[stat change]"); len(v) != 0 {
		duration := tokens("[stat change duration]")
		if len(v)%3 != 0 || len(duration) != 2 || duration[0].Type != 0 || duration[0].Value <= 0 || duration[1].Text != "myself" {
			return reject()
		}
		for i := 0; i < len(v); i += 3 {
			if v[i].Text != "+" || v[i+1].Type != 0 || v[i+1].Value <= 0 || v[i+2].Text == "" {
				return reject()
			}
		}
		effect = true
	}
	if !effect {
		return reject()
	}
	return m, nil
}
