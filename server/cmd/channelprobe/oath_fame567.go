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
	rules    *catalog.OathFame567
	ordinary *catalog.OrdinarySetFame567
	realOdd  *catalog.RealOddFame567
	upgrade  *catalog.NativeUpgradeFame567
	gear     *catalog.PVFEquipmentLookup
	minXP    uint64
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
	ordinary, err := catalog.LoadOrdinarySetFame567(a)
	if err != nil {
		return err
	}
	oathSet567.ordinary = ordinary
	realOdd, err := catalog.LoadRealOddFame567(a)
	if err != nil {
		return err
	}
	oathSet567.realOdd = realOdd
	upgrade, err := catalog.LoadNativeUpgradeFame567(a)
	if err != nil {
		return err
	}
	oathSet567.upgrade = upgrade
	return nil
}

// As in PvfEquipmentPointCatalog, common (-1) points count once toward
// the strongest set. Different named sets never stack. Only instances in
// the equipped oath page participate, including multiple identical stones.
func oathSetFame567(items []characters.Item, level byte) uint32 {
	if oathSet567.rules == nil || level < 115 || oathSet567.gear == nil {
		return 0
	}
	return oathSet567.rules.Bonus(oathSetPoints567(items, level))
}
func oathSetPoints567(items []characters.Item, level byte) uint32 {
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
	return best + points[-1]
}

func wornFame567(items []characters.Item, level byte) (uint32, []uint32) {
	base, missing := wornFame(items)
	if fameByTemplate == nil {
		return base, missing
	}
	extra := oathSetFame567(items, level)
	if level >= 115 && oathSet567.ordinary != nil {
		var pieces []catalog.OrdinarySetPiece567
		for _, it := range items {
			if it.Space != 3 || it.Template == 0 || it.Slot == 11 || it.Slot == 33 {
				continue
			}
			var aw byte
			if len(it.State) > 0 {
				if len(it.State) != 212 || binary.LittleEndian.Uint32(it.State[2:]) != it.Template {
					continue
				}
				aw = it.State[197]
			}
			pieces = append(pieces, catalog.OrdinarySetPiece567{Template: it.Template, Awakening: aw})
		}
		if _, value, err := oathSet567.ordinary.Analyze(pieces, oathSet567.gear); err == nil {
			extra += value
		}
	}
	return base + min(extra, math.MaxUint32-base), missing
}

func wornFameXP567(items []characters.Item, xp uint64) (uint32, []uint32) {
	if oathSet567.rules == nil || xp < oathSet567.minXP {
		return wornFame(items)
	}
	return wornFame567(items, 115)
}

// The callback is installed only for source-matched 56.7.15 startup.
var symbolFameByRole567 func(int64) uint32

func addSymbolFame567(base uint32, role int64) uint32 {
	if symbolFameByRole567 == nil {
		return base
	}
	return base + min(symbolFameByRole567(role), math.MaxUint32-base)
}
func wornFameRole567(items []characters.Item, level byte, role int64) (uint32, []uint32) {
	base, missing := wornFame567(items, level)
	return addSymbolFame567(base, role), missing
}

// Only installed after the real nine-stage reinforcement rules are validated.
var oathReinforceFameByRole567 func(int64, byte) uint32

func addOathReinforceFame567(base uint32, role int64, level byte) uint32 {
	if oathReinforceFameByRole567 == nil {
		return base
	}
	return base + min(oathReinforceFameByRole567(role, level), math.MaxUint32-base)
}
func addOathReinforceFameXP567(base uint32, role int64, xp uint64) uint32 {
	if oathSet567.rules == nil || xp < oathSet567.minXP {
		return base
	}
	return addOathReinforceFame567(base, role, 115)
}

// Only the equipped real jade contributes its option fame; virtual stones and
// bag items are deliberately excluded. Both recipe and maxima are sourced.
func oddWornFame567(it characters.Item) uint32 {
	if it.Space != 47 || it.Slot != 200 || oathSet567.realOdd == nil || oathSet567.gear == nil {
		return 0
	}
	def, ok := oathSet567.gear.Item(it.Template)
	if !ok {
		return 0
	}
	value, err := oathSet567.realOdd.OptionFame(def, it.State)
	if err != nil {
		return 0
	}
	if fameByTemplate != nil {
		base, err := fameByTemplate(it.Template)
		if err == nil {
			value += base
		}
	}
	return value + catalog.NativeBaseFallback567(def)
}

func upgradeWornFame567(it characters.Item, reinforcement, amp, forge byte) uint32 {
	if it.Space != 3 || oathSet567.upgrade == nil || oathSet567.gear == nil {
		return 0
	}
	def, ok := oathSet567.gear.Item(it.Template)
	if !ok {
		return 0
	}
	return oathSet567.upgrade.Value(def, reinforcement, amp, forge)
}

func baseFallbackWornFame567(it characters.Item) uint32 {
	if it.Space != 3 || oathSet567.gear == nil {
		return 0
	}
	def, ok := oathSet567.gear.Item(it.Template)
	if !ok {
		return 0
	}
	return catalog.NativeBaseFallback567(def)
}
