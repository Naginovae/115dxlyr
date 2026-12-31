package catalog

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

// MichaelaJudgmentInstance is one raid's immutable board snapshot. Keep it on
// retreat and retry. Only replace it after the new scene and packets succeed.
type MichaelaJudgmentInstance struct {
	Rules   *MichaelaJudgment
	Phase   uint32
	Clears  uint32
	Nodes   []MichaelaJudgmentPlacement
	Cleared map[uint32]bool // object ID, not location (the centre is reused)
	Symbols map[uint32]uint32

	layout   []MichaelaJudgmentPlacement
	finished bool
}

func (j *MichaelaJudgment) NewInstance(rnd OrdinaryRandom) (*MichaelaJudgmentInstance, error) {
	if rnd == nil {
		rnd = cryptoOrdinaryRandom{}
	}
	layout, err := j.Layout(rnd)
	if err != nil {
		return nil, err
	}
	main, replacement := j.Objects["1P_APOSTLE_MICHAELA"], j.Objects["1P_SLOT_DUMMY"]
	if main.AfterJudgment != replacement.ID || main.JudgmentDungeon != replacement.Dungeon ||
		main.JudgmentThreshold == 0 || int(main.JudgmentThreshold) > len(j.Intervals) ||
		j.FinalSeconds == 0 || j.MinimumClears == 0 || slices.Contains(j.Intervals, 0) {
		return nil, fmt.Errorf("invalid judgment progression")
	}
	for _, name := range []string{"[PHASE]", "[UI PHASE]", "[SUMMON PRESET INDEX]", "[JUDGMENT THRESHOLD]",
		"[JUDGMENT INNER OPEN]", "[JUDGMENT COUNT]", "[JUDGMENT PHASE]", "[JUDGMENT TARGET RING]",
		"[PHASE TRANSITION]", "[FAIL GUARD FLAG]", "[RAID FAIL LINEAR RATE]"} {
		if j.SymbolIDs[name] == 0 {
			return nil, fmt.Errorf("missing judgment symbol %s", name)
		}
	}
	// Fail before starting if any future target would strand the party.
	innerAccess := false
	for _, p := range layout {
		innerAccess = innerAccess || j.Objects[p.Name].OpensInner
		if !j.playable(p.Dungeon, p.Boss, p.Phase == 3) {
			return nil, fmt.Errorf("unplayable judgment object %s", p.Name)
		}
	}
	if !innerAccess || !j.playable(replacement.Dungeon, replacement.Boss, false) {
		return nil, fmt.Errorf("unreachable judgment transition")
	}
	i := &MichaelaJudgmentInstance{Rules: j, layout: layout, Cleared: map[uint32]bool{}, Symbols: map[uint32]uint32{}}
	for name, value := range j.InitialSymbols {
		i.set(name, value)
	}
	i.enterPhase(1)
	return i, nil
}

// The CN Judgment scenes already place their unique hunt target in the
// starting room. Keep each original maze, including the extra cinematic rooms.
func (j *MichaelaJudgment) playable(dungeon, boss uint32, closing bool) bool {
	d, ok := j.Dungeons[dungeon]
	if !ok || d.ID != dungeon || d.Start != d.Boss || !d.NoFatigue || d.EntryFatigue != 0 ||
		!d.ExcludeGoldDrop || d.MinimumFame != j.MinimumFame || boss == 0 {
		return false
	}
	if _, ok := j.BossHP[boss]; !closing && !ok {
		return false
	}
	found := false
	for _, r := range d.Rooms {
		for k, m := range r.Monsters {
			if m.Rank != 3 {
				continue
			}
			if found || [2]byte{r.X, r.Y} != d.Boss || m.Template != boss || int(m.Row) != k {
				return false
			}
			found = true
		}
	}
	return found
}

func (i *MichaelaJudgmentInstance) clone() *MichaelaJudgmentInstance {
	n := *i
	n.Nodes = slices.Clone(i.Nodes)
	n.Cleared = maps.Clone(i.Cleared)
	n.Symbols = maps.Clone(i.Symbols)
	return &n
}

func (i *MichaelaJudgmentInstance) set(name string, value uint32) {
	i.Symbols[i.Rules.SymbolIDs[name]] = value
}

func (i *MichaelaJudgmentInstance) enterPhase(phase uint32) {
	for _, p := range i.Nodes {
		delete(i.Symbols, i.Rules.Objects[p.Name].StateSymbol)
	}
	i.Phase = phase
	i.set("[PHASE]", phase)
	i.set("[UI PHASE]", min(phase, 2))
	i.set("[SUMMON PRESET INDEX]", i.Rules.PhasePresets[phase-1])
	i.Nodes = nil
	for _, p := range i.layout {
		if p.Phase == phase {
			i.Nodes = append(i.Nodes, p)
			i.Symbols[i.Rules.Objects[p.Name].StateSymbol] = 0
		}
	}
	if phase == 3 {
		i.set("[FAIL GUARD FLAG]", 1)
		i.set("[RAID FAIL LINEAR RATE]", 0)
	}
}

func (i *MichaelaJudgmentInstance) target(location uint32) (MichaelaJudgmentPlacement, bool) {
	if i != nil && i.Rules != nil && !i.finished {
		for _, p := range i.Nodes {
			if p.Location == location && p.Phase == i.Phase && !p.Locked && !i.Cleared[p.ObjectID] {
				return p, true
			}
		}
	}
	return MichaelaJudgmentPlacement{}, false
}

