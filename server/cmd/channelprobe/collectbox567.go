package main

import (
	"context"
	"fmt"
	"math"
	"sync"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Optional and isolated until the live 56.7.15 command envelopes and
// selected-box rendering are confirmed. Catalog/data equality is proven;
// it does not alone establish the current client's wire layout.
var collectBoxes567 *collectBoxService567

type collectBoxService567 struct {
	store     *characters.Store
	rules     *catalog.CollectBox567
	mutex     sync.RWMutex
	roles     map[int64]string
	snapshots map[string]characters.CollectBoxSnapshot567
}

func configureCollectBox567(store *characters.Store, a *pvf.Archive) (*collectBoxService567, error) {
	rules, e := catalog.LoadCollectBox567(a)
	if e != nil {
		return nil, e
	}
	ctx := context.Background()
	if e = store.OpenCollectBox567(ctx, rules); e != nil {
		return nil, e
	}
	roles, e := store.CollectBoxRoleAccounts567(ctx)
	if e != nil {
		return nil, e
	}
	c := &collectBoxService567{store: store, rules: rules, roles: roles, snapshots: map[string]characters.CollectBoxSnapshot567{}}
	for role, account := range roles {
		if _, ok := c.snapshots[account]; ok {
			continue
		}
		snap, e := store.CollectBox567(ctx, role, rules)
		if e != nil {
			return nil, e
		}
		if snap.Account != account {
			return nil, fmt.Errorf("collectbox account mismatch")
		}
		if _, e = gamewire.CollectBoxSnapshotWire567(snap); e != nil {
			return nil, e
		}
		c.snapshots[account] = snap
	}
	return c, nil
}
func (c *collectBoxService567) publish(role int64, snap characters.CollectBoxSnapshot567) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	c.roles[role] = snap.Account
	if prev, ok := c.snapshots[snap.Account]; ok && prev.Revision > snap.Revision {
		return
	}
	c.snapshots[snap.Account] = snap
}
func (c *collectBoxService567) ensure(role int64) error {
	if c == nil {
		return nil
	}
	c.mutex.RLock()
	a, ok := c.roles[role]
	_, has := c.snapshots[a]
	c.mutex.RUnlock()
	if ok && has {
		return nil
	}
	snap, e := c.store.CollectBox567(context.Background(), role, c.rules)
	if e != nil {
		return e
	}
	c.publish(role, snap)
	return nil
}
func (c *collectBoxService567) read(role int64) (characters.CollectBoxSnapshot567, error) {
	if c == nil {
		return characters.CollectBoxSnapshot567{}, fmt.Errorf("collectbox compatibility disabled")
	}
	snap, e := c.store.CollectBox567(context.Background(), role, c.rules)
	if e == nil {
		c.publish(role, snap)
	}
	return snap, e
}
func (c *collectBoxService567) fame(s characters.CollectBoxSnapshot567, now time.Time) uint32 {
	if c == nil || !s.Active(now) {
		return 0
	}
	f, _, e := c.rules.Project(s.Box, s.Items)
	if e != nil {
		return 0
	}
	return f
}
func (c *collectBoxService567) roleFame(role int64, now time.Time) uint32 {
	if c == nil {
		return 0
	}
	c.mutex.RLock()
	defer c.mutex.RUnlock()
	return c.fame(c.snapshots[c.roles[role]], now)
}
func addCollectBoxFame567(base, extra uint32) uint32 { return base + min(extra, math.MaxUint32-base) }
func wornFameForRole567(role int64, items []characters.Item, level byte) (uint32, []uint32) {
	base, missing := wornFame567(items, level)
	base = addOathReinforceFame567(addSymbolFame567(addCollectBoxFame567(base, collectBoxes567.roleFame(role, time.Now())), role), role, level)
	return addAdditionalAccountFame567(base, role, level), missing
}
func wornFameForRoleXP567(role int64, items []characters.Item, xp uint64) (uint32, []uint32) {
	base, missing := wornFameXP567(items, xp)
	base = addOathReinforceFameXP567(addSymbolFame567(addCollectBoxFame567(base, collectBoxes567.roleFame(role, time.Now())), role), role, xp)
	return addAdditionalAccountFameXP567(base, role, xp), missing
}
func (c *collectBoxService567) sync(role int64, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	if c == nil {
		return true
	}
	snap, e := c.read(role)
	if e != nil {
		event(map[string]any{"kind": "collectbox_restore_error", "role": role, "error": e.Error()})
		return false
	}
	b, e := gamewire.CollectBoxSnapshotWire567(snap)
	if e != nil {
		event(map[string]any{"kind": "collectbox_restore_error", "role": role, "error": e.Error()})
		return false
	}
	if send(0, gamewire.CollectBoxNotify567, b) != nil {
		return false
	}
	event(map[string]any{"kind": "collectbox_snapshot567_candidate", "role": role, "box": snap.Box, "orbs": len(snap.Items), "fame": c.fame(snap, time.Now()), "bytes": len(b)})
	return true
}

type collectBoxReceipt567 struct {
	role     int64
	seq, cmd uint16
	body     string
}
type collectBoxSession567 struct {
	replies map[collectBoxReceipt567][]byte
	order   []collectBoxReceipt567
}

