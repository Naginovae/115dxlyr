package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
	"slices"
)

func loadRoleSkillTrees(store *characters.Store, r characters.Role, c catalog.Starter, g catalog.Gameplay, h catalog.Hotbar, baseline ...[]byte) ([2][]gamewire.Skill, []byte, error) {
	return loadRoleSkillSnapshot(store, r, c, g, h, nil, baseline...)
}

func loadRoleSkillSnapshot(store *characters.Store, r characters.Role, c catalog.Starter, g catalog.Gameplay, h catalog.Hotbar, remaining *[2]uint16, baseline ...[]byte) ([2][]gamewire.Skill, []byte, error) {
	var trees [2][]gamewire.Skill
	ctx := context.Background()
	state, e := store.EnsureInitial(ctx, r, c)
	if e != nil {
		return trees, nil, e
	}
	state.Learned, e = store.LoadLearnedSkills(ctx, r.ID, c.Source.Checksum)
	if e != nil {
		return trees, nil, e
	}
	total, e := g.LevelSP(r.Level)
	if e != nil {
		return trees, nil, e
	}
	layout, e := store.LoadSkillLayout(ctx, r.ID, c.Source.Checksum)
	if e != nil {
		return trees, nil, e
	}
	p, e := c.Profession(r.Profession)
	if e != nil {
		return trees, nil, e
	}
	// Before the third awakening commits, the saved rows still include
	// transitional skills. Preview exactly the shared SP pool and skill
	// pages that will remain after the transaction.
	if g.Source.Checksum != c.Source.Checksum {
		return trees, nil, fmt.Errorf("skill point source mismatch")
	}
	for t, learned := range state.Learned {
		if r.Awakening == 3 {
			learned = slices.DeleteFunc(learned, func(sk characters.LearnedSkill) bool {
				return sk.Level > 0 && sk.Spent > 0 && p.RetiredAwakeningSkill(sk.ID, r.Growth, 2, 3)
			})
			state.Learned[t] = learned
		}
		for _, sk := range learned {
			if sk.Spent > uint32(total) {
				return trees, nil, fmt.Errorf("spent SP exceeds source grants")
			}
			total -= uint16(sk.Spent)
		}
	}
	state.RemainingSP = [2]uint16{total, total}
	if remaining != nil {
		*remaining = state.RemainingSP
	}
	trees, e = skillTreesForRole(r, p, state, h, layout)
	if e != nil {
		return trees, nil, e
	}
	options, e := store.LoadSkillOptions(ctx, r, c.Source.Checksum)
	if e != nil {
		return trees, nil, e
	}
	commands, e := store.SkillCommands(ctx, r.ID)
	if e != nil {
		return trees, nil, e
	}
	if len(baseline) != 0 {
		if e = gamewire.SetActorDetailSkillOptions565(baseline[0], options); e != nil {
			return trees, nil, e
		}
	}
	body, e := gamewire.SkillInfoWithCommands(r.Level, trees, state.RemainingSP, options, p.SkillCommandsWithDefaults(commands))
	return trees, body, e
}
