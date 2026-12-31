package gamewire

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"time"

	"dnflocal/internal/catalog"
)

// [PHASE TIME OVER] in michaelaraid.normal.ctp applies to the entire raid.
const MichaelaJudgmentDuration = 9999 * time.Second

// JudgmentBoard is a read-only view of one scripted phase. Location, runtime
// instance and resource object IDs are three different namespaces on the wire.
type JudgmentBoard struct {
	Catalog *catalog.MichaelaJudgment
	Layout  []catalog.MichaelaJudgmentPlacement
	Phase   uint32
	Symbols map[uint32]uint32
	Cleared map[uint32]bool // keyed by resource object ID
}

type judgmentNode struct {
	catalog.MichaelaJudgmentPlacement
	instance uint32
}

func (b JudgmentBoard) nodes(r RaidRoster) ([]judgmentNode, error) {
	j := b.Catalog
	if j == nil || j.Home != michaelaHomeDungeon || !r.Request.MichaelaJudgment() ||
		b.Phase < 1 || b.Phase > 3 || j.PhasePresets[b.Phase-1] == 0 {
		return nil, fmt.Errorf("invalid judgment board or roster")
	}
	var nodes []judgmentNode
	seen := make(map[uint32]bool)
	for _, p := range b.Layout {
		if p.Phase != b.Phase {
			continue
		}
		o, ok := j.Objects[p.Name]
		loc, known := j.Locations[p.Location]
		if !ok || !known || p.Location < 2 || !slices.Contains(loc.Phases, min(b.Phase, 2)) ||
			p.Preset != j.PhasePresets[b.Phase-1] || p.ObjectID == 0 || p.ObjectID != o.ID || seen[o.ID] ||
			p.Dungeon == 0 || p.Dungeon != o.Dungeon || j.Dungeons[p.Dungeon].ID != p.Dungeon ||
			p.HP == 0 || o.StateSymbol == 0 {
			return nil, fmt.Errorf("invalid judgment object %d at location %d", p.ObjectID, p.Location)
		}
		seen[o.ID] = true
		nodes = append(nodes, judgmentNode{MichaelaJudgmentPlacement: p})
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("empty judgment phase %d", b.Phase)
	}
	// Count cleared entries as well, so the remaining instances never
	// change identity when a refresh follows a clear. Reserve one fresh ID
	// for the replacement at the centre. A retired instance is never reused.
	slices.SortFunc(nodes, func(a, b judgmentNode) int { return cmp.Compare(a.Location, b.Location) })
	base := 0
	if b.Phase > 1 {
		base = len(j.Presets[j.PhasePresets[0]]) + 1
		for _, group := range j.Candidates {
			base += len(group)
		}
		if b.Phase == 3 {
			base += len(j.Presets[j.PhasePresets[1]])
		}
	}
	for i := range nodes {
		if i > 0 && nodes[i].Location == nodes[i-1].Location {
			return nil, fmt.Errorf("duplicate judgment location %d", nodes[i].Location)
		}
		nodes[i].instance = uint32(base + i + 1)
		if b.Phase == 1 && nodes[i].ObjectID == j.Objects["1P_APOSTLE_MICHAELA"].AfterJudgment {
			nodes[i].instance = uint32(len(nodes) + 1)
		}
	}
	return nodes, nil
}

func (b JudgmentBoard) target(r RaidRoster, location uint32) (judgmentNode, error) {
	if r.State != 2 || r.Party < 1 || r.Party > 3 {
		return judgmentNode{}, fmt.Errorf("inactive judgment party")
	}
	nodes, err := b.nodes(r)
	if err != nil {
		return judgmentNode{}, err
	}
	for _, n := range nodes {
		if n.Location == location && !n.Locked && !b.Cleared[n.ObjectID] {
			return n, nil
		}
	}
	return judgmentNode{}, fmt.Errorf("unavailable judgment location %d", location)
}

