package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// The shop debits its silver coins at purchase. Keep this local to the three
// known Odyssey scripts so other medicine material conditions remain intact.
func installOdysseyMedicines(m *shopMedicines, t *catalog.UpgradeTicketCatalog) error {
	if m.client == nil {
		m.client = map[uint32]catalog.ShopMedicine{}
	}
	if m.fatigue.Items == nil {
		m.fatigue.Items = map[uint32]catalog.FatiguePotion{}
	}
	for _, id := range []uint32{10418028, 10418029, 10419343} {
		def, ok := t.StackableDef(id)
		if !ok {
			continue
		}
		s := def.Source
		cost := catalog.SectionTokens(s, "[need material]")
		if len(cost) != 2 || cost[0].Value != 10418036 || cost[1].Value <= 0 {
			return fmt.Errorf("unexpected Odyssey shop price for %d", id)
		}
		for j, c := range s.Cells {
			if c.Type == 3 && c.Text == "[need material]" && j+3 < len(s.Cells) && s.Cells[j+3].Text == "[/need material]" {
				s.Cells = append(append([]pvf.Token(nil), s.Cells[:j]...), s.Cells[j+4:]...)
				break
			}
		}
		switch id {
		case 10419343:
			p, err := catalog.ParseFatiguePotion(id, s)
			if err != nil {
				return err
			}
			m.fatigue.Items[id] = p
			m.client[id] = catalog.ShopMedicine{}
		case 10418028:
			r, err := catalog.ParseShopMedicine(id, s)
			if err != nil {
				return err
			}
			m.client[id] = r
		case 10418029:
			// Both percentage and flat boosts are applied by the client after
			// S44. ParseShopMedicine permits flat boosts only.
			stats := catalog.SectionTokens(s, "[stat change]")
			duration := catalog.SectionTokens(s, "[stat change duration]")
			cool := catalog.SectionTokens(s, "[cool time]")
			group := catalog.SectionTokens(s, "[cooltime group]")
			if def.Kind != "[waste]" || def.MinimumLevel != 1 || len(stats) != 15 || stats[0].Text != "%" || stats[1].Value != 3 || stats[2].Text != "physical attack bonus" ||
				stats[3].Text != "%" || stats[4].Value != 3 || stats[5].Text != "magical attack bonus" ||
				len(duration) != 2 || duration[0].Value != 60000 || duration[1].Text != "myself" ||
				len(cool) != 1 || cool[0].Value != 60000 || len(group) != 1 || group[0].Value != 14 {
				return fmt.Errorf("unsupported Odyssey strengthening effect")
			}
			m.client[id] = catalog.ShopMedicine{Template: id, MinimumLevel: uint32(def.MinimumLevel), CooldownMS: uint32(cool[0].Value), Group: uint32(group[0].Value)}
		}
	}
	return nil
}

// Party frames use skin page 0, independent of the two damage-font slots.
// Its three defaults are taken from the skin list (party, request, info BG).
func odysseyFrameSnapshot(store *characters.Store, role int64) ([]entryPacket, error) {
	owned, selected, err := store.OdysseyFrame(context.Background(), role)
	if err != nil || !owned {
		return nil, err
	}
	return odysseyOwnedFrame(selected), nil
}

func odysseyOwnedFrame(selected bool) []entryPacket {
	le := binary.LittleEndian
	ids := [4]uint32{20000, 20078, 50000, 60000}
	b := make([]byte, 48)
	le.PutUint16(b[1:], uint16(len(ids)))
	for j, id := range ids {
		le.PutUint32(b[3+8*j:], id)
	}
	p := make([]byte, 24)
	le.PutUint32(p[1:], 20000)
	if selected {
		le.PutUint32(p[1:], 20078)
	}
	le.PutUint32(p[5:], 50000)
	le.PutUint32(p[9:], 60000)
	return []entryPacket{{"odyssey_frame_owned", 0, 1545, b}, {"odyssey_frame_selected", 0, 1546, p}}
}

