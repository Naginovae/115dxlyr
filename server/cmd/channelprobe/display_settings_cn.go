package main

import (
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
	"time"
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

func roleDisplayCN(ctx context.Context, s *characters.Store, role int64) ([]byte, error) {
	options, e := s.DisplaySettingsCN(ctx)
	if e != nil {
		return nil, e
	}
	delete(options, 1) // prior V7 account-wide key1 is not a per-role value.
	if role > 0 {
		v, known, e := s.CharacterDisplayEffect567(ctx, role)
		if e != nil {
			return nil, e
		}
		if known {
			options[1] = uint16(v)
		} else {
			options[1] = 1
		}
	}
	return gamewire.DisplaySnapshotCN(options)
}

type roleDisplayResult struct {
	reply          []byte
	previous, next uint8
	effect         bool
	suppressed     bool
}

func saveRoleDisplayCN(ctx context.Context, s *characters.Store, role int64, body []byte, gearChanged, timeNow time.Time) (roleDisplayResult, error) {
	var result roleDisplayResult
	values, e := gamewire.ParseDisplaySettingsCN(body)
	if e != nil {
		return result, e
	}
	reply, e := gamewire.DisplaySettingsAckCN(body)
	if e != nil {
		return result, e
	}
	result.reply = reply
	if v, ok := values[1]; ok {
		if v > 3 {
			return result, fmt.Errorf("invalid character display effect")
		}
		prev, known, e := s.CharacterDisplayEffect567(ctx, role)
		if e != nil {
			return result, e
		}
		result.previous = prev
		if !known {
			result.previous = 1
		}
		result.effect = true
		result.next = uint8(v)
		// Native client automatically uploads default1 immediately after gear change.
		if known && (prev == 2 || prev == 3) && v == 1 && !gearChanged.IsZero() && !timeNow.Before(gearChanged) && timeNow.Sub(gearChanged) < 1500*time.Millisecond {
			values[1] = uint16(prev)
			result.next = prev
			result.reply = nil
			result.suppressed = true
		}
	}
	if e = s.SaveCharacterDisplaySettings567(ctx, role, values); e != nil {
		return result, e
	}
	return result, nil
}
