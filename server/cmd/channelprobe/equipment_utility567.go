package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"math"
)

func utilityIdentity567(role int64, op uint16, seq uint16, body []byte) (string, []byte) {
	hash := sha256.Sum256(body)
	return fmt.Sprintf("utility:%d:%d:%d:%x", role, op, seq, hash), hash[:]
}
func processCouponRepair567(ctx context.Context, store *characters.Store, role characters.Role, c catalog.Starter, eq *catalog.PVFEquipmentLookup, items *catalog.UpgradeTicketCatalog, raw []byte, seq uint16) (characters.EnhanceResult, error) {
	var zero characters.EnhanceResult
	req, err := gamewire.DecodeCouponRepair567(raw)
	if err != nil {
		return zero, err
	}
	if eq == nil || items == nil {
		return zero, fmt.Errorf("repair source unavailable")
	}
	key, hash := utilityIdentity567(role.ID, 23, seq, raw)
	if resp, found, err := store.LookupItemUseReplay(ctx, role.ID, key, hash); err != nil || found {
		return characters.EnhanceResult{Response: resp, Replayed: found}, err
	}
	list, err := store.Items(ctx, role.ID)
	if err != nil {
		return zero, err
	}
	target, ok := findSlotItem(list, req.Target.Space, uint16(req.Target.Slot))
	if !ok || target.ID <= 0 {
		return zero, fmt.Errorf("missing repair target")
	}
	def, ok := eq.Item(target.Template)
	if !ok || def.Durability == 0 || target.Durability >= def.Durability || target.Creature != nil {
		return zero, fmt.Errorf("no damaged source-backed equipment")
	}
	for _, x := range req.Excluded {
		if x.Space == req.Target.Space && x.Slot == req.Target.Slot {
			return zero, fmt.Errorf("repair excludes target")
		}
	}
	coupon, ok := findSlotItem(list, 0, uint16(req.Coupon.Slot))
	if !ok || coupon.ID != 0 || coupon.Quantity < 1 {
		return zero, fmt.Errorf("missing coupon")
	}
	p, err := c.Profession(role.Profession)
	if err != nil {
		return zero, err
	}
	script, err := items.StackableScript(coupon.Template)
	if err != nil {
		return zero, err
	}
	if err = catalog.RequireSimpleRepairCoupon567(script, p.Job, role.Level); err != nil {
		return zero, err
	}
	if len(target.State) == 212 && target.State[109] != 0 {
		return zero, fmt.Errorf("equipment locked")
	}
	state := bytes.Clone(target.State)
	if len(state) == 212 {
		binary.LittleEndian.PutUint16(state[11:13], def.Durability)
	}
	gold, err := store.Gold(ctx, role.ID)
	if err != nil {
		return zero, err
	}
	return store.CommitEquipUtility567(ctx, characters.EquipUtilityCommit567{Role: role.ID, Key: key, Hash: hash, Mode: "repair", Response: gamewire.EncodeCouponRepair567(gold, req), Changes: []characters.EquipUtilityChange567{{Before: target, NewDurability: def.Durability, State: state}}, Materials: []characters.StackableDelta{{Slot: coupon.Slot, Template: coupon.Template, Before: coupon.Quantity, After: coupon.Quantity - 1}}, GoldBefore: gold})
}

func processInheritance567(ctx context.Context, store *characters.Store, role characters.Role, c catalog.Starter, eq *catalog.PVFEquipmentLookup, rules catalog.Inheritance567, raw []byte, seq uint16) (characters.EnhanceResult, error) {
	var zero characters.EnhanceResult
	pairs, err := gamewire.DecodeInheritance567(raw)
	if err != nil {
		return zero, err
	}
	if eq == nil || len(rules.Payments) == 0 {
		return zero, fmt.Errorf("inheritance source unavailable")
	}
	key, hash := utilityIdentity567(role.ID, 1722, seq, raw)
	if resp, found, err := store.LookupItemUseReplay(ctx, role.ID, key, hash); err != nil || found {
		return characters.EnhanceResult{Response: resp, Replayed: found}, err
	}
	list, err := store.Items(ctx, role.ID)
	if err != nil {
		return zero, err
	}
	gold, err := store.Gold(ctx, role.ID)
	if err != nil {
		return zero, err
	}
	seen := map[int64]bool{}
	costs := map[uint32]uint64{}
	var changes []characters.EquipUtilityChange567
	for _, pair := range pairs {
		cost, ok := rules.Payments[pair.Payment]
		if !ok {
			return zero, fmt.Errorf("invalid inheritance cost option")
		}
		costs[pair.Payment] += uint64(cost)
		if costs[pair.Payment] > math.MaxUint32 {
			return zero, fmt.Errorf("inheritance cost overflow")
		}
		a, ok := findSlotItem(list, pair.A.Space, uint16(pair.A.Slot))
		if !ok || a.ID <= 0 || a.Template != pair.A.Template || seen[a.ID] {
			return zero, fmt.Errorf("inheritance source stale")
		}
		seen[a.ID] = true
		b, ok := findSlotItem(list, pair.B.Space, uint16(pair.B.Slot))
		if !ok || b.ID <= 0 || b.Template != pair.B.Template || seen[b.ID] {
			return zero, fmt.Errorf("inheritance destination stale")
		}
		seen[b.ID] = true
		da, ok := eq.Item(a.Template)
		if !ok {
			return zero, fmt.Errorf("inheritance source absent")
		}
		db, ok := eq.Item(b.Template)
		if !ok {
			return zero, fmt.Errorf("inheritance destination absent")
		}
		if err = rules.RequirePair(da, db, c); err != nil {
			return zero, err
		}
		if len(a.State) != 212 || len(b.State) != 212 {
			return zero, fmt.Errorf("inheritance requires complete state")
		}
		if a.State[10]&31 == 0 && binary.LittleEndian.Uint32(a.State[14:18]) == 0 && a.State[19] == 0 && a.State[87] == 0 {
			return zero, fmt.Errorf("no source enhancement")
		}
		aa, err := characters.ExchangeInheritanceCore567(a.State, b.State)
		if err != nil {
			return zero, err
		}
		bb, err := characters.ExchangeInheritanceCore567(b.State, a.State)
		if err != nil {
			return zero, err
		}
		changes = append(changes, characters.EquipUtilityChange567{Before: a, NewDurability: a.Durability, State: aa}, characters.EquipUtilityChange567{Before: b, NewDurability: b.Durability, State: bb})
	}
	var mats []characters.StackableDelta
	for item, amount := range costs {
		if item == 0 {
			continue
		}
		for _, stack := range list {
			if stack.ID != 0 || stack.Space != 0 || stack.Template != item || stack.Quantity == 0 || stack.Slot < 3 {
				continue
			}
			n := min(uint64(stack.Quantity), amount)
			if n > 0 {
				mats = append(mats, characters.StackableDelta{Slot: stack.Slot, Template: item, Before: stack.Quantity, After: stack.Quantity - uint32(n)})
				amount -= n
			}
		}
		if amount != 0 {
			return zero, fmt.Errorf("insufficient bag materials; vault payment not verified")
		}
	}
	if uint64(gold) < costs[0] {
		return zero, fmt.Errorf("insufficient inheritance gold")
	}
	return store.CommitEquipUtility567(ctx, characters.EquipUtilityCommit567{Role: role.ID, Key: key, Hash: hash, Mode: "inherit", Response: gamewire.EncodeInheritance567(pairs), Changes: changes, Materials: mats, GoldBefore: gold, GoldCost: uint32(costs[0])})
}