func handleOdysseyItem(store *characters.Store, role characters.Role, op uint16, p []byte, town bool, t *catalog.UpgradeTicketCatalog, frames ...*catalog.FrameSkinCatalog567) ([]entryPacket, bool, error) {
	ctx := context.Background()
	le := binary.LittleEndian
	fail := func(err error) ([]entryPacket, bool, error) {
		body := characters.Refusal()
		if op == 507 {
			body = shopMedicineRefusal507(p)
		} else if op == 44 {
			body = shopMedicineRefusal44(p)
		}
		out := []entryPacket{{"odyssey_item_rejected", 1, op, body}}
		if errors.Is(err, characters.ErrMedicineCooldown) {
			if msg, e := gamewire.SystemNotice(uint16(role.ID), "旅程记录尚在冷却中，每30分钟可查看一次。"); e == nil {
				out = append(out, entryPacket{"odyssey_memory_cooldown", 0, 12, msg})
			}
		}
		return out, true, err
	}
	if op == 44 && len(p) >= 11 {
		id := le.Uint32(p[7:])
		if odysseyBox(id) {
			return fail(fmt.Errorf("Odyssey box requires a C160 selection or quantity"))
		}
		if id != catalog.OdysseySilver567 && id != catalog.OdysseyGold567 && id != 10420562 && id != 10420563 {
			return nil, false, nil
		}
		if !town || t == nil || len(p) != 16 || p[2] != 0 || le.Uint32(p[11:]) != 0 || p[15] != 0 {
			return fail(fmt.Errorf("invalid Odyssey town action"))
		}
		slot := le.Uint16(p)
		ack := make([]byte, 32)
		ack[0] = 1
		copy(ack[1:], p[:11])
		if id == 10420562 || id == 10420563 {
			// Avoid treating a [waste] skin as a generic potion if submitted
			// through the normal stackable button instead of the ETC action.
			out, err := useOdysseyKeepsake(store, role, t, slot, id, frames...)
			if err != nil {
				return fail(err)
			}
			return append([]entryPacket{{"odyssey_item_used", 1, 44, ack}}, out...), true, nil
		}
		// The currency is an unlimited [open shop] action. Only the actual
		// exchange debits it. Reconcile the full slot after the client action.
		def, ok := t.StackableDef(id)
		action := catalog.SectionTokens(def.Source, "[action type]")
		if !ok || def.Kind != "[unlimited waste]" || len(action) != 2 || action[0].Text != "[open shop]" || uint32(action[1].Value) != catalog.OdysseyShopID567 {
			return fail(fmt.Errorf("unverified Odyssey shop item"))
		}
		eligible, err := store.OdysseyShopEligible567(ctx, role.ID)
		if err != nil {
			return fail(err)
		}
		if !eligible {
			return fail(characters.ErrOdysseyShopRole567)
		}
		items, err := store.Items(ctx, role.ID)
		if err != nil {
			return fail(err)
		}
		item, ok := findSlotItem(items, 0, slot)
		if !ok || item.Template != id || item.Quantity == 0 {
			return fail(fmt.Errorf("missing Odyssey coin"))
		}
		return []entryPacket{
			{"odyssey_coin_shop", 1, 44, ack},
			{"odyssey_coin_quantity", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(item)}, false)},
		}, true, nil
	}
	if op == 1565 && len(p) >= 12 && le.Uint32(p) == 0 {
		skin := le.Uint32(p[8:])
		if skin != 20078 && skin != 20000 {
			return nil, false, nil
		}
		if !town || len(p) != 88 || le.Uint32(p[4:]) != 0 || le.Uint32(p[12:]) != 50000 || le.Uint32(p[16:]) != 60000 || len(bytes.Trim(p[20:], "\x00")) != 0 {
			return fail(fmt.Errorf("invalid Odyssey party frame selection"))
		}
		if err := store.SelectOdysseyFrame(ctx, role.ID, skin == 20078); err != nil {
			return fail(err)
		}
		snap := odysseyOwnedFrame(skin == 20078)
		ack := make([]byte, 96)
		ack[0] = 1
		copy(ack[1:], p)
		return append(snap, entryPacket{"odyssey_frame_applied", 1, 1565, ack}), true, nil
	}
	if op != 507 || len(p) < 11 {
		return nil, false, nil
	}
	action := le.Uint32(p[7:])
	if action != 401 && action != 198 && action != 169 {
		return nil, false, nil
	}
	slot := le.Uint16(p)
	id := uint32(10420563)
	if action != 401 {
		// Damage fonts share the registration actions. Defer unrelated slots
		// and let the transaction recheck the exact template on consumption.
		items, err := store.Items(ctx, role.ID)
		if err != nil {
			return fail(err)
		}
		src, ok := findSlotItem(items, 0, slot)
		if !ok || src.Template != 10420562 {
			return nil, false, nil
		}
		id = src.Template
	}
	var want [80]byte
	le.PutUint16(want[:], slot)
	le.PutUint32(want[7:], action)
	want[63] = 1
	if !town || t == nil || !bytes.Equal(p, want[:]) {
		return fail(fmt.Errorf("invalid Odyssey item use"))
	}
	out, err := useOdysseyKeepsake(store, role, t, slot, id, frames...)
	if err != nil {
		return fail(err)
	}
	ack := make([]byte, 16)
	ack[0], ack[8] = 1, 1
	le.PutUint16(ack[1:], slot)
	le.PutUint32(ack[4:], action)
	return append([]entryPacket{{"odyssey_item_used", 1, 507, ack}}, out...), true, nil
}

