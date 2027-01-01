package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"time"
)

// The original C44 success identifies the native owl that opens the window.
// Refresh all three actual vault pages afterwards, exactly like old C# Storage.SendAsync.
func handleStorageOwl567(store *characters.Store, role int64, source *catalog.UpgradeTicketCatalog, p []byte, inTown, nativeAccount bool, now time.Time) ([]entryPacket, bool, error) {
	if len(p) < 11 {
		return nil, false, nil
	}
	id := binary.LittleEndian.Uint32(p[7:])
	r, handled, e := source.StorageOwl567(id)
	if !handled {
		return nil, false, nil
	}
	if e != nil {
		return nil, true, e
	}
	if len(p) != 16 || p[2] != 0 || p[15] != 0 || binary.LittleEndian.Uint32(p[11:]) != 0 || !inTown {
		return nil, true, fmt.Errorf("storage owl requires carried item in town")
	}
	ctx := context.Background()
	// Prepare every page before recording cooldown: a broken vault must not be
	// acknowledged as successfully open or consume a cooldown.
	pages := []entryPacket{}
	for _, space := range []byte{characters.VaultSpace, characters.SecondVaultSpace, characters.AccountVaultSpace} {
		v, e := store.VaultPage(ctx, role, space)
		if e != nil {
			return nil, true, e
		}
		body := gamewire.VaultListCN(v)
		if nativeAccount && space == characters.AccountVaultSpace {
			body, e = gamewire.AccountVaultBody(characters.AccountVaultState{Capacity: v.Capacity, Gold: v.Gold, Items: v.Items})
			if e != nil {
				return nil, true, e
			}
		}
		pages = append(pages, entryPacket{"owl_vault_snapshot", 0, 13, body})
	}
	item, e := store.UseStorageOwl567(ctx, role, binary.LittleEndian.Uint16(p), r, now)
	if e != nil {
		return nil, true, e
	}
	ack := make([]byte, 32)
	ack[0] = 1
	copy(ack[1:], p[:11])
	out := []entryPacket{{"storage_owl_opened", 1, 44, ack}, {"storage_owl_preserved", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(item)}, false)}}
	return append(out, pages...), true, nil
}
