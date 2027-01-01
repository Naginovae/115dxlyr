package main

import (
	"context"
	"fmt"
	"sort"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func explorerRosterAction567(store *characters.Store, actor int64, command uint16, server byte, plain []byte, operation string, inTown bool) ([]byte, error) {
	class, target, err := gamewire.DecodeExplorerRosterAction567(command, plain, server)
	if err != nil {
		return nil, err
	}
	ctx := context.Background()
	if command == 1470 {
		if !inTown {
			return nil, fmt.Errorf("explorer roster changes require a loaded town actor")
		}
		if err := store.SetExplorerRoster(ctx, actor, 0, class, operation, true); err != nil {
			return nil, err
		}
		return []byte{1}, nil
	}
	roster, err := store.ExplorerRoster(ctx, actor, &class)
	if err != nil {
		return nil, err
	}
	if command == 1468 {
		sort.Slice(roster.Candidates, func(i, j int) bool { return roster.Candidates[i].ID < roster.Candidates[j].ID })
		return gamewire.ExplorerCandidatesReply567(server, roster.Candidates)
	}
	if !inTown {
		return nil, fmt.Errorf("explorer roster changes require a loaded town actor")
	}
	for _, role := range roster.Candidates {
		if role.ID != target {
			continue
		}
		reply, err := gamewire.ExplorerRegistrationReply567(server, role)
		if err != nil {
			return nil, err
		}
		if err := store.SetExplorerRoster(ctx, actor, target, class, operation, true); err != nil {
			return nil, err
		}
		return reply, nil
	}
	return nil, fmt.Errorf("explorer roster candidate invalid")
}
