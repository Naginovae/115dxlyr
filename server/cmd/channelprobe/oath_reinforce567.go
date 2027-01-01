package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
)

func oathReinforceRequest567(store *characters.Store, rules *catalog.OathReinforceRules567, groups *catalog.OathSelections, role int64, op uint16, body []byte) (gamewire.RaidPacket, error) {
	fail := gamewire.OathUpgradeResult567(op, false, 0, 0)
	if store == nil || rules == nil || groups == nil || role <= 0 {
		return fail, fmt.Errorf("oath owner unavailable")
	}
	ctx := context.Background()
	switch op {
	case 2417:
		t, g, e := gamewire.DecodeOathUpgrade567(body)
		if e != nil {
			return fail, e
		}
		if _, _, e = store.UpgradeOathReinforce567(ctx, role, t, g, rules, groups); e != nil {
			return fail, e
		}
		return gamewire.OathUpgradeResult567(op, true, t, 0), nil
	case 2418:
		t, o, e := gamewire.DecodeOathOption567(body)
		if e != nil {
			return fail, e
		}
		if _, e = store.ChangeOathOption567(ctx, role, t, o, rules, groups); e != nil {
			return fail, e
		}
		return gamewire.OathUpgradeResult567(op, true, t, o), nil
	}
	return fail, fmt.Errorf("unknown oath command")
}
