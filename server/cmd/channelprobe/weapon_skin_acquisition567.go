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
	"time"
)

func weaponSkinAcquisition567(store *characters.Store, role characters.Role, op uint16, p []byte, seq uint16, town bool, gear *catalog.PVFEquipmentLookup, stacks *catalog.UpgradeTicketCatalog, eligible func(uint32) bool) ([]entryPacket, bool, error) {
	ctx := context.Background()
	le := binary.LittleEndian
	fail := func(status uint16, e error) ([]entryPacket, bool, error) {
		body := characters.Refusal()
		if op == 507 {
			body = make([]byte, 16)
			le.PutUint16(body[1:], status)
			if len(p) >= 11 {
				copy(body[3:6], p[:3])
				copy(body[6:10], p[7:11])
			}
		}
		return []entryPacket{{"weapon_skin_acquisition_rejected", 1, op, body}}, true, e
	}
	if op != 507 && op != 1592 {
		return nil, false, nil
	}
	if op == 1592 && (len(p) < 1 || p[0] != 4) {
		return nil, false, nil
	}
	if op == 507 && (len(p) < 11 || (le.Uint32(p[7:]) != 169 && le.Uint32(p[7:]) != 198 && le.Uint32(p[7:]) != 199)) {
		return nil, false, nil
	}
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return nil, false, err
	}
	if op == 507 {
		var product characters.Item
		for _, i := range items {
			if i.Space == 0 && i.Slot == le.Uint16(p) && characters.IsWeaponSkinProduct567(i.Template) {
				product = i
				break
			}
		}
		digest := sha256.Sum256(p)
		key := fmt.Sprintf("weapon-skin-register:%d:%d:%x", role.ID, seq, digest[:8])
		if product.Template == 0 {
			// Do not steal unrelated occupied slots or other skin categories.
			occupied := false
			for _, i := range items {
				if i.Space == 0 && i.Slot == le.Uint16(p) {
					occupied = true
					break
				}
			}
			if !occupied {
				if saved, found, e := store.LookupItemUseReplay(ctx, role.ID, key, digest[:]); e == nil && found {
					return []entryPacket{{"weapon_skin_registration_replay", 1, 507, saved}}, true, nil
				}
			}
			return nil, false, nil
		}
		var want [80]byte
		copy(want[:2], p[:2])
		copy(want[7:11], p[7:11])
		want[63] = 1
		if !town || !bytes.Equal(want[:], p) || product.ID == 0 {
			return fail(1, fmt.Errorf("invalid native weapon skin registration"))
		}
		def, ok := stacks.StackableDef(product.Template)
		if !ok || def.Kind != "[waste]" || !catalog.NativeWeaponSkinRegistration567(def.Source) {
			return fail(1, fmt.Errorf("weapon skin product absent from current PVF"))
		}
		ack := make([]byte, 16)
		ack[0] = 1
		copy(ack[1:4], p[:3])
		copy(ack[4:8], p[7:11])
		ack[8] = 1
		state, duplicate, err := store.RegisterWeaponSkinOnce567(ctx, role.ID, product.ID, product.Slot, product.Template, product.State, eligible, key, digest[:], ack)
		if err != nil {
			return fail(1, err)
		}
		if duplicate {
			return fail(20, fmt.Errorf("weapon skin already registered"))
		}
		packets, err := weaponSkinSnapshotPackets567(state)
		if err != nil {
			return fail(1, err)
		}
		// Latest self-repair source sends category 4 before C507 opens the
		// cargo UI, then sends full bags. The current native C507 reader
		// 0x14446a3a6 reads slot/space/action/count, and 0x14446a52a
		// itself deletes the consumed one-count product. A second bare
		// empty N14 can double-delete the pending UI item. Use the accepted
		// absolute main inventory N13, never reapply the selected skin.
		out := []entryPacket{packets[0], {"weapon_skin_registered", 1, 507, ack}}
		latest, listErr := store.Items(ctx, role.ID)
		if listErr != nil {
			return out, true, fmt.Errorf("committed skin bag refresh: %w", listErr)
		}
		gold, goldErr := store.Gold(ctx, role.ID)
		if goldErr != nil {
			return out, true, fmt.Errorf("committed skin gold refresh: %w", goldErr)
		}
		return append(out, entryPacket{"weapon_skin_inventory_refreshed", 0, 13, gamewire.MainInventorySnapshot(latest, gold)}), true, nil
	}
	if len(p) != 8 || p[5] != 0 || !town || gear == nil || stacks == nil {
		return fail(1, fmt.Errorf("invalid weapon skin forge request"))
	}
	recipe := le.Uint32(p[1:])
	slot := le.Uint16(p[6:])
	var moldID, productID uint32
	switch recipe {
	case 1:
		moldID, productID = 490704427, 490012391
	case 2:
		moldID, productID = 490704411, 10308800
	default:
		return fail(1, fmt.Errorf("unknown weapon skin recipe"))
	}
	digest := sha256.Sum256(p)
	key := fmt.Sprintf("weapon-skin-forge:%d:%d:%x", role.ID, seq, digest[:8])
	if saved, found, e := store.LookupItemUseReplay(ctx, role.ID, key, digest[:]); e != nil {
		return fail(1, e)
	} else if found {
		return []entryPacket{{"weapon_skin_forge_replay", 1, 1592, saved}}, true, nil
	}
	var source, mold characters.Item
	for _, i := range items {
		if i.Space != 0 {
			continue
		}
		if i.Slot == slot {
			source = i
		}
		if i.Template == moldID && i.ID == 0 && i.Quantity > 0 && (mold.Quantity == 0 || i.Slot < mold.Slot) {
			mold = i
		}
	}
	weapon, ok := gear.Item(source.Template)
	if !ok || weapon.Kind != "[weapon]" || recipe == 2 && !eligible(source.Template) {
		return fail(1, fmt.Errorf("weapon not eligible for current recipe"))
	}
	if mold.Quantity == 0 {
		return fail(1, fmt.Errorf("missing weapon skin mold"))
	}
	script, e := stacks.StackableScript(moldID)
	if e != nil {
		return fail(1, e)
	}
	if e = checkForgeMaterialScript(script, int(role.Level), time.Now()); e != nil {
		return fail(1, e)
	}
	def, ok := stacks.StackableDef(productID)
	if !ok || def.Kind != "[waste]" || !catalog.NativeWeaponSkinRegistration567(def.Source) {
		return fail(1, fmt.Errorf("weapon skin product absent from current PVF"))
	}
	product, again, e := store.ForgeWeaponSkin567(ctx, characters.WeaponSkinForge567{Role: role.ID, SourceID: source.ID, SourceSlot: slot, SourceTemplate: source.Template, SourceBefore: source.State, Recipe: recipe, MoldSlot: mold.Slot, MoldTemplate: mold.Template, MoldBefore: mold.Quantity, OperationKey: key, RequestHash: digest[:]})
	if e != nil {
		return fail(1, e)
	}
	out := []entryPacket{{"weapon_skin_forged", 1, 1592, []byte{1}}}
	if !again {
		mold.Quantity--
		r := gamewire.EmptyItemRecord(mold.Slot)
		if mold.Quantity > 0 {
			r = gamewire.StoredItemRecord(mold)
		}
		out = append(out, entryPacket{"weapon_skin_forge_inventory", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.EmptyItemRecord(slot), r, gamewire.StoredItemRecord(product)}, false)})
	}
	return out, true, nil
}
