package main

import (
	"context"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"errors"
	"fmt"
	"time"
)

func decorationSkinSnapshot567(store *characters.Store, role int64, c *catalog.DecorationSkinCatalog567) ([]entryPacket, error) {
	var out []entryPacket
	for _, cat := range []byte{7, 8} {
		s, e := store.DecorationSkins567(context.Background(), role, cat, c)
		if e != nil {
			return nil, e
		}
		p, e := skinOwnedPacket567(cat, s.Character, s.Account)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
		p, e = skinSelectedPacket567(uint32(cat), []uint32{s.Selected}, nil)
		if e != nil {
			return nil, e
		}
		out = append(out, p)
	}
	return out, nil
}
func selectDecorationSkin567(store *characters.Store, role int64, c *catalog.DecorationSkinCatalog567, b []byte, town bool) ([]entryPacket, bool, error) {
	if len(b) < 4 {
		return nil, false, nil
	}
	cat := binary.LittleEndian.Uint32(b)
	if cat != 7 && cat != 8 {
		return nil, false, nil
	}
	req, e := parseSkinSelect567(b)
	if !town || e != nil {
		return nil, true, fmt.Errorf("invalid decoration selection: %v", e)
	}
	s, e := store.SelectDecorationSkin567(context.Background(), role, byte(cat), req.IDs[0], c)
	if e != nil {
		return nil, true, e
	}
	selected, e := skinSelectedPacket567(cat, []uint32{s.Selected}, nil)
	if e != nil {
		return nil, true, e
	}
	ack, e := skinSelectAck567(b)
	if e != nil {
		return nil, true, e
	}
	return []entryPacket{selected, ack}, true, nil
}
func registerDecorationSkin567(store *characters.Store, role characters.Role, job string, c *catalog.DecorationSkinCatalog567, tickets *catalog.UpgradeTicketCatalog, b []byte, seq uint16, town bool) ([]entryPacket, bool, error) {
	if c == nil || tickets == nil {
		return nil, false, nil
	}
	if len(b) < 11 {
		return nil, false, nil
	}
	action := binary.LittleEndian.Uint32(b[7:])
	if action != 169 && action != 198 && action != 199 {
		return nil, false, nil
	}
	slot := binary.LittleEndian.Uint16(b)
	_, _, parseErr := parseSkinRegister567(b)
	ctx := context.Background()
	digest := sha256.Sum256(b)
	key := fmt.Sprintf("decoration-skin-register:%d:%d:%x", role.ID, seq, digest[:8])
	items, e := store.Items(ctx, role.ID)
	if e != nil {
		return nil, false, e
	}
	found := false
	for _, it := range items {
		if it.Space != 0 || it.Slot != slot {
			continue
		}
		script, e := tickets.StackableScript(it.Template)
		if e == nil {
			_, found = c.Registration(script)
		}
		break
	}
	if !found {
		saved, known, e := store.LookupItemUseReplay(ctx, role.ID, key, digest[:])
		if e != nil || !known || len(saved) != 9 {
			return nil, false, e
		}
	}
	fail := func(code uint16, e error) ([]entryPacket, bool, error) {
		fail := make([]byte, 16)
		binary.LittleEndian.PutUint16(fail[1:], code)
		copy(fail[3:6], b[:3])
		copy(fail[6:10], b[7:11])
		return []entryPacket{{"decoration_skin_register_failed", 1, 507, fail}}, true, e
	}
	if !town || parseErr != nil {
		return fail(1, fmt.Errorf("invalid decoration town request: %v", parseErr))
	}
	receipt, e := store.RegisterDecorationSkin567(ctx, role.ID, c, slot, key, b, func(id uint32, lv byte, n uint32, state []byte) (catalog.DecorationSkinRegistration567, error) {
		script, e := tickets.StackableScript(id)
		if e != nil {
			return catalog.DecorationSkinRegistration567{}, e
		}
		return c.CheckRegistration(tickets, script, int(lv), job, n, state, time.Now())
	})
	if errors.Is(e, characters.ErrDecorationSkinOwned567) {
		return fail(20, e)
	}
	if e != nil {
		return fail(1, e)
	}
	ack, e := skinRegisterAck567(b)
	if e != nil {
		return nil, true, e
	}
	state, e := store.DecorationSkins567(ctx, role.ID, receipt.Category, c)
	if e != nil {
		return []entryPacket{ack}, true, fmt.Errorf("committed decoration ownership refresh: %w", e)
	}
	owned, e := skinOwnedPacket567(receipt.Category, state.Character, state.Account)
	if e != nil {
		return []entryPacket{ack}, true, e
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
	return append(out, entryPacket{"decoration_skin_inventory_refreshed", 0, 13, gamewire.MainInventorySnapshot(latest, gold)}), true, nil
}