func (b JudgmentBoard) symbols(nodes []judgmentNode) ([]byte, error) {
	j := b.Catalog
	values := make(map[uint32]uint32)
	for label, value := range j.InitialSymbols {
		values[j.SymbolIDs[label]] = value
	}
	for id, value := range b.Symbols {
		values[id] = value
	}
	values[j.SymbolIDs["[PHASE]"]] = b.Phase
	values[j.SymbolIDs["[UI PHASE]"]] = min(b.Phase, 2)
	values[j.SymbolIDs["[SUMMON PRESET INDEX]"]] = j.PhasePresets[b.Phase-1]
	for _, n := range nodes {
		id := j.Objects[n.Name].StateSymbol
		if b.Cleared[n.ObjectID] {
			values[id] = 2
		} else if _, ok := values[id]; !ok {
			values[id] = 0
		}
	}
	if _, bad := values[0]; bad || len(values) > 255 {
		return nil, fmt.Errorf("invalid judgment symbol list")
	}
	var pairs [][2]uint32
	for _, id := range slices.Sorted(maps.Keys(values)) {
		pairs = append(pairs, [2]uint32{id, values[id]})
	}
	return inaeSymbols(pairs...), nil
}

func judgmentBuff(row []byte, id uint32) {
	binary.LittleEndian.PutUint32(row, id)
	// Empty ObjectBuffs2947 slots. Chains are raid-wide, carried by N2948.
	row[4], row[9], row[14] = 13, 13, 13
}

func (b JudgmentBoard) gauge(row []byte, n judgmentNode, r RaidRoster, removed bool) error {
	le := binary.LittleEndian
	le.PutUint32(row, n.ObjectID)
	o := b.Catalog.Objects[n.Name]
	scale := uint64(r.Request.HPScalePercent())
	hp := uint64(o.HP) * scale / 100
	if hp == 0 || n.HP > o.HP {
		return fmt.Errorf("invalid judgment HP for %d", n.ObjectID)
	}
	le.PutUint64(row[4:], hp)
	le.PutUint64(row[20:], hp-uint64(n.HP)*scale/100)
	row[84] = 0xff
	if removed {
		le.PutUint64(row[20:], hp)
		return nil
	}
	// Only an object's own [HP LOCK] list is addressable by this row.
	// The inner scene and the after-judgment dummy share the centre's
	// effective HP, but neither has a local lock array in the script.
	if n.LockedHP > 0 && len(o.Locks) > 0 {
		index := slices.Index(o.Locks, n.LockedHP)
		if index < 0 || index > 127 {
			return fmt.Errorf("invalid HP lock %d for %d", n.LockedHP, n.ObjectID)
		}
		row[84] = byte(index)
	}
	if n.Locked {
		row[93] = 1
	}
	return nil
}

func judgmentRemove(row []byte, n judgmentNode) {
	le := binary.LittleEndian
	le.PutUint32(row, n.instance)
	le.PutUint32(row[4:], 1)
	le.PutUint32(row[8:], 0xffffffff)
	le.PutUint32(row[12:], n.Location)
	le.PutUint32(row[16:], 0xffffffff)
}

