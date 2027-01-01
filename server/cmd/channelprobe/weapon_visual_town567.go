package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"strings"
)

// Read the selected, role-owned cosmetic and recheck that same role's saved
// skills without creating initial skills or touching another role's archive.
func rosterWeaponSkinVisual567(store *characters.Store, starter catalog.Starter, gear *catalog.PVFEquipmentLookup, role characters.Role) (uint32, error) {
	if gear == nil {
		return 0, nil
	}
	state, err := store.WeaponSkins567(context.Background(), role.ID, func(id uint32) bool {
		d, ok := gear.Item(id)
		return ok && !d.Stackable && d.Kind == "[weapon]"
	})
	if err != nil || state.Selected == 0 {
		return 0, err
	}
	learned, err := store.LoadLearnedSkills(context.Background(), role.ID, starter.Source.Checksum)
	if err != nil {
		return 0, err
	}
	var trees [2][]gamewire.Skill
	for _, sk := range learned[0] {
		trees[0] = append(trees[0], gamewire.Skill{ID: sk.ID, Level: sk.Level})
	}
	if !weaponSkinAllowed567(starter, gear, role, trees)(state.Selected) {
		return 0, nil
	}
	return state.Selected, nil
}

func imprintVisualForWeapon567(items []characters.Item, gear *catalog.PVFEquipmentLookup, rules catalog.WeaponImprints567) (characters.Item, catalog.WeaponImprintRule567, bool) {
	if gear == nil {
		return characters.Item{}, catalog.WeaponImprintRule567{}, false
	}
	for _, i := range items {
		if i.Space != 3 || i.Slot != 12 {
			continue
		}
		d, ok := gear.Item(i.Template)
		if !ok || d.Kind != "[weapon]" {
			return i, catalog.WeaponImprintRule567{}, false
		}
		imprint, ok := gamewire.MigratedWeaponImprint567(i, d, rules)
		return i, imprint, ok
	}
	return characters.Item{}, catalog.WeaponImprintRule567{}, false
}

func preserveWeaponImprintVisual567(weapon characters.Item, skin uint32, gear *catalog.PVFEquipmentLookup) bool {
	if gear == nil || skin == 0 || weapon.Template == 0 {
		return false
	}
	actual, aok := gear.Item(weapon.Template)
	look, lok := gear.Item(skin)
	if !aok || !lok || actual.Kind != "[weapon]" || look.Kind != "[weapon]" {
		return false
	}
	group := func(d catalog.Item) string {
		rows := catalog.SectionTokens(d.Source, "[item group name]")
		for _, t := range rows {
			if t.Type == 6 {
				return t.Text
			}
		}
		return ""
	}
	x, y := group(actual), group(look)
	return x != "" && y != "" && strings.EqualFold(x, y)
}
