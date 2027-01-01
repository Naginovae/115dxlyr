package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func saveSkillSwitchCN(store *characters.Store, role characters.Role, starter catalog.Starter, raw []byte) error {
	state, err := gamewire.DecodeSkillSwitchCN(raw)
	if err != nil {
		return err
	}
	p, err := starter.Profession(role.Profession)
	if err != nil {
		return err
	}
	for i := 0; i < 20; i += 4 {
		id := binary.LittleEndian.Uint16(state[i:])
		if _, ok := p.SkillDefinitions[id]; id != 0 && !ok {
			return fmt.Errorf("unknown switched skill %d", id)
		}
	}
	return store.SaveSkillSwitchCN(context.Background(), role.ID, state)
}

func restoreSkillSwitchCN(store *characters.Store, role characters.Role, starter catalog.Starter) ([]byte, error) {
	state, err := store.LoadSkillSwitchCN(context.Background(), role.ID)
	if err != nil || len(state) == 0 {
		return nil, err
	}
	p, err := starter.Profession(role.Profession)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 20; i += 4 {
		id := binary.LittleEndian.Uint16(state[i:])
		if _, ok := p.SkillDefinitions[id]; id != 0 && !ok {
			clear(state[i : i+4])
		}
	}
	state, err = gamewire.DecodeSkillSwitchCN(state)
	if err != nil {
		return nil, err
	}
	if len(bytes.Trim(state, "\x00")) == 0 {
		return nil, nil
	}
	// Old implementation sent explicitly 16-byte padded N2071.
	return append(state, make([]byte, 12)...), nil
}