// RefreshPackets never moves the character or restarts the raid clock.
// With a previous board, retire replaced instances before installing the
// next snapshot. Cleared objects already received their own N2949 burst.
func (b JudgmentBoard) RefreshPackets(r RaidRoster, previous ...JudgmentBoard) ([]RaidPacket, error) {
	nodes, err := b.nodes(r)
	if err != nil {
		return nil, err
	}
	symbols, err := b.symbols(nodes)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	locations := michaelaRows(len(b.Catalog.Locations), 25)
	byLocation := make(map[uint32][]byte)
	for i, id := range slices.Sorted(maps.Keys(b.Catalog.Locations)) {
		row := locations[4+i*25:]
		le.PutUint32(row, id)
		le.PutUint32(row[4:], 0xffffffff)
		byLocation[id] = row
	}
	active := 0
	for _, n := range nodes {
		row := byLocation[n.Location]
		if b.Cleared[n.ObjectID] {
			row[24] = 1
			continue
		}
		le.PutUint32(row[4:], n.instance)
		le.PutUint32(row[8:], 4)
		active++
	}
	objects, gauges, buffs := michaelaRows(active, 24), michaelaRows(active, 94), michaelaRows(active, 25)
	i := 0
	for _, n := range nodes {
		if b.Cleared[n.ObjectID] {
			continue
		}
		obj := objects[4+i*24:]
		le.PutUint32(obj, n.instance)
		le.PutUint32(obj[8:], n.ObjectID)
		le.PutUint32(obj[12:], n.Location)
		le.PutUint32(obj[16:], uint32(b.Catalog.Objects[n.Name].Face))
		if err := b.gauge(gauges[4+i*94:], n, r, false); err != nil {
			return nil, err
		}
		judgmentBuff(buffs[4+i*25:], n.ObjectID)
		i++
	}
	var out []RaidPacket
	if len(previous) > 1 {
		return nil, fmt.Errorf("too many previous judgment boards")
	}
	if len(previous) == 1 {
		old := previous[0]
		if old.Catalog != b.Catalog || old.Phase > b.Phase || old.Phase+1 < b.Phase {
			return nil, fmt.Errorf("unrelated judgment snapshots")
		}
		before, err := old.nodes(r)
		if err != nil {
			return nil, err
		}
		retired := slices.DeleteFunc(before, func(n judgmentNode) bool {
			return old.Cleared[n.ObjectID] || b.Cleared[n.ObjectID] ||
				slices.ContainsFunc(nodes, func(next judgmentNode) bool {
					return next.instance == n.instance && next.ObjectID == n.ObjectID && next.Location == n.Location
				})
		})
		if len(retired) > 0 {
			remove := michaelaRows(len(retired), 24)
			for i, n := range retired {
				judgmentRemove(remove[4+24*i:], n)
			}
			out = append(out, RaidPacket{0, 2945, remove})
		}
	}
	return append(out, RaidPacket{0, 570, symbols}, RaidPacket{0, 2944, locations}, RaidPacket{0, 2945, objects}, RaidPacket{0, 2946, gauges}, RaidPacket{0, 2947, buffs}), nil
}

func (b JudgmentBoard) WorldPackets(r RaidRoster, now time.Time) ([]RaidPacket, error) {
	roster, err := michaelaRosterPackets(r, 2, true)
	if err != nil {
		return nil, err
	}
	board, err := b.RefreshPackets(r)
	if err != nil {
		return nil, err
	}
	// Shared [PHASE TIME OVER]. The closing scene has its own timer.
	const seconds = uint32(MichaelaJudgmentDuration / time.Second)
	stock := b.Catalog.BuffLimits["chains_of_precepts"]
	if b.Phase != 1 || stock < 1 || stock > 255 || len(b.Catalog.Dungeons) > 255 ||
		b.Catalog.Dungeons[b.Catalog.Home].ID != b.Catalog.Home || now.Unix() < 0 || now.Unix() > 0x7fffffff-int64(seconds) {
		return nil, fmt.Errorf("invalid judgment opening data")
	}
	clock := make([]byte, 9)
	binary.LittleEndian.PutUint32(clock[1:], seconds)
	packets := []RaidPacket{
		{0, 570, make([]byte, 9)}, {0, 572, michaelaDungeonList(slices.Sorted(maps.Keys(b.Catalog.Dungeons)))},
		{0, 571, []byte{0}}, {0, 574, []byte{2, 0, 0, 0, 0, 0, 0, 0}},
	}
	packets[0].Body[0] = 1
	packets = append(packets, roster...)
	packets = append(packets, RaidPacket{0, 584, clock}, board[0], RaidPacket{0, 583, michaelaTimer(4, 0, uint32(now.Unix()), seconds)})
	packets = append(packets, board[1:]...)
	return append(packets, RaidPacket{0, 2948, michaelaAvailability(byte(stock))}, michaelaMove(r.Actor, 0, 1)), nil
}

