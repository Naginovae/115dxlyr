package main

import (
	"context"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// The CN client sends an empty C1944 in the Hall of Destiny. It carries
// neither a dungeon ID nor a difficulty. Resolve both from the active event.
func enterDestiny3(d catalog.Dungeon, role characters.Role, town *world.Session, body []byte) (*tutorial.Session, []gamewire.RaidPacket, error) {
	if len(body) != 0 || d.ID != catalog.Destiny3DungeonID || d.MinimumLevel != 115 ||
		!d.NoFatigue || !d.NoExperience || len(d.Rooms) != 1 || d.Rooms[0].ID != 400007730 {
		return nil, nil, fmt.Errorf("命运抉择Ⅲ入场数据异常，请重新进入命运殿堂。")
	}
	if role.ID <= 0 || role.ID >= 65535 || uint32(role.Level) < d.MinimumLevel || role.Mode == characters.CharacterModeOdyssey ||
		town == nil || town.Store == nil || town.Transient || town.Role.ID != role.ID ||
		town.Position.Town != catalog.Destiny3Town || town.Position.Area != 0 {
		return nil, nil, fmt.Errorf("请使用115级角色从命运殿堂进入神之试炼。")
	}
	return startDestinyScene(town.Store, d, role, town.Position)
}

func inDestiny3(s *tutorial.Session, role int64) bool {
	return s != nil && s.Active && s.Role == role && s.Dungeon.ID == catalog.Destiny3DungeonID
}

func destiny3BattleStats(starter catalog.Starter, role characters.Role) (gamewire.Destiny3Combat, error) {
	profession, err := starter.Profession(role.Profession)
	if err != nil {
		return gamewire.Destiny3Combat{}, err
	}
	stats, err := profession.Destiny3Combat(role.Growth, role.Level)
	if err != nil {
		return gamewire.Destiny3Combat{}, err
	}
	return gamewire.PackDestiny3Combat(stats)
}

// A medicine expiry or another refresh during a trial must use the same
// combat block. Never retain it on the cached character entry or after exit.
func (trial *destiny3Run) applyCombat(scene *tutorial.Session, role int64, detail []byte) error {
	if trial == nil || trial.scene != scene || !inDestiny3(scene, role) || trial.combat == (gamewire.Destiny3Combat{}) {
		return nil
	}
	if err := trial.combat.Apply(detail); err != nil {
		return err
	}
	if trial.scalar567 {
		return gamewire.ApplyDestiny3Scalar567(detail, trial.effects.CombatPercent, trial.effects.SpeedPercent)
	}
	return nil
}

// Always refresh the full worn state at the boundaries. An equipment-only
// delta would remove the other slots when the client replaces actor detail.
func refreshDestiny3Actor(store *characters.Store, role int64, reason string,
	refresh func(string, []characters.Item, int64, bool) bool, event func(map[string]any)) bool {
	items, err := store.Items(context.Background(), role)
	if err != nil {
		event(map[string]any{"kind": "destiny3_combat_error", "role": role, "reason": reason, "error": err.Error()})
		return true
	}
	return refresh(reason, items, role, true)
}
