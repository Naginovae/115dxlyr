package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"time"
)

// The six cells in accountcargo.etc describe the target tier, not the current
// tier. A positive final field is a shop commodity, not a bag template.
type AccountVaultTier struct {
	Template                                    uint32
	Slots                                       uint16
	GoldLimit, Material, Count, Cost, Commodity uint32
}

type AccountVaultRules struct {
	Minimum byte
	Tiers   []AccountVaultTier
}

func ImportAccountVault(a *pvf.Archive, shop CeraShop) (AccountVaultRules, error) {
	s, e := ReadScript(a, "etc/accountcargo.etc")
	if e != nil {
		return AccountVaultRules{}, e
	}
	rules, e := parseAccountVault(s)
	if e != nil {
		return AccountVaultRules{}, e
	}
	for i, t := range rules.Tiers {
		if t.Commodity == 0 {
			continue
		}
		if row, ok := shop.Product(t.Commodity); ok && row.Section == "[extend]" && row.Stackable && row.Count == 1 {
			rules.Tiers[i].Template = row.ItemID
		}
	}
	return rules, nil
}

func parseAccountVault(s Script) (AccountVaultRules, error) {
	var out AccountVaultRules
	min, rows := section(s.Cells, "[required level]"), section(s.Cells, "[upgrade info]")
	if len(min) != 1 || min[0].Type != 0 || min[0].Value < 1 || min[0].Value > 255 || len(rows) == 0 || len(rows)%6 != 0 {
		return out, fmt.Errorf("invalid account vault rules")
	}
	out.Minimum = byte(min[0].Value)
	var last int32
	seen := map[uint32]bool{}
	for ; len(rows) != 0; rows = rows[6:] {
		var v [6]int32
		for i, t := range rows[:6] {
			if t.Type != 0 {
				return AccountVaultRules{}, fmt.Errorf("invalid account vault cell")
			}
			v[i] = t.Value
		}
		if v[0] <= last || v[0] > 32767 || v[1] <= 0 || v[2] < -1 || v[3] < 0 || v[4] < 0 || v[5] < -1 || (v[2] > 0) != (v[3] > 0) || (v[5] > 0) == (v[4] > 0 || v[3] > 0) || seen[uint32(v[5])] {
			return AccountVaultRules{}, fmt.Errorf("invalid account vault tier %d", v[0])
		}
		t := AccountVaultTier{Slots: uint16(v[0]), GoldLimit: uint32(v[1]), Material: uint32(max(v[2], 0)), Count: uint32(v[3]), Cost: uint32(v[4]), Commodity: uint32(max(v[5], 0))}
		if t.Commodity > 0 {
			seen[t.Commodity] = true
		}
		out.Tiers = append(out.Tiers, t)
		last = v[0]
	}
	return out, nil
}

// VaultTicketAction only recognizes the three explicit cargo actions. Fixed
// shop upgrades may have no action at all and are matched separately.
func (c *UpgradeTicketCatalog) VaultTicketAction(id uint32) string {
	s, e := c.StackableScript(id)
	if e != nil {
		return ""
	}
	a := section(s.Cells, "[action type]")
	if len(a) == 1 {
		switch a[0].Text {
		case "[upgrade cargo]", "[upgrade second cargo]", "[upgrade account cargo]":
			return a[0].Text
		}
	}
	return ""
}

func (c *UpgradeTicketCatalog) CheckVaultTicket(id uint32, level byte) error {
	s, e := c.StackableScript(id)
	if e != nil {
		return e
	}
	kind := section(s.Cells, "[stackable type]")
	if len(kind) == 0 || kind[0].Text != "[etc]" {
		return fmt.Errorf("无效的金库升级工具")
	}
	if min := section(s.Cells, "[minimum level]"); len(min) > 0 && (len(min) != 1 || min[0].Type != 0 || min[0].Value > int32(level)) {
		return fmt.Errorf("角色等级不足，无法使用金库升级工具")
	}
	if x := section(s.Cells, "[action usable place]"); len(x) > 0 {
		town := false
		for _, v := range x {
			town = town || v.Text == "[village]" || v.Text == "[seria room]"
		}
		if !town {
			return fmt.Errorf("该金库升级工具不能在城镇使用")
		}
	}
	if !c.Source.PermanentItems {
		if x := section(s.Cells, "[expiration date]"); len(x) > 0 {
			end, err := time.ParseInLocation("2006-01-02 15:04:05", x[0].Text, time.FixedZone("CST", 8*3600))
			if err != nil || !time.Now().Before(end) {
				return fmt.Errorf("金库升级工具已过期或有效期不明")
			}
		}
	}
	return nil
}

// CanDepositInVault resolves the full script, since the compact GM index
// used for item lookup omits binding and cargo restrictions.
func (c *UpgradeTicketCatalog) CanDepositInVault(def Item, account bool) bool {
	var s Script
	var e error
	if def.Stackable {
		s, e = c.StackableScript(def.ID)
	} else {
		s, e = c.EquipmentScript(def.ID)
	}
	return e == nil && CanDepositVaultScript(s, def.Stackable, account)
}

func CanDepositVaultScript(s Script, stackable, account bool) bool {
	if hasSection(s.Cells, "[cannot store]") || hasSection(s.Cells, "[cannot put in cargo]") {
		return false
	}
	if !account {
		return true
	}
	return accountTransferable(s, stackable)
}

func accountTransferable(s Script, stackable bool) bool {
	lim := section(s.Cells, "[trade limit]")
	shared := len(lim) == 2 && lim[0].Type == 0 && lim[0].Value > 0 && (lim[1].Text == "[account]" || lim[1].Text == "[account equipped not trade]")
	a := section(s.Cells, "[attach type]")
	if len(a) == 0 {
		return shared || stackable && !hasSection(s.Cells, "[trade limit]") && !hasSection(s.Cells, "[attach type]")
	}
	if len(a) != 1 {
		return false
	}
	switch a[0].Text {
	case "[free]", "[account]":
		return true
	case "[account equipped not trade]":
		return !stackable
	case "[trade]":
		return shared
	}
	return false
}
