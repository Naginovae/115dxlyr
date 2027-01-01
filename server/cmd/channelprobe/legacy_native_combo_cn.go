package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

// Offline/run-once migration only; normal character entry never re-imports
// an older legacy snapshot or replaces presets a user has edited in V7.
func migrateLegacyNativeCombosCN(store *characters.Store, c catalog.Starter, g catalog.Gameplay, h catalog.Hotbar) (int, error) {
	ctx := context.Background()
	roles, err := store.List(ctx)
	if err != nil {
		return 0, err
	}
	imported := 0
	for _, r := range roles {
		original, err := store.LegacyNativeComboCN(ctx, r)
		if err != nil {
			return imported, err
		}
		if len(original) == 0 {
			continue
		}
		p, err := c.Profession(r.Profession)
		if err != nil {
			return imported, err
		}
		trees, _, err := loadRoleSkillTrees(store, r, c, g, h)
		if err != nil {
			return imported, err
		}
		if err = validatePresetCN(p, trees, original); err != nil {
			return imported, err
		}
		changed, err := store.ImportLegacyNativeComboCN(ctx, r, c.Source.Checksum, original)
		if err != nil {
			return imported, err
		}
		if changed {
			imported++
		}
	}
	return imported, nil
}
