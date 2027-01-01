package main

import (
	"context"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"errors"
	"fmt"
	"time"
)

type activeDisguise567 struct {
	Role  int64
	Kind  byte
	Form  uint32
	Until time.Time
}

func (a activeDisguise567) Active(role int64, now time.Time) bool {
	return a.Role == role && a.Kind != 0 && a.Form != 0 && now.Before(a.Until)
}
func disguiseToyEligible567(t *catalog.UpgradeTicketCatalog) func(uint32) bool {
	return func(id uint32) bool {
		if t == nil || !t.HasStackable(id) {
			return false
		}
		_, e := t.DisguiseToy567(id)
		return e == nil
	}
}
func disguiseToySnapshot567(store *characters.Store, role int64, t *catalog.UpgradeTicketCatalog) (entryPacket, error) {
	state, e := store.DisguiseToys567(context.Background(), role, disguiseToyEligible567(t))
	if e != nil {
		return entryPacket{}, e
	}
	return skinOwnedPacket567(9, state.Character, state.Account)
}
func registerDisguiseToy567(store *characters.Store, role characters.Role, job string, t *catalog.UpgradeTicketCatalog, b []byte, seq uint16, town bool) ([]entryPacket, error) {
	slot, e := gamewire.ParseDisguiseRegister567(b)
	fail := func(code uint16, e error) ([]entryPacket, error) {
		return []entryPacket{{"disguise_registration_failed", 1, 507, gamewire.DisguiseRegisterReply567(slot, code)}}, e
	}
	if e != nil || !town || t == nil {
		return fail(1, fmt.Errorf("invalid disguise registration: %v", e))
	}
	ctx := context.Background()
	digest := sha256.Sum256(b)
	key := fmt.Sprintf("disguise-register:%d:%d:%x", role.ID, seq, digest[:8])
	_, _, e = store.RegisterDisguiseToy567(ctx, role.ID, slot, key, b, disguiseToyEligible567(t), func(id uint32, level byte, n uint32, state []byte) (catalog.DisguiseToy567, error) {
		return t.CheckDisguiseRegistration567(id, int(level), job, n, state, time.Now())
	})
	if errors.Is(e, characters.ErrDecorationSkinOwned567) {
		return fail(20, e)
	}
	if e != nil {
		return fail(1, e)
	}
	ack := entryPacket{"disguise_registered", 1, 507, gamewire.DisguiseRegisterReply567(slot, 0)}
	p, e := disguiseToySnapshot567(store, role.ID, t)
	if e != nil {
		return []entryPacket{ack}, e
	}
	out := []entryPacket{p, ack}
	items, e := store.Items(ctx, role.ID)
	if e != nil {
		return out, e
	}
	gold, e := store.Gold(ctx, role.ID)
	if e != nil {
		return out, e
	}
	return append(out, entryPacket{"disguise_inventory_refreshed", 0, 13, gamewire.MainInventorySnapshot(items, gold)}), nil
}
func activateDisguiseToy567(store *characters.Store, role characters.Role, job string, t *catalog.UpgradeTicketCatalog, b []byte, seq uint16, town bool, now time.Time) (activeDisguise567, bool, error) {
	var out activeDisguise567
	r, e := gamewire.ParseDisguiseRequest567(b)
	if e != nil || !town || t == nil {
		return out, false, fmt.Errorf("invalid disguise activation: %v", e)
	}
	rule, e := t.DisguiseToy567(r.Item)
	if e != nil {
		return out, false, e
	}
	digest := sha256.Sum256(b)
	key := fmt.Sprintf("disguise-activate:%d:%d:%x", role.ID, seq, digest[:8])
	expires, replay, e := store.UseDisguiseToy567(context.Background(), role.ID, r.Item, r.Kind, r.Form, job, rule, disguiseToyEligible567(t), now, key, b)
	if e != nil {
		return out, false, e
	}
	// Never reactivate a duplicate request after clearing a local active state;
	// caller must preserve its current active state when replay=true.
	if replay {
		return out, true, nil
	}
	return activeDisguise567{role.ID, r.Kind, r.Form, expires}, false, nil
}
