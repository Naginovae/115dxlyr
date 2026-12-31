package characters

import (
	"context"
	"fmt"
)

const displaySettingsCNSchema = `CREATE TABLE IF NOT EXISTS account_display_settings_cn(
	account TEXT NOT NULL,
	setting_id INTEGER NOT NULL CHECK(setting_id BETWEEN 0 AND 297),
	setting_value INTEGER NOT NULL CHECK(setting_value BETWEEN 0 AND 65535),
	PRIMARY KEY(account, setting_id))`

// DisplaySettingsCN returns only settings actually sent by the local account.
// An absent key leaves the client's default intact. A saved zero is explicit.
func (s *Store) DisplaySettingsCN(ctx context.Context) (map[uint16]uint16, error) {
	if _, err := s.db.ExecContext(ctx, displaySettingsCNSchema); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT setting_id, setting_value
		FROM account_display_settings_cn WHERE account='local-stage1'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	settings := make(map[uint16]uint16)
	for rows.Next() {
		var key, value uint16
		if err := rows.Scan(&key, &value); err != nil {
			return nil, err
		}
		if key > 297 {
			return nil, fmt.Errorf("invalid stored display setting %d", key)
		}
		settings[key] = value
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return settings, nil
}

// SaveDisplaySettingsCN merges one client update atomically. Do not write
// back a cached full snapshot, since another connection may edit other keys.
func (s *Store) SaveDisplaySettingsCN(ctx context.Context, changes map[uint16]uint16) error {
	if len(changes) == 0 {
		return nil
	}
	for key := range changes {
		if key > 297 {
			return fmt.Errorf("invalid display setting %d", key)
		}
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, displaySettingsCNSchema); err != nil {
		return err
	}
	upsert, err := tx.PrepareContext(ctx, `INSERT INTO account_display_settings_cn(account,setting_id,setting_value)
		VALUES('local-stage1',?,?) ON CONFLICT(account,setting_id) DO UPDATE SET setting_value=excluded.setting_value`)
	if err != nil {
		return err
	}
	defer upsert.Close()
	for key, value := range changes {
		if _, err := upsert.ExecContext(ctx, key, value); err != nil {
			return err
		}
	}
	return tx.Commit()
}
