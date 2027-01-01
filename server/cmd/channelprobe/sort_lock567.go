package main

import (
	"context"
	"crypto/sha256"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
)

func processSortLock567(ctx context.Context, store *characters.Store, role int64, op uint16, body []byte, seq uint16, session string) (characters.EnhanceResult, error) {
	var zero characters.EnhanceResult
	if op != 705 && op != 706 || session == "" {
		return zero, fmt.Errorf("invalid sort lock request")
	}
	space, slot, err := gamewire.DecodeSortLock567(body)
	if err != nil {
		return zero, err
	}
	hash := sha256.Sum256(body)
	key := fmt.Sprintf("sort-lock:%s:%d:%d", session, op, seq)
	if resp, ok, err := store.LookupItemUseReplay(ctx, role, key, hash[:]); ok || err != nil {
		return characters.EnhanceResult{Response: resp, Replayed: ok}, err
	}
	list, err := store.Items(ctx, role)
	if err != nil {
		return zero, err
	}
	item, ok := findSlotItem(list, space, slot)
	if !ok || item.ID <= 0 {
		return zero, fmt.Errorf("sort lock needs an owned equipment instance")
	}
	return store.CommitSortLock567(ctx, role, item, op == 705, key, hash[:], gamewire.EncodeSortLock567(space, slot, true))
}