func (i *MichaelaJudgmentInstance) Target(location uint32) (Dungeon, bool) {
	p, ok := i.target(location)
	if !ok {
		return Dungeon{}, false
	}
	d := i.Rules.Dungeons[p.Dungeon]
	// 100005145 lacks [disable exp]. A raid scene may never grant ordinary
	// room experience. Apply the restriction only to this instance's copy.
	d.NoExperience = true
	return d, d.ID == p.Dungeon
}

// NextJudgment is a deadline relative to first-phase entry, never to a
// travel or retry. Zero means the gauge has no further pending intervals.
func (i *MichaelaJudgmentInstance) NextJudgment() time.Duration {
	if i == nil || i.Rules == nil || i.Phase != 1 || i.finished {
		return 0
	}
	count := i.Symbols[i.Rules.SymbolIDs["[JUDGMENT COUNT]"]]
	if int(count) >= len(i.Rules.Intervals) {
		return 0
	}
	var deadline time.Duration
	for _, interval := range i.Rules.Intervals[:count+1] {
		deadline += time.Duration(interval) * time.Second
	}
	return deadline
}

// Advance runs at board boundaries. A scene already in progress must be
// resolved against the snapshot that admitted it, even across a timer tick.
func (i *MichaelaJudgmentInstance) Advance(elapsed time.Duration) (*MichaelaJudgmentInstance, error) {
	if i == nil || i.Rules == nil || elapsed < 0 {
		return nil, fmt.Errorf("invalid judgment clock")
	}
	n := i
	for next := n.NextJudgment(); next > 0 && elapsed >= next; next = n.NextJudgment() {
		if n == i {
			n = i.clone()
		}
		count := n.Symbols[n.Rules.SymbolIDs["[JUDGMENT COUNT]"]] + 1
		n.set("[JUDGMENT COUNT]", count)
		n.set("[JUDGMENT PHASE]", count)
		n.set("[JUDGMENT TARGET RING]", count-1)
		main := n.Rules.Objects["1P_APOSTLE_MICHAELA"]
		if count == main.JudgmentThreshold {
			n.set("[JUDGMENT THRESHOLD]", count)
			replacement := n.Rules.Objects["1P_SLOT_DUMMY"]
			for k := range n.Nodes {
				p := &n.Nodes[k]
				if p.ObjectID == main.ID {
					// This is the same encounter after judgment. Retain the
					// centre's effective HP and shared HP floor.
					p.Name, p.ObjectID = "1P_SLOT_DUMMY", replacement.ID
					p.Dungeon, p.Boss = replacement.Dungeon, replacement.Boss
				}
			}
		}
	}
	return n, nil
}

// Clear accepts only a verified boss clear from the active location. The
// solo combat protocol reports a kill, not continuous multiplayer HP ticks.
func (i *MichaelaJudgmentInstance) Clear(location, dungeon uint32) (*MichaelaJudgmentInstance, error) {
	p, ok := i.target(location)
	if !ok || p.Dungeon != dungeon {
		return nil, fmt.Errorf("invalid judgment clear at %d in %d", location, dungeon)
	}
	if i.Phase == 3 {
		return i.FinishShow()
	}
	n := i.clone()
	n.Cleared[p.ObjectID] = true
	n.Clears++
	switch p.Name {
	case "1P_APOSTLE_MICHAELA", "1P_SLOT_DUMMY":
		n.set("[PHASE TRANSITION]", 1)
		n.enterPhase(2)
	case "2P_TRUTH_PIERCER":
		n.enterPhase(3)
	case "1P_INNER_MICHAELA":
		main := n.Rules.Objects["1P_APOSTLE_MICHAELA"]
		for k := range n.Nodes {
			centre := &n.Nodes[k]
			if centre.ObjectID == main.ID || centre.ObjectID == main.AfterJudgment {
				centre.HP = centre.LockedHP
				centre.LockedHP = 0
				for _, floor := range main.Locks {
					if floor < centre.HP {
						centre.LockedHP = max(centre.LockedHP, floor)
					}
				}
			}
		}
	default:
		if n.Rules.Objects[p.Name].OpensInner {
			n.set("[JUDGMENT INNER OPEN]", 1)
			for k := range n.Nodes {
				if n.Nodes[k].Name == "1P_INNER_MICHAELA" {
					n.Nodes[k].Locked = false
				}
			}
		}
	}
	return n, nil
}

// FinishShow is also called on expiry of the script's LAST SHOW timer.
// The result snapshot precedes the show, so it never counts as a combat win.
func (i *MichaelaJudgmentInstance) FinishShow() (*MichaelaJudgmentInstance, error) {
	if i == nil || i.Rules == nil || i.Phase != 3 || i.finished || !i.Cleared[i.Rules.Objects["2P_TRUTH_PIERCER"].ID] {
		return nil, fmt.Errorf("judgment show is not active")
	}
	n := i.clone()
	n.Cleared[n.Rules.Objects["5P_LAST_SHOW"].ID] = true
	n.finished = true
	return n, nil
}

func (i *MichaelaJudgmentInstance) Finished() bool {
	return i != nil && i.finished
}

func (i *MichaelaJudgmentInstance) CanSettle() bool {
	return i.Finished() && i.Clears >= i.Rules.MinimumClears
}