func useOdysseyKeepsake(store *characters.Store, role characters.Role, t *catalog.UpgradeTicketCatalog, slot uint16, id uint32, frames ...*catalog.FrameSkinCatalog567) ([]entryPacket, error) {
	def, ok := t.StackableDef(id)
	rule := catalog.SectionTokens(def.Source, "[action type]")
	valid := def.Kind == "[waste]" && id == 10420562 && len(rule) == 2 && rule[0].Text == "[add skin storage]" && rule[1].Value == 20078
	if id == 10420563 {
		cool := catalog.SectionTokens(def.Source, "[cool time]")
		valid = def.Kind == "[unlimited waste]" && len(rule) == 1 && rule[0].Text == "[arad odyssey memory]" && len(cool) == 1 && cool[0].Value == 1800000
	}
	if !ok || !valid || int32(role.Level) < def.MinimumLevel {
		return nil, fmt.Errorf("missing Odyssey keepsake definition")
	}
	if id == 10420562 && len(frames) > 0 && frames[0] != nil {
		// 567 uses the unified storage for every registered frame, including
		// the legacy C44 item use path that otherwise sends a tiny page0 subset.
		frame := frames[0]
		ctx := context.Background()
		unlock, handled, err := t.FrameFontUnlock567(id, frame, nil)
		if err != nil || !handled {
			return nil, fmt.Errorf("missing native Odyssey frame unlock: %v", err)
		}
		fresh, err := store.RegisterFrameFont567(ctx, role.ID, slot, unlock, frame, func(uint32) bool { return false }, false, time.Now())
		if err != nil {
			return nil, err
		}
		if !fresh {
			return nil, fmt.Errorf("Odyssey team frame already owned")
		}
		state, err := store.FrameSkins567(ctx, role.ID, frame.Defaults, frame.RaidDefault, frame.Family)
		if err != nil {
			return nil, err
		}
		owned, err := skinOwnedPacket567(0, state.Character, state.Account)
		if err != nil {
			return nil, err
		}
		items, err := store.Items(ctx, role.ID)
		if err != nil {
			return nil, err
		}
		gold, err := store.Gold(ctx, role.ID)
		if err != nil {
			return nil, err
		}
		return []entryPacket{owned, {"odyssey_frame_inventory", 0, 13, gamewire.MainInventorySnapshot(items, gold)}}, nil
	}
	item, err := store.UseOdysseyKeepsake(context.Background(), role.ID, slot, id, time.Now())
	if err != nil {
		return nil, err
	}
	var out []entryPacket
	if id == 10420562 {
		// First registration starts on the default frame. No further DB
		// query can turn an already committed use into a failure response.
		out = odysseyOwnedFrame(false)
	}
	row := gamewire.EmptyItemRecord(slot)
	if item.Quantity > 0 {
		row = gamewire.StoredItemRecord(item)
	}
	out = append(out, entryPacket{"odyssey_item_inventory", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)})
	return out, nil
}