func (s *collectBoxSession567) remember(key collectBoxReceipt567, body []byte) {
	if s.replies == nil {
		s.replies = map[collectBoxReceipt567][]byte{}
	}
	s.replies[key] = append([]byte(nil), body...)
	s.order = append(s.order, key)
	if len(s.order) > 128 {
		delete(s.replies, s.order[0])
		s.order = s.order[1:]
	}
}

// Plan the old-candidate ACK, authoritative delta, selected-only snapshot
// and refreshed actor fame. Place/take packets are built while the inventory
// transaction can still roll back; no network sends or Store reads inside it.
func (s *collectBoxSession567) handle(c *collectBoxService567, role int64, seq, cmd uint16, body []byte, now time.Time, entry []byte, items []characters.Item, trees [2][]gamewire.Skill, xp uint64, lookup func(uint32) (catalog.Item, bool)) ([]gamewire.RaidPacket, bool, error) {
	if c == nil || role <= 0 {
		return nil, false, fmt.Errorf("collectbox unavailable")
	}
	r, e := gamewire.DecodeCollectBox567(cmd, body)
	if e != nil {
		return nil, false, e
	}
	key := collectBoxReceipt567{role, seq, cmd, string(body)}
	if previous, ok := s.replies[key]; ok {
		return []gamewire.RaidPacket{{Kind: 1, ID: cmd, Body: append([]byte(nil), previous...)}}, false, nil
	}
	refuse := func(err error) ([]gamewire.RaidPacket, bool, error) {
		ack, encodeErr := gamewire.CollectBoxReply567(cmd, r, characters.CollectBoxSnapshot567{}, false)
		if encodeErr != nil {
			return nil, false, err
		}
		s.remember(key, ack)
		return []gamewire.RaidPacket{{Kind: 1, ID: cmd, Body: ack}}, false, err
	}
	snap, e := c.read(role)
	if e != nil {
		return refuse(e)
	}
	if cmd == gamewire.CollectBoxExtend567 {
		// Old working handler explicitly did not charge or renew a permanent box.
		// There is no proven success response for extending a finite deadline.
		if r.Box != snap.Box || snap.ExpiresAt != characters.CollectBoxPermanentExpiry567 {
			return nil, false, fmt.Errorf("unverified collectbox extension; not charged")
		}
		n, e := gamewire.CollectBoxSnapshotWire567(snap)
		if e != nil {
			return nil, false, e
		}
		return []gamewire.RaidPacket{{Kind: 0, ID: gamewire.CollectBoxNotify567, Body: n}}, false, nil
	}
	if !gamewire.IsEntry565ActorDetail(entry) {
		return refuse(fmt.Errorf("collectbox requires initialized CN actor detail"))
	}
	actor, e := equipmentDetailBody(entry, role, items, trees, xp)
	if e != nil {
		return refuse(e)
	}
	base, _ := wornFameXP567(items, xp)
	base = addOathReinforceFameXP567(addSymbolFame567(base, role), role, xp)
	var packets []gamewire.RaidPacket
	build := func(next characters.CollectBoxSnapshot567, row characters.Item, present bool) error {
		ack, err := gamewire.CollectBoxReply567(cmd, r, next, true)
		if err != nil {
			return err
		}
		n, err := gamewire.CollectBoxSnapshotWire567(next)
		if err != nil {
			return err
		}
		detail := append([]byte(nil), actor...)
		if err = gamewire.SetActorDetailFame565(detail, addCollectBoxFame567(base, c.fame(next, now))); err != nil {
			return err
		}
		value := []gamewire.RaidPacket{{Kind: 1, ID: cmd, Body: ack}}
		if cmd != gamewire.CollectBoxSelect567 {
			record := gamewire.EmptyItemRecord(row.Slot)
			if present {
				record = gamewire.StoredItemRecord(row)
			}
			value = append(value, gamewire.RaidPacket{Kind: 0, ID: 14, Body: gamewire.ItemList(0, []gamewire.ItemRecord{record}, false)})
		}
		value = append(value, gamewire.RaidPacket{Kind: 0, ID: gamewire.CollectBoxNotify567, Body: n}, gamewire.RaidPacket{Kind: 0, ID: 2, Body: detail})
		packets = value
		return nil
	}
	var next characters.CollectBoxSnapshot567
	switch cmd {
	case gamewire.CollectBoxSelect567:
		next, e = c.store.SelectCollectBox567(context.Background(), role, r.Box, c.rules)
		if e == nil {
			e = build(next, characters.Item{}, false)
		}
	case gamewire.CollectBoxPlace567, gamewire.CollectBoxTake567:
		if lookup == nil {
			return refuse(fmt.Errorf("missing orb item catalog"))
		}
		def, ok := lookup(r.Item)
		if !ok || def.ID != r.Item || !def.Stackable {
			return refuse(fmt.Errorf("unknown collectbox orb"))
		}
		if cmd == gamewire.CollectBoxPlace567 {
			next, _, _, e = c.store.PlaceCollectBox567(context.Background(), role, r.Box, r.Slot, def, c.rules, snap.Revision, now, build)
		} else {
			next, _, e = c.store.TakeCollectBox567(context.Background(), role, r.Box, def, c.rules, snap.Revision, build)
		}
	default:
		return nil, false, fmt.Errorf("unsupported collectbox command")
	}
	if e != nil {
		return refuse(e)
	}
	c.publish(role, next)
	s.remember(key, packets[0].Body)
	return packets, true, nil
}
