package main

import (
	"context"
	"database/sql"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

const usableCeraPackage = "[usable cera package]"

// Fixed packages grant every row in order. A selection table, another
// group, or a row with extra rules cannot be treated as unconditional loot.
func ceraPackageEntries(ctx context.Context, db *sql.DB, template uint32) ([]characters.BoosterReward, error) {
	rows, err := db.QueryContext(ctx, `SELECT source, group_index, ordinal, item_id, count, extra
		FROM package_entry WHERE container_id=? ORDER BY source, group_index, ordinal`, template)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var entries []characters.BoosterReward
	for rows.Next() {
		var source, extra string
		var group, ordinal int
		var entry characters.BoosterReward
		if err := rows.Scan(&source, &group, &ordinal, &entry.Template, &entry.Count, &extra); err != nil {
			return nil, err
		}
		if source != "package" || group != 0 || ordinal != len(entries) || extra != "" ||
			entry.Template == 0 || entry.Template == 2 || entry.Template == template || entry.Count == 0 || len(entries) == 65535 {
			return nil, fmt.Errorf("unsupported cera package %d row %d", template, ordinal)
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("cera package %d is absent from the catalog", template)
	}
	return entries, nil
}

// Require a plain [package data] block with exactly the same ID/count
// pairs as the index. Never silently discard unsupported material or
// selection rules, or grant a truncated set from a damaged index.
func verifyCeraPackage(s catalog.Script, rewards []characters.BoosterReward) (uint32, error) {
	start, end := -1, -1
	var maxLevel uint32
	for idx, cell := range s.Cells {
		if cell.Type != 3 {
			continue
		}
		switch cell.Text {
		case "[package data]":
			if start != -1 {
				return 0, fmt.Errorf("multiple cera package groups")
			}
			start = idx + 1
		case "[/package data]":
			if start < 0 || end != -1 {
				return 0, fmt.Errorf("unmatched cera package group")
			}
			end = idx
		case "[maximum level]":
			v := catalog.SectionTokens(s, cell.Text)
			if maxLevel != 0 || len(v) != 1 || v[0].Type != 0 || v[0].Value <= 0 {
				return 0, fmt.Errorf("invalid cera package maximum level")
			}
			maxLevel = uint32(v[0].Value)
		case "[need material]", "[package data include usable period]", "[booster info]", "[buy opened booster]":
			return 0, fmt.Errorf("unsupported cera package condition %s", cell.Text)
		}
	}
	if start < 0 || end-start != 2*len(rewards) {
		return 0, fmt.Errorf("cera package contents do not match index")
	}
	for n, r := range rewards {
		id, count := s.Cells[start+2*n], s.Cells[start+2*n+1]
		if id.Type != 0 || count.Type != 0 || id.Value <= 0 || count.Value <= 0 ||
			uint32(id.Value) != r.Template || uint32(count.Value) != r.Count {
			return 0, fmt.Errorf("cera package reward %d does not match index", n)
		}
	}
	return maxLevel, nil
}

func openCeraPackage(store *characters.Store, db *sql.DB, role int64, slot uint16, template uint32, item func(uint32) (catalog.Item, bool)) (characters.Item, []characters.BoosterGranted, error) {
	var box characters.Item
	if !permanentItems || store == nil || db == nil || item == nil || role <= 0 || template == 0 {
		return box, nil, fmt.Errorf("cera package rules unavailable")
	}
	def, ok := item(template)
	first, last, _ := characters.StackableSlotRange(usableCeraPackage)
	if !ok || def.ID != template || !def.Stackable || def.Kind != usableCeraPackage || slot < first || slot > last {
		return box, nil, fmt.Errorf("invalid cera package %d in slot %d", template, slot)
	}
	ctx := context.Background()
	var minLevel uint32
	if err := db.QueryRowContext(ctx, `SELECT level FROM item WHERE id=? AND kind='stackable' AND type=? AND jobs='[all]'`, template, usableCeraPackage).Scan(&minLevel); err != nil {
		return box, nil, fmt.Errorf("cera package %d requires verified shared job rules: %w", template, err)
	}
	jobs := catalog.SectionTokens(def.Source, "[usable job]")
	if len(jobs) != 1 || jobs[0].Type != 6 || jobs[0].Text != "[all]" || def.MinimumLevel < 0 || uint32(def.MinimumLevel) != minLevel {
		return box, nil, fmt.Errorf("cera package %d job or minimum level does not match index", template)
	}
	// item may query this same single-connection index. Materialize the
	// fixed rows and close the cursor before resolving any rewards.
	rewards, err := ceraPackageEntries(ctx, db, template)
	if err != nil {
		return box, nil, err
	}
	maxLevel, err := verifyCeraPackage(def.Source, rewards)
	if err != nil {
		return box, nil, err
	}
	if minLevel > 1 || maxLevel > 0 {
		roles, err := store.List(ctx)
		if err != nil {
			return box, nil, err
		}
		found := false
		for _, r := range roles {
			if r.ID != role {
				continue
			}
			found = true
			if uint32(r.Level) < minLevel {
				return box, nil, fmt.Errorf("cera package minimum level %d", minLevel)
			}
			if maxLevel > 0 && uint32(r.Level) > maxLevel {
				return box, nil, fmt.Errorf("cera package maximum level %d", maxLevel)
			}
			break
		}
		if !found {
			return box, nil, fmt.Errorf("cera package owner missing")
		}
	}
	for n := range rewards {
		r := &rewards[n]
		reward, ok := item(r.Template)
		if !ok || reward.ID != r.Template || !reward.Stackable || reward.Kind == "" {
			return box, nil, fmt.Errorf("cera package reward %d has no verified stackable definition", r.Template)
		}
		r.SlotMin, r.SlotMax, ok = characters.StackableSlotRange(reward.Kind)
		if !ok {
			return box, nil, fmt.Errorf("cera package reward %d has no sourced bag page", r.Template)
		}
		r.Stackable, r.StackLimit = true, reward.StackLimit
	}
	return store.UseBooster(ctx, characters.BoosterUse{
		Role: role, Slot: slot, Template: template, Count: 1, Rewards: rewards,
	})
}
