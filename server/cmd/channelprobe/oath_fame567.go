package main

import (
	"encoding/binary"
	"fmt"
	"math"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

var oathSet567 struct {
	rules *catalog.OathFame567
	gear  *catalog.PVFEquipmentLookup
	minXP uint64
}

func installOathFame567(a *pvf.Archive, gp catalog.Gameplay, gear *catalog.PVFEquipmentLookup) error {
	if a == nil || gear == nil || a.Snapshot().Checksum != gp.Source.Checksum || len(gp.ExperienceThresholds) < 114 {
		return fmt.Errorf("invalid 56.7 oath experience source")
	}
	minXP := gp.ExperienceForLevel(115)
	if minXP == 0 || gp.Level(minXP) != 115 || gp.Level(minXP-1) != 114 {
		return fmt.Errorf("invalid oath experience gate")
	}
	rules, err := catalog.LoadOathFame567(a)
	if err != nil {
		return err
	}
	oathSet567.rules, oathSet567.gear, oathSet567.minXP = rules, gear, minXP
	return nil
}

// As in PvfEquipmentPointCatalog, common (-1) points count once toward
// the strongest set. Different named sets never stack. Only instances in
// the equipped oath page participate, including multiple identical stones.
func oathSetFame567(items []characters.Item, level byte) uint32 {
	if oathSet567.rules == nil || level < 115 || oathSet567.gear == nil {
		return 0
	}
	points := make(map[int32]uint32)
	var best uint32
	var seen [12]bool
	for _, it := range items {
		if it.Space != 3 || !catalog.IsOathSlot(it.Slot) || it.Template == 0 {
			continue
		}
		if seen[it.Slot-38] {
			return 0
		}
		seen[it.Slot-38] = true
		// The NPC shop's lightweight record for 100401607 has no rarity.
		// Validate the full definition, as the equipment swap does.
		def, ok := oathSet567.gear.Item(it.Template)
		if !ok || def.ID != it.Template || !catalog.OathSlotFits(def, it.Slot, level) {
			continue
		}
		var awakening byte
		if len(it.State) > 0 {
			if len(it.State) != 212 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template {
				continue
			}
			// EquipmentAwakeningCn115.Level is a separate field from forge,
			// reinforcement, and the character's job awakening.
			awakening = it.State[197]
		}
		group, value := oathSet567.rules.Points(it.Template, awakening)
		if value == 0 {
			continue
		}
		points[group] += value
		if group != -1 {
			best = max(best, points[group])
		}
	}
	return oathSet567.rules.Bonus(best + points[-1])
}

func wornFame567(items []characters.Item, level byte) (uint32, []uint32) {
	base, missing := wornFame(items)
	if fameByTemplate == nil {
		return base, missing
	}
	extra := oathSetFame567(items, level)
	return base + min(extra, math.MaxUint32-base), missing
}

func wornFameXP567(items []characters.Item, xp uint64) (uint32, []uint32) {
	if oathSet567.rules == nil || xp < oathSet567.minXP {
		return wornFame(items)
	}
	return wornFame567(items, 115)
}