// ClearPackets uses the pre-clear snapshot. The next snapshot may already
// have a different object in this slot, or represent a different phase.
func (b JudgmentBoard) ClearPackets(r RaidRoster, location uint32) ([]RaidPacket, error) {
	n, err := b.target(r, location)
	if err != nil {
		return nil, err
	}
	le := binary.LittleEndian
	// MichaelaWorldCn115.LayoutFor(2949) has FixedCount=1. Unlike
	// 2944..2948 it carries a single 16-byte row without a count prefix.
	event := make([]byte, 16)
	le.PutUint32(event, n.instance)
	le.PutUint32(event[4:], n.ObjectID)
	le.PutUint32(event[8:], location)
	le.PutUint32(event[12:], uint32(r.Party))
	buffs := michaelaRows(1, 25)
	judgmentBuff(buffs[4:], n.ObjectID)
	loc := michaelaRows(1, 25)
	le.PutUint32(loc[4:], location)
	le.PutUint32(loc[8:], 0xffffffff)
	loc[28] = 1
	remove := michaelaRows(1, 24)
	judgmentRemove(remove[4:], n)
	gauge := michaelaRows(1, 94)
	if err := b.gauge(gauge[4:], n, r, true); err != nil {
		return nil, err
	}
	sym := inaeSymbols([2]uint32{b.Catalog.Objects[n.Name].StateSymbol, 2})
	return []RaidPacket{{0, 2949, event}, {0, 2947, buffs}, {0, 2944, loc}, {0, 2945, remove}, {0, 2946, gauge}, {0, 570, sym}}, nil
}

func (b JudgmentBoard) TravelPackets(r RaidRoster, from, to, location uint32, scene []RaidPacket, elapsed time.Duration, fromCamp bool) ([]RaidPacket, error) {
	if fromCamp && to == michaelaHomeDungeon {
		if _, err := b.nodes(r); err != nil {
			return nil, err
		}
		if from != 0 && from != michaelaHomeDungeon {
			return nil, fmt.Errorf("invalid judgment camp origin")
		}
		if err := validateMichaelaScene(r.Actor, to, scene); err != nil {
			return nil, err
		}
		return r.MichaelaFromCamp(to, location, scene, elapsed)
	}
	n, err := b.target(r, location)
	if err != nil {
		return nil, err
	}
	if fromCamp && from == 0 {
		from = michaelaHomeDungeon
	}
	prev, next := uint32(1), location
	switch {
	case from == michaelaHomeDungeon && to == n.Dungeon:
	case !fromCamp && from == n.Dungeon && to == michaelaHomeDungeon:
		prev, next = next, prev
	default:
		return nil, fmt.Errorf("invalid judgment travel %d to %d at %d", from, to, location)
	}
	return michaelaTransfer(r.Actor, from, to, prev, next, n.ObjectID, scene, &r, elapsed, fromCamp)
}

// NextPackets is the scripted Truth Piercer -> Last Show move. There is
// no C2367 from the client and no intervening installation of the home map.
func (b JudgmentBoard) NextPackets(r RaidRoster, from, oldLocation, newLocation uint32, scene []RaidPacket, elapsed time.Duration) ([]RaidPacket, error) {
	n, err := b.target(r, newLocation)
	if err != nil {
		return nil, err
	}
	j := b.Catalog
	prev := j.Presets[j.PhasePresets[1]][oldLocation]
	if b.Phase != 3 || prev != "2P_TRUTH_PIERCER" || from != j.Objects[prev].Dungeon || n.Name != "5P_LAST_SHOW" {
		return nil, fmt.Errorf("invalid judgment closing transition")
	}
	packets, err := michaelaTransfer(r.Actor, from, n.Dungeon, oldLocation, newLocation, n.ObjectID, scene, &r, elapsed, false)
	if err != nil {
		return nil, err
	}
	return packets[1:], nil
}

func (b JudgmentBoard) RetreatPackets(r RaidRoster, from, location uint32, alive []byte, town []RaidPacket, elapsed time.Duration) ([]RaidPacket, error) {
	n, err := b.target(r, location)
	if err != nil {
		return nil, err
	}
	if n.Dungeon != from {
		return nil, fmt.Errorf("invalid judgment retreat from %d at %d", from, location)
	}
	return r.MichaelaRetreat(from, location, alive, town, elapsed)
}
