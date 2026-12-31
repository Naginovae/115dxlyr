package main

import (
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

// Event rewards do not appear on the shop shelf. Register their exact action
// scripts in both native medicine paths before the profile archive is closed.
func (m shopMedicines) install567(src *pvf.Archive) error {
	if src == nil || src.Snapshot().Checksum != activitySource567 || m.client == nil || m.fatigue.Items == nil {
		return fmt.Errorf("expected CN 56.7.15 scripts and initialized medicines")
	}
	rules := make([]catalog.FatiguePotion, 0, 2)
	for _, want := range []struct {
		id     uint32
		amount uint16
	}{{490044466, 60}, {490044731, 30}} {
		if m.handles(want.id) || m.fatigue.Items[want.id].Template != 0 {
			return fmt.Errorf("medicine %d already bound", want.id)
		}
		s, err := catalog.ReadScript(src, fmt.Sprintf("stackable/490044001/chn_%d.stk", want.id))
		if err != nil {
			return err
		}
		p, err := catalog.ParseFatiguePotion(want.id, s)
		if err != nil {
			return fmt.Errorf("event medicine %d: %w", want.id, err)
		}
		if p.Amount != want.amount || p.DailyUses != 1 || p.MinimumLevel != 50 || p.CooldownMS != 10000 || !p.Village || !p.Dungeon {
			return fmt.Errorf("unexpected usage rules for event medicine %d", want.id)
		}
		rules = append(rules, p)
	}
	for _, p := range rules {
		m.client[p.Template] = catalog.ShopMedicine{}
		m.fatigue.Items[p.Template] = p
	}
	return nil
}
