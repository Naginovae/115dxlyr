package main

import (
	"context"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

type conquestPanel struct {
	owner   int64
	until   time.Time
	rows    []gamewire.ConquestCounter
	packets []gamewire.RaidPacket
}

func (d conquestDirectory) panel(ctx context.Context, store *characters.Store, role int64, now time.Time) (conquestPanel, error) {
	var rules []characters.ConquestAdmission
	var ember *catalog.EmberRules567
	ids := make(map[uint16][]uint32)
	for _, course := range d {
		c := course.rule
		if c.WeeklyEntries == 0 || c.Content == 32 {
			continue
		}
		if c.Content == catalog.Ember567Content {
			// Ember has its own persisted weekly admission and reward path.
			ember = course.ember
			continue
		}
		rules = append(rules, characters.ConquestAdmission{Content: c.Content, CounterDungeon: c.CounterDungeon, WeeklyEntries: c.WeeklyEntries})
		ids[c.Content] = []uint32{c.CounterDungeon}
		// Both rotating Nightmare maps share one admission. Multi-stage
		// courses instead have one authored counter ID for the entire run.
		if c.Content == 31 {
			for _, st := range c.Stages {
				if !slices.Contains(ids[c.Content], st.DungeonID) {
					ids[c.Content] = append(ids[c.Content], st.DungeonID)
				}
			}
		}
	}
	entries, rewards, err := store.WeeklyConquestCounts(ctx, role, rules, now)
	if err != nil {
		return conquestPanel{}, err
	}
	panel := conquestPanel{owner: role, until: characters.ConquestWeekStart(now).AddDate(0, 0, 7)}
	for _, r := range rules {
		left := entries[r.Content]
		for _, id := range ids[r.Content] {
			panel.rows = append(panel.rows, gamewire.ConquestCounter{Dungeon: id, Used: byte(r.WeeklyEntries) - left, Left: left, Rewards: rewards})
		}
	}
	if ember != nil {
		left, err := store.EmberRemaining567(ctx, role, ember, now)
		if err != nil {
			return conquestPanel{}, err
		}
		// Each remaining entry can earn its own reward; never debit shared conquest rewards.
		panel.rows = append(panel.rows, gamewire.ConquestCounter{Dungeon: catalog.Ember567Counter, Used: byte(ember.Weekly) - left, Left: left, Rewards: left})
	}
	slices.SortFunc(panel.rows, func(a, b gamewire.ConquestCounter) int { return int(a.Dungeon) - int(b.Dungeon) })
	panel.packets, err = gamewire.ConquestCountPackets(panel.rows)
	return panel, err
}
