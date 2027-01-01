package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"fmt"
	"slices"
	"time"
)

// Extracted from current client contents/2026/apocalypse/etc/apocalypse.ctp
// SHA256 927ec9b0266ddc2818671f85ef4270917b7d4b43149051a2b65bfcf62dd0dbdd.
// The four schedule lanes hold flow IDs, not stage IDs. The source's
// remaining-time values (300,240,130,30) close master shortcuts at 60,
// 170,270 seconds. Expert closes at 60,120. Match/normal has only flow 1.
var apocalypseDungeonKeys567 = [6]uint32{100005112, 100004995, 100005057, 100004918, 100005111, 100004994}

func apocalypseRouteSupported567(rule catalog.LegionSolo) bool {
	if rule.Content != 107 || len(rule.Maps) != len(apocalypseDungeonKeys567) {
		return false
	}
	for i, id := range apocalypseDungeonKeys567 {
		if rule.Maps[i].ID != id {
			return false
		}
	}
	return true
}
func apocalypseGateBoard567(choice byte, elapsed time.Duration) [4]byte {
	if elapsed < 0 || elapsed >= 300*time.Second {
		return [4]byte{}
	}
	switch choice {
	case 1:
		switch {
		case elapsed < 60*time.Second:
			return [4]byte{3, 1, 2, 0}
		case elapsed < 120*time.Second:
			return [4]byte{3, 1, 0, 0}
		default:
			return [4]byte{3, 0, 0, 0}
		}
	case 2:
		switch {
		case elapsed < 60*time.Second:
			return [4]byte{3, 1, 2, 4}
		case elapsed < 170*time.Second:
			return [4]byte{3, 1, 2, 0}
		case elapsed < 270*time.Second:
			return [4]byte{3, 1, 0, 0}
		default:
			return [4]byte{3, 0, 0, 0}
		}
	}
	return [4]byte{1, 0, 0, 0}
}
func apocalypseFlow567(choice, flow byte) []int32 {
	if choice == 0 {
		if flow == 1 {
			return []int32{2, 3}
		}
		return nil
	}
	if choice != 1 && choice != 2 {
		return nil
	}
	switch flow {
	case 1:
		return []int32{3, 4, 5}
	case 2:
		return []int32{4, 5}
	case 3:
		return []int32{2, 3, 4, 5}
	case 4:
		if choice == 2 {
			return []int32{5}
		}
	}
	return nil
}
func apocalypseBoardForState567(v gamewire.LegionState, elapsed time.Duration) [4]byte {
	b := apocalypseGateBoard567(v.Choice, elapsed)
	for i := range b {
		if v.ApocalypseClosed&(1<<i) != 0 {
			b[i] = 0
		}
	}
	return b
}
func apocalypseApplyGateBoard567(v *gamewire.LegionState, elapsed time.Duration) {
	b := apocalypseBoardForState567(*v, elapsed)
	v.ApocalypseGateKnown = true
	for i, id := range b {
		if id != 0 {
			v.ApocalypseGateOpen[i] = 1
		} else {
			v.ApocalypseGateOpen[i] = 0
		}
	}
}
func apocalypseLatchClosed567(v *gamewire.LegionState, elapsed time.Duration) {
	b := apocalypseGateBoard567(v.Choice, elapsed)
	initial := apocalypseGateBoard567(v.Choice, 0)
	for i, id := range b {
		if i > 0 && initial[i] != 0 && id == 0 {
			v.ApocalypseClosed |= 1 << i
		}
	}
	apocalypseApplyGateBoard567(v, elapsed)
}
func apocalypseRouteForView567(v gamewire.LegionState) []int32 {
	if v.ApocalypseFlow != 0 {
		return append([]int32{0, 1}, apocalypseFlow567(v.Choice, v.ApocalypseFlow)...)
	}
	// Backward compatible legacy checkpoints never skipped a stage.
	if v.Choice == 0 {
		return []int32{0, 1, 2, 3}
	}
	return []int32{0, 1, 2, 3, 4, 5}
}
func apocalypseValidatePath567(v gamewire.LegionState) error {
	if v.ApocalypseClosed > 15 {
		return fmt.Errorf("invalid Apocalypse gate mask")
	}
	if v.ApocalypseFlow != 0 {
		if v.Choice == 0 || v.Phase < 2 || len(apocalypseFlow567(v.Choice, v.ApocalypseFlow)) == 0 || v.PhaseMarks[1] != 1 {
			return fmt.Errorf("invalid Apocalypse selected flow")
		}
		b := apocalypseBoardForState567(v, time.Duration(v.ClearMilliseconds[1])*time.Millisecond)
		if !slices.Contains(b[:], v.ApocalypseFlow) {
			return fmt.Errorf("Apocalypse flow wasn't earned")
		}
	}
	return nil
}
func apocalypseStageExpected567(v gamewire.LegionState, phase int32, clearedCurrent bool) int32 {
	if phase == v.Phase {
		if clearedCurrent {
			return 1
		}
		return 0
	}
	if phase < v.Phase && slices.Contains(apocalypseRouteForView567(v), phase) {
		return 1
	}
	return 2
}
