package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"slices"
	"time"
)

type historyFonts567 struct {
	items   map[uint32]catalog.HistoryFont567
	skins   map[uint32]bool
	tickets *catalog.UpgradeTicketCatalog
	frames  *catalog.FrameSkinCatalog567
}

func loadHistoryFonts567(products map[uint32]catalog.HistoryProduct567, tickets *catalog.UpgradeTicketCatalog) (historyFonts567, error) {
	items, err := tickets.HistoryFonts567(products)
	if err != nil {
		return historyFonts567{}, err
	}
	f, err := loadFrameFontCatalog567(tickets)
	if err != nil {
		return historyFonts567{}, err
	}
	f.items = items
	return f, nil
}
func loadFrameFontCatalog567(tickets *catalog.UpgradeTicketCatalog) (historyFonts567, error) {
	skins, err := tickets.AllDamageFonts567()
	if err != nil {
		return historyFonts567{}, err
	}
	frames, err := tickets.FrameCatalogForSkin567()
	if err != nil {
		return historyFonts567{}, err
	}
	return historyFonts567{skins: skins, tickets: tickets, frames: frames}, nil
}
func (f historyFonts567) valid(id uint32) bool { return f.skins[id] }
func (f historyFonts567) packets(state characters.FontState567) ([]entryPacket, error) {
	ids := []uint32{catalog.NormalFont567, catalog.CumulativeFont567}
	for _, id := range state.Owned {
		if f.valid(id) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	acct := []uint32{}
	for _, id := range state.Account {
		if f.valid(id) && id != catalog.NormalFont567 && id != catalog.CumulativeFont567 && !slices.Contains(acct, id) {
			acct = append(acct, id)
		}
	}
	ids = slices.DeleteFunc(ids, func(id uint32) bool { return slices.Contains(acct, id) })
	if len(ids) == 2 && len(acct) == 0 {
		return nil, nil
	}
	owns := func(id uint32) bool { return slices.Contains(ids, id) || slices.Contains(acct, id) }
	if !owns(state.Normal) {
		state.Normal = catalog.NormalFont567
	}
	if !owns(state.Cumulative) {
		state.Cumulative = catalog.CumulativeFont567
	}
	a, e := skinOwnedPacket567(2, ids, acct, state.Expiry)
	if e != nil {
		return nil, e
	}
	b, e := skinSelectedPacket567(2, []uint32{state.Normal}, nil)
	if e != nil {
		return nil, e
	}
	c, e := skinSelectedPacket567(6, []uint32{state.Cumulative}, nil)
	if e != nil {
		return nil, e
	}
	return []entryPacket{a, b, c}, nil
}
func (f historyFonts567) snapshot(store *characters.Store, role int64) ([]entryPacket, error) {
	if len(f.skins) == 0 {
		return nil, nil
	}
	state, e := store.HistoryFonts567(context.Background(), role, f.valid)
	if e != nil {
		return nil, e
	}
	return f.packets(state)
}
func (f historyFonts567) handle(store *characters.Store, role characters.Role, op uint16, p []byte, inTown, raid bool) ([]entryPacket, bool, error) {
	if len(f.skins) == 0 {
		return nil, false, nil
	}
	ctx := context.Background()
	le := binary.LittleEndian
	fail := func(e error) ([]entryPacket, bool, error) {
		body := characters.Refusal()
		if op == 507 {
			body = shopMedicineRefusal507(p)
		}
		return []entryPacket{{"frame_font_rejected", 1, op, body}}, true, e
	}
	switch op {
	case 507:
		if len(p) < 11 {
			return nil, false, nil
		}
		action := le.Uint32(p[7:])
		if action != 169 && action != 198 && action != 199 {
			return nil, false, nil
		}
		template, e := store.BagStackableTemplate567(ctx, role.ID, le.Uint16(p))
		if e != nil {
			return nil, false, e
		}
		if template == 0 {
			return nil, false, nil
		}
		def, matched, e := f.tickets.FrameFontUnlock567(template, f.frames, f.skins)
		if !matched {
			return nil, false, e
		}
		if e != nil {
			return fail(e)
		}
		slot, _, e := parseSkinRegister567(p)
		if e != nil {
			return fail(e)
		}
		if !inTown || raid && def.ExcludeRaid {
			return fail(fmt.Errorf("skin registration outside allowed town"))
		}
		fresh, e := store.RegisterFrameFont567(ctx, role.ID, slot, def, f.frames, f.valid, raid, time.Now())
		if e != nil {
			return fail(e)
		}
		if !fresh {
			out, handled, err := fail(fmt.Errorf("skin already owned"))
			if def.PeriodDays != 0 && def.Page == 0 && len(def.IDs) == 1 {
				if family, ok := f.frames.Family(def.IDs[0]); ok && family == 2 {
					if notice, e := gamewire.SystemNotice(uint16(role.ID), "已拥有该个人信息边框，未消耗道具，可在皮肤仓库直接应用。"); e == nil {
						out = append(out, entryPacket{"frame_font_already_owned_notice", 0, 12, notice})
					}
				}
			}
			return out, handled, err
		}
		var owned entryPacket
		if def.Page == 0 {
			state, e := store.FrameSkins567(ctx, role.ID, f.frames.Defaults, f.frames.RaidDefault, f.frames.Family)
			if e != nil {
				return fail(e)
			}
			owned, e = skinOwnedPacket567(0, state.Character, state.Account, state.Expiry)
			if e != nil {
				return fail(e)
			}
		} else {
			packets, e := f.snapshot(store, role.ID)
			if e != nil || len(packets) == 0 {
				return fail(fmt.Errorf("committed font snapshot: %v", e))
			}
			owned = packets[0]
		}
		ack, e := skinRegisterAck567(p)
		if e != nil {
			return fail(e)
		}
		out := []entryPacket{owned, ack}
		latest, e := store.Items(ctx, role.ID)
		if e != nil {
			return out, true, e
		}
		gold, e := store.Gold(ctx, role.ID)
		if e != nil {
			return out, true, e
		}
		return append(out, entryPacket{"frame_font_inventory_refreshed", 0, 13, gamewire.MainInventorySnapshot(latest, gold)}), true, nil
	case 1565:
		if len(p) < 4 {
			return nil, false, nil
		}
		category := le.Uint32(p)
		if category != 2 && category != 6 {
			return nil, false, nil
		}
		req, e := parseSkinSelect567(p)
		if e != nil {
			return fail(e)
		}
		skin := req.IDs[0]
		if !inTown || !f.valid(skin) {
			return fail(fmt.Errorf("invalid damage font selection"))
		}
		if e = store.SelectFont567(ctx, role.ID, category, skin, f.valid); e != nil {
			return fail(e)
		}
		selected, e := skinSelectedPacket567(category, []uint32{skin}, nil)
		if e != nil {
			return fail(e)
		}
		ack, e := skinSelectAck567(p)
		if e != nil {
			return fail(e)
		}
		return []entryPacket{selected, ack}, true, nil
	}
	return nil, false, nil
}
