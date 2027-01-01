package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func migrateLegacySkillLayoutsCN(store *characters.Store, c catalog.Starter, g catalog.Gameplay, h catalog.Hotbar) (int, error) {
	ctx := context.Background()
	roles, err := store.List(ctx)
	if err != nil {
		return 0, err
	}
	imported := 0
	for _, r := range roles {
		original, err := store.LegacySkillLayoutCN(ctx, r)
		if err != nil {
			return imported, err
		}
		if original[0] == nil || original[1] == nil {
			continue
		}
		current, err := store.LoadSkillLayout(ctx, r.ID, c.Source.Checksum)
		if err != nil {
			return imported, err
		}
		if current[0] == nil && current[1] == nil {
			continue
		}
		trees, _, err := loadRoleSkillTrees(store, r, c, g, h)
		if err != nil {
			return imported, err
		}
		p, err := c.Profession(r.Profession)
		if err != nil {
			return imported, err
		}
		var additions characters.SkillLayout
		for i, tree := range trees {
			additions[i] = map[uint16]uint16{}
			used := map[uint16]bool{}
			for _, slot := range current[i] {
				used[slot] = true
			}
			for _, skill := range tree {
				_, already := current[i][skill.ID]
				slot, old := original[i][skill.ID]
				if already || !old || used[slot] || skill.Level == 0 || slot > 254 || isSkillShortcutSlot(slot) && !p.SkillIsActive(skill.ID) {
					continue
				}
				// Old slot is free of any explicit V7 placement. The standard
				// palette allocator may reflow an unsaved automatic fallback.
				additions[i][skill.ID] = slot
				used[slot] = true
			}
		}
		n, err := store.ImportLegacySkillLayoutCN(ctx, r, c.Source.Checksum, current, additions)
		if err != nil {
			return imported, err
		}
		imported += n
	}
	return imported, nil
}
