package main

import (
	"context"
	"fmt"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

type hotkeySenderCN func(byte, uint16, []byte) error

func sendHotkeysCN(send hotkeySenderCN, group byte, pair characters.HotkeysCN) error {
	for _, scope := range []byte{1, 0} {
		if scope == 1 && characters.IsSkillLockGroupCN(group) {
			continue
		}
		rows := pair.Account
		if scope == 0 {
			rows = pair.Character
		}
		body, err := gamewire.HotkeysSnapshotCN(scope, group, rows)
		if err != nil {
			return err
		}
		if err = send(0, 2822, body); err != nil {
			return err
		}
	}
	return nil
}

func restoreHotkeysCN(ctx context.Context, store *characters.Store, role int64, send hotkeySenderCN) error {
	return restoreHotkeysForVersionCN(ctx, store, role, send, false)
}

func restoreHotkeysForVersionCN(ctx context.Context, store *characters.Store, role int64, send hotkeySenderCN, characterSettingsOwnsLocks bool) error {
	groups := []byte{3, 4, 7}
	if !characterSettingsOwnsLocks {
		groups = append(groups, 19, 20)
	}
	// 56.7.15 restores character options 19/20 through N2821. Never
	// overwrite that snapshot with a second N2822 from the older store.
	for _, group := range groups {
		state, err := store.LoadHotkeysCN(ctx, role, group)
		if err != nil {
			return fmt.Errorf("load keyboard group %d: %w", group, err)
		}
		if err = sendHotkeysCN(send, group, state); err != nil {
			return err
		}
	}
	return nil
}

// Validate and commit before constructing a success response. The chat
// group uses only the two snapshots, not the keyboard's six-byte ACK rows.
func saveHotkeysCN(ctx context.Context, store *characters.Store, role int64, body []byte, send hotkeySenderCN) error {
	rows, err := gamewire.ParseHotkeysCN(body)
	if err != nil {
		return err
	}
	state, err := store.SaveHotkeysCN(ctx, role, body[1], body[2], rows)
	if err != nil {
		return err
	}
	ack, err := gamewire.HotkeysAckCN(body, state.Account != nil, state.Character != nil)
	if err != nil {
		return err
	}
	if ack != nil {
		if err = send(1, 2377, ack); err != nil {
			return err
		}
	}
	return sendHotkeysCN(send, body[2], state)
}
