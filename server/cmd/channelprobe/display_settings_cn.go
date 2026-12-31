package main

import (
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
)

// CN sends account options before the roster and again before selection.
// An empty settings group is a real snapshot. Never infer a scale from
// desktop DPI or persist a client-specific option until the client sends it.
func accountDisplayCN(ctx context.Context, store *characters.Store) ([]byte, error) {
	options, err := store.DisplaySettingsCN(ctx)
	if err != nil {
		return nil, err
	}
	return gamewire.DisplaySnapshotCN(options)
}

func saveDisplayCN(ctx context.Context, store *characters.Store, body []byte) ([]byte, error) {
	values, err := gamewire.ParseDisplaySettingsCN(body)
	if err != nil {
		return nil, err
	}
	reply, err := gamewire.DisplaySettingsAckCN(body)
	if err != nil {
		return nil, err
	}
	if err = store.SaveDisplaySettingsCN(ctx, values); err != nil {
		return nil, fmt.Errorf("display options not saved: %w", err)
	}
	return reply, nil
}
