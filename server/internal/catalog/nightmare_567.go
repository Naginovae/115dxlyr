package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

const Nightmare567Source = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
const Nightmare567CTP = "18b8a5a76915fc7a34833a044011770c8eca3ab2ff948c6bef3d9be5bdcfafa4"
const Nightmare567NormalCTP = "d5b68059f5f8dc1f5179fc3e6e0f34dba4ab449d3923f7a337004b3e958f6217"

func ValidateNightmare567(a *pvf.Archive, c Conquest) error {
	if a == nil || a.Snapshot().Checksum != Nightmare567Source || c.Content != 32 || c.Channel != 109 || c.Fame != 71179 || c.CounterDungeon != 100004530 || len(c.Stages) != 2 || c.Stages[0].DungeonID != 100004530 || c.Stages[1].DungeonID != 100004531 || c.TimeLimitSeconds != 3600 || c.Fatigue != 0 {
		return fmt.Errorf("nightmare exact source/route mismatch")
	}
	t, err := a.CachedCompiledTable(c.Path)
	if err != nil {
		return err
	}
	if t.SHA256 != Nightmare567CTP {
		return fmt.Errorf("nightmare table source mismatch")
	}
	normal, err := a.CachedCompiledTable("contents/2025/unshacklednightmare/etc/normal.ctp")
	if err != nil || normal.SHA256 != Nightmare567NormalCTP {
		return fmt.Errorf("nightmare normal source mismatch")
	}
	if c.ActionPointKillMonster != 1000000 || c.ActionPointTimePenalty != -1 || c.ActionPointHitPenalty != -40 || c.ActionPointPotionPenalty != -15000 || c.ActionPointDiePenalty != -50000 {
		return fmt.Errorf("nightmare action point mismatch")
	}
	return nil
}
func NightmareTimePenalty(elapsedMS int64, rate int32) int32 {
	if elapsedMS < 0 || rate >= 0 {
		return 0
	}
	n := elapsedMS / 10
	if n > 360000/int64(-rate) {
		return -360000
	}
	return int32(n * int64(rate))
}

// Actual authored positive HP/MP recovery, not generic [waste] stat buffs.
// A missing script is distinguished from a known non-recovery consumable.
func NightmareRecovery(s Script) (isRecovery, known bool) {
	if len(s.Cells) == 0 {
		return false, false
	}
	for _, tag := range []string{"[hp recovery]", "[mp recovery]"} {
		v := section(s.Cells, tag)
		if len(v) > 1 && v[1].Type == 0 && v[1].Value > 0 {
			return true, true
		}
	}
	return false, true
}
