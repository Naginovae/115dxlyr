package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
)

// C593 legacy success envelope, not confirmed on 56.7.15; gated separately.
func expertEnchant567(store *characters.Store, role characters.Role, plain []byte, key string, inTown bool, rules *catalog.OrdinaryEnchant, starter catalog.Starter, source string, send func(byte, uint16, []byte) error) (bool, error) {
	failure := func() (bool, error) {
		b := make([]byte, 8)
		binary.LittleEndian.PutUint16(b[1:], 19)
		return false, send(1, 593, b)
	}
	if !inTown || rules == nil {
		return failure()
	}
	prof, err := starter.Profession(role.Profession)
	if err != nil {
		return failure()
	}
	result, err := store.ExpertEnchant567(context.Background(), role.ID, key, plain, rules, prof.Job, source, nil)
	if err != nil {
		return failure()
	}
	b := make([]byte, 24)
	b[0] = 1
	if result.Outcome.Success {
		b[1] = 1
	}
	binary.LittleEndian.PutUint32(b[2:], result.Outcome.State.Experience)
	binary.LittleEndian.PutUint32(b[7:], result.Outcome.State.Endurance)
	binary.LittleEndian.PutUint32(b[11:], result.Outcome.Level)
	binary.LittleEndian.PutUint32(b[15:], uint32(result.Outcome.Rarity))
	if err = send(1, 593, b); err != nil {
		return false, err
	}
	items, err := store.Items(context.Background(), role.ID)
	if err != nil {
		return false, err
	}
	gold, err := store.Gold(context.Background(), role.ID)
	if err != nil {
		return false, err
	}
	if err = send(0, 13, gamewire.MainInventorySnapshot(items, gold)); err != nil {
		return false, err
	}
	state, err := store.ProjectedExpertJob567(context.Background(), role.ID)
	if err != nil {
		return false, err
	}
	info, err := gamewire.ExpertJobInfo(state)
	if err != nil {
		return false, err
	}
	return true, send(0, 205, info)
}
