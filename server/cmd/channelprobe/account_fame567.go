package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"
)

type additionalAccountFameService567 struct {
	store   *characters.Store
	lookup  *catalog.PVFEquipmentLookup
	tickets *catalog.UpgradeTicketCatalog
	season  catalog.SeasonFame567
	stars   sync.Map
	// Role membership is checked on successful initial/entry refresh. No DB
	// operation is performed from fame projection inside an equipment txn.
	owners sync.Map
	xp     atomic.Uint32
}

var additionalAccountFame567 *additionalAccountFameService567

func installAdditionalAccountFame567(store *characters.Store, a *catalog.SeasonFame567, gear *catalog.PVFEquipmentLookup, tickets *catalog.UpgradeTicketCatalog) error {
	if store == nil || a == nil || gear == nil || tickets == nil {
		return fmt.Errorf("missing actual account fame sources")
	}
	svc := &additionalAccountFameService567{store: store, lookup: gear, tickets: tickets, season: *a}
	state, e := store.OathProgress567(context.Background(), time.Now())
	if e != nil {
		return e
	}
	svc.xp.Store(state.XP)
	roles, e := store.List(context.Background())
	if e != nil {
		return e
	}
	for _, r := range roles {
		if _, e := svc.refreshStar(r.ID); e != nil {
			return e
		}
	}
	additionalAccountFame567 = svc
	return nil
}

func (c *additionalAccountFameService567) refreshStar(role int64) ([]uint32, error) {
	if c == nil {
		return nil, nil
	}
	owned, e := c.store.OwnsLocalRoleForFame567(role)
	if e != nil {
		return nil, e
	}
	if !owned {
		c.owners.Delete(role)
		c.stars.Delete(role)
		return nil, fmt.Errorf("invalid fame owner")
	}
	board, e := c.store.Emblems567(context.Background(), role)
	if e != nil {
		return nil, e
	}
	value, missing := characters.EmblemBoardFame567(board, c.tickets.StackableDef, func(it catalog.Item) (uint32, error) { return catalog.StackableFame567(it, c.lookup) })
	c.stars.Store(role, value)
	c.owners.Store(role, true)
	return missing, nil
}
func (c *additionalAccountFameService567) contributions(role int64, level byte) (uint32, uint32) {
	if c == nil {
		return 0, 0
	}
	if _, ok := c.owners.Load(role); !ok {
		return 0, 0
	}
	v, _ := c.stars.Load(role)
	star, _ := v.(uint32)
	return star, c.season.Fame(level, c.xp.Load())
}
func (c *additionalAccountFameService567) setXP(xp uint32) {
	if c != nil {
		// The current season's experience grows monotonically; delayed
		// successful responses cannot overwrite a newer committed value.
		for {
			old := c.xp.Load()
			if xp <= old || c.xp.CompareAndSwap(old, xp) {
				break
			}
		}
	}
}
func addAdditionalAccountFame567(base uint32, role int64, level byte) uint32 {
	star, season := additionalAccountFame567.contributions(role, level)
	return uint32(min(uint64(math.MaxUint32), uint64(base)+uint64(star)+uint64(season)))
}
func addAdditionalAccountFameXP567(base uint32, role int64, xp uint64) uint32 {
	level := byte(0)
	if oathSet567.rules != nil && xp >= oathSet567.minXP {
		level = 115
	}
	return addAdditionalAccountFame567(base, role, level)
}
