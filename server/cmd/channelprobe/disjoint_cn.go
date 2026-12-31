package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

type disjointMachine struct {
	activity *activitySession
	rules    *catalog.CNDisjoint
	armory   *armoryCatalog
	stacks   *catalog.UpgradeTicketCatalog
	names    *sql.DB
}

func (m disjointMachine) exchange(ctx context.Context, store *characters.Store, role int64, key string, plain []byte) ([]characters.DisjointResult, bool, error) {
	req, err := gamewire.DecodeDisjointRequest(plain)
	if err != nil {
		return nil, false, err
	}
	if req.ToolSlot != 0xffff || !m.armory.allows(req.Context) || m.rules == nil || m.stacks == nil {
		return nil, false, fmt.Errorf("unsupported disjoint machine %d tool %d", req.Context, req.ToolSlot)
	}
	if rows, found, err := store.LookupDisjoint(ctx, role, key, plain); err != nil || found {
		return rows, found, err
	}
	items, err := store.Items(ctx, role)
	if err != nil {
		return nil, false, err
	}
	bag := map[uint16]characters.Item{}
	for _, it := range items {
		if it.ID > 0 && it.Space == 0 {
			bag[it.Slot] = it
		}
	}
	var sources []characters.Item
	var templates []uint32
	var count115 int
	var grants []characters.DisjointGrant
	defs := map[uint32]catalog.Item{}
	for _, slot := range req.SourceSlots {
		it, ok := bag[slot]
		if !ok {
			return nil, false, fmt.Errorf("equipment absent at slot %d", slot)
		}
		def, ok := m.armory.equipment.Item(it.Template)
		if !ok {
			return nil, false, fmt.Errorf("equipment %d absent from PVF", it.Template)
		}
		rewards, err := m.rules.Roll(def, it.State, m.armory.registers(req.Context))
		if err != nil {
			return nil, false, fmt.Errorf("disjoint slot %d item %d: %w", slot, it.Template, err)
		}
		for _, reward := range rewards {
			stack, ok := defs[reward.Template]
			if !ok {
				stack, ok = m.stacks.StackableDef(reward.Template)
				if !ok {
					return nil, false, fmt.Errorf("unresolved disjoint material %d", reward.Template)
				}
				defs[reward.Template] = stack
			}
			grants = append(grants, characters.DisjointGrant{Template: reward.Template, Count: reward.Count, Kind: stack.Kind, StackLimit: stack.StackLimit})
		}
		sources = append(sources, it)
		if def.MinimumLevel == 115 {
			count115++
		}
		templates = append(templates, it.Template)
	}
	credits, err := m.armory.credits(templates, req.Context)
	if err != nil {
		return nil, false, err
	}
	// A character restored before the journal was deployed may not have a
	// seed yet. Check its snapshot before making any destructive exchange.
	if _, err = m.armory.snapshot(store, role, items, m.names); err != nil {
		return nil, false, err
	}
	rows, replay, err := store.DisjointEquipmentOnce(ctx, role, key, plain, sources, grants, credits)
	if err == nil && !replay && len(sources) > 0 && m.activity != nil && m.activity.role == role {
		e := characters.MiracleNoteEvent{Disjoint: len(sources), Disjoint115: count115, CarnivalEvent: characters.CarnivalEvent{Key: "disjoint:" + key}}
		m.activity.report("miracle-disjoint", m.activity.note(e))
	}
	return rows, replay, err
}

func (m disjointMachine) refresh(ctx context.Context, store *characters.Store, role int64, req gamewire.DisjointRequest, rows []characters.DisjointResult) ([]gamewire.RaidPacket, error) {
	items, err := store.Items(ctx, role)
	if err != nil {
		return nil, err
	}
	gold, err := store.Gold(ctx, role)
	if err != nil {
		return nil, err
	}
	snapshot, err := m.armory.snapshot(store, role, items, m.names)
	if err != nil {
		return nil, err
	}
	success := gamewire.RaidPacket{Kind: 1, ID: 26, Body: gamewire.DisjointSuccessCN(req, rows, gold)}
	inventory := gamewire.RaidPacket{ID: 13, Body: gamewire.MainInventorySnapshot(items, gold)}
	journal := gamewire.RaidPacket{ID: 2610, Body: snapshot}
	if m.armory.journalWindow(req.Context) {
		return []gamewire.RaidPacket{inventory, journal, success}, nil
	}
	return []gamewire.RaidPacket{success, inventory, journal}, nil
}

func disjointRejected(role int64, err error) []gamewire.RaidPacket {
	code := byte(19)
	message := "分解失败，请检查装备是否锁定、可分解，或重新选择装备。"
	if errors.Is(err, characters.ErrDisjointBagFull) {
		code = 4
		message = "分解材料栏空间不足，请先整理背包。"
	}
	return []gamewire.RaidPacket{
		{Kind: 1, ID: 26, Body: gamewire.DisjointFailureCN(code)},
		{ID: 12, Body: entryNotice(uint16(role), entryDenied(message))},
	}
}
