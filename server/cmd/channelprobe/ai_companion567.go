package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"fmt"
)

type aiCompanion567 struct {
	owner     int64
	run       string
	scene     *tutorial.Session
	body      []byte
	selection []byte
	deployed  bool
	err       error
}

func aiTag567(store *characters.Store, owner characters.Role, starter catalog.Starter, hotbar catalog.Hotbar) ([]byte, error) {
	body, _, e := aiBundle567(store, owner, starter, hotbar)
	return body, e
}
func aiBundle567(store *characters.Store, owner characters.Role, starter catalog.Starter, hotbar catalog.Hotbar) ([]byte, []byte, error) {
	ctx := context.Background()
	roles, e := store.AICompanionSelection567(ctx, owner.ID, nil)
	if e != nil {
		return nil, nil, e
	}
	var snaps []gamewire.AICompanionSnapshot567
	for _, r := range roles {
		state, e := store.AICompanionInitial567(ctx, r, starter.Source.Checksum)
		if e != nil {
			return nil, nil, e
		}
		p, e := starter.Profession(r.Profession)
		if e != nil {
			return nil, nil, e
		}
		state.Learned, e = store.LoadLearnedSkills(ctx, r.ID, starter.Source.Checksum)
		if e != nil {
			return nil, nil, e
		}
		layout, e := store.LoadSkillLayout(ctx, r.ID, starter.Source.Checksum)
		if e != nil {
			return nil, nil, e
		}
		trees, e := skillTreesForRole(r, p, state, hotbar, layout)
		if e != nil {
			return nil, nil, e
		}
		opts, e := store.LoadSkillOptions(ctx, r, starter.Source.Checksum)
		if e != nil {
			return nil, nil, e
		}
		stats, e := gamewire.PackedStats(p.Attributes)
		if e != nil {
			return nil, nil, e
		}
		items, e := store.Items(ctx, r.ID)
		if e != nil {
			return nil, nil, e
		}
		var worn []characters.Item
		for _, it := range items {
			if it.Space == 3 || it.Space == 47 && it.Slot >= 200 {
				if itemByTemplate == nil {
					return nil, nil, fmt.Errorf("missing item source")
				}
				if _, ok := itemByTemplate(it.Template); !ok {
					return nil, nil, fmt.Errorf("missing current companion item source")
				}
				worn = append(worn, it)
			}
		}
		snaps = append(snaps, gamewire.AICompanionSnapshot567{Role: r, Stats: stats, Items: worn, Worn: spaceRowsFor(worn, 3), Skills: trees[0], Options: opts[0], Page: 0})
	}
	body, e := gamewire.AICompanionTag567(uint16(owner.ID), snaps)
	return body, gamewire.AISelection567(roles), e
}
func (a *aiCompanion567) freeze(store *characters.Store, owner characters.Role, scene *tutorial.Session, starter catalog.Starter, hotbar catalog.Hotbar) {
	if scene == nil || !scene.Active || scene.Role != owner.ID || scene.Run == "" || scene.Training || scene.Odyssey || !scene.Normal && !scene.Raid {
		return
	}
	if a.owner == owner.ID && a.run == scene.Run && a.scene == scene {
		return
	}
	a.owner, a.run, a.scene = owner.ID, scene.Run, scene
	a.deployed = false
	a.body, a.selection, a.err = aiBundle567(store, owner, starter, hotbar)
}
func (a *aiCompanion567) snapshot(store *characters.Store, owner characters.Role, scene *tutorial.Session, starter catalog.Starter, hotbar catalog.Hotbar) ([]byte, error) {
	if scene != nil && scene.Active {
		if a.owner == owner.ID && a.scene == scene && a.run == scene.Run {
			return a.body, a.err
		}
		return nil, fmt.Errorf("companion roster awaiting room entry")
	}
	return aiTag567(store, owner, starter, hotbar)
}
