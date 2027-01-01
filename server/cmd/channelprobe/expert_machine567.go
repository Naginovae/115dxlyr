package main

import (
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
)

// Not enabled by default until the actual 56.7.15 request/response is observed.
func expertMachine567(store *characters.Store, role characters.Role, op uint16, plain []byte, key string, inTown bool, send func(byte, uint16, []byte) error) error {
	if !inTown || len(plain) != 0 {
		return send(1, op, gamewire.ExpertMachineFailure567(19))
	}
	result, err := store.MaintainExpertMachine567(context.Background(), role.ID, key, op)
	if err != nil {
		return send(1, op, gamewire.ExpertMachineFailure567(19))
	}
	reply, err := gamewire.ExpertMachineReply567(op, result)
	if err != nil {
		return err
	}
	if err = send(1, op, reply); err != nil {
		return err
	}
	state, err := store.ProjectedExpertJob567(context.Background(), role.ID)
	if err != nil {
		return err
	}
	info, err := gamewire.ExpertJobInfo(state)
	if err != nil {
		return fmt.Errorf("expert projection: %w", err)
	}
	return send(0, 205, info)
}
