package gamewire

import (
	"encoding/binary"
	"time"
)

// Inferred from the native OpeningSymbolValues and variant defaults. The
// scripts.db cache omits delezieraid.symbol.ctp. Keep these separate from
// the verified object index and HP records in case a build remaps symbols.
const (
	diregiePhaseSymbol  = 102
	diregieCoreHPSymbol = 108
)

// The board addresses objects by instance. Multiple instances can use one
// template (the final gates), and one instance can change state between maps.
type diregieObject struct {
	instance, index, node uint32
	face                  int32
	ai                    uint32
	locked                bool
	infections            []byte
	cureHP                uint64
}

func diregieSpawn(instance, index, node uint32, face int32, infections ...byte) diregieObject {
	return diregieObject{instance: instance, index: index, node: node, face: face, ai: 8, infections: infections}
}

func diregieOpeningObjects(mode string) []diregieObject {
	switch mode {
	case "hard":
		core := diregieSpawn(11, 100, 77, -1)
		core.locked = true
		return []diregieObject{core, diregieSpawn(12, 102, 17, -1), diregieSpawn(13, 103, 93, -1),
			diregieSpawn(14, 104, 97, -1), diregieSpawn(15, 300, 8, -1)}
	case "single":
		boss := diregieSpawn(1, 1, 77, 0)
		boss.ai = 0
		return []diregieObject{boss, diregieSpawn(2, 2, 58, 109), diregieSpawn(3, 3, 93, 12),
			diregieSpawn(4, 5, 15, 111), diregieSpawn(5, 6, 30, 13),
			diregieSpawn(6, 8, 61, 113), diregieSpawn(7, 9, 97, 14)}
	case "heroes":
		// The solo heroes route goes straight from the first HP encounter
		// to Last Supper. No side islands survive the transition.
		return []diregieObject{diregieSpawn(1, 1, 77, -1)}
	default:
		return []diregieObject{diregieSpawn(1, 1, 77, -1), diregieSpawn(2, 2, 58, 109), diregieSpawn(3, 3, 93, 12)}
	}
}

func diregieObjects(rows []diregieObject, remove bool) []byte {
	out := michaelaRows(len(rows), 64)
	put := binary.LittleEndian.PutUint32
	for i, o := range rows {
		row := out[4+64*i:]
		put(row, o.instance)
		if remove {
			put(row[4:], 1)
			o.index, o.node, o.face = 0xffffffff, 0xffffffff, -1
		}
		put(row[8:], o.index)
		put(row[12:], o.node)
		if o.locked {
			row[17] = 1
		}
		put(row[20:], uint32(o.face))
		put(row[24:], o.ai)
		binary.LittleEndian.PutUint64(row[28:], ^uint64(0))
		for j := 40; j < 64; j++ {
			row[j] = 255
		}
		for j, v := range o.infections {
			put(row[52+4*j:], uint32(v))
		}
	}
	return append(out, 0, 0, 0, 0)
}

func diregieObjectHP(rows []diregieObject, maxHP uint32) []byte {
	// N2788 pads its count, 93-byte records and trailing word to 16 bytes.
	out := make([]byte, (8+93*len(rows)+15)&^15)
	binary.LittleEndian.PutUint32(out, uint32(len(rows)))
	for i, o := range rows {
		row := out[4+93*i:]
		binary.LittleEndian.PutUint32(row, o.instance)
		binary.LittleEndian.PutUint64(row[4:], uint64(maxHP))
		binary.LittleEndian.PutUint64(row[12:], o.cureHP)
		row[84] = 255
	}
	return out
}

func appendDiregieLocation(out []byte, node uint32, pad uint16, owner uint32) []byte {
	if owner == 0 {
		owner = 0xffffffff
	}
	out = binary.LittleEndian.AppendUint32(out, node)
	out = binary.LittleEndian.AppendUint16(out, pad)
	out = binary.LittleEndian.AppendUint32(out, 2)
	return binary.LittleEndian.AppendUint32(out, owner)
}

// Location deltas use a two-byte tail, unlike the four-byte full snapshot.
func diregieChange(out []RaidPacket, maxHP uint32, rows []diregieObject, remove bool) []RaidPacket {
	locations := binary.LittleEndian.AppendUint32(nil, uint32(len(rows)))
	for _, row := range rows {
		owner := row.instance
		if remove {
			owner = 0
		}
		locations = appendDiregieLocation(locations, row.node, 0, owner)
	}
	out = append(out, RaidPacket{0, 2787, diregieObjects(rows, remove)}, RaidPacket{0, 2786, append(locations, 0, 0)})
	if !remove {
		out = append(out, RaidPacket{0, 2788, diregieObjectHP(rows, maxHP)})
	}
	return out
}

// ScheduleDiregieHardPhase2Locked assigns the first free node from each
// group. The solo board has no concurrent parties occupying these nodes.
func diregieHardWave() []diregieObject {
	return []diregieObject{
		diregieSpawn(16, 108, 74, 0, 0, 1, 2), diregieSpawn(17, 106, 75, 2, 3, 4, 5),
		diregieSpawn(18, 110, 79, 4, 0, 2, 4), diregieSpawn(19, 101, 53, 86, 1, 3, 5),
		diregieSpawn(20, 105, 3, 99, 0), diregieSpawn(21, 3, 60, 12, 1),
		diregieSpawn(22, 6, 59, 13, 2), diregieSpawn(23, 9, 94, 14, 3),
		diregieSpawn(24, 1, 27, 7, 0, 3), diregieSpawn(25, 2, 31, 8, 1, 4),
		diregieSpawn(26, 5, 45, 9, 2, 5), diregieSpawn(27, 8, 108, 10, 0, 5),
	}
}

func diregieHardArrival(dungeon uint32, stage int, maxHP uint32) ([]RaidPacket, uint32) {
	opening := diregieOpeningObjects("hard")
	switch dungeon {
	case 100004601, 100004602, 100004603:
		if int(dungeon-100004601) == stage {
			return nil, opening[stage+1].node
		}
		return nil, 0
	case 100004600:
		if stage != 3 {
			return nil, 0
		}
	case 100004683:
		if stage != 4 {
			return nil, 0
		}
	default:
		return nil, 0
	}
	core := opening[0]
	core.locked = false
	phase, node := uint32(2), core.node
	var out []RaidPacket
	if dungeon == 100004600 {
		out = diregieChange(out, maxHP, opening[1:], true)
		out = append(out, RaidPacket{0, 583, michaelaTimer(5001, 0, 0, 0)})
		out = diregieChange(out, maxHP, diregieHardWave(), false)
	} else {
		// The phase 4 encounter uses a gate, but damage is still reported
		// against the same core. The heal adds three health bars.
		phase, node, core.ai, core.cureHP = 4, 5, 6, 3*uint64(maxHP)
		out = diregieChange(out, maxHP, diregieHardWave(), true)
		out = diregieChange(out, maxHP, []diregieObject{diregieSpawn(28, 200, 5, -1),
			diregieSpawn(29, 200, 6, -1), diregieSpawn(30, 200, 7, -1)}, false)
	}
	buffs := michaelaRows(2, 36)
	for i, id := range []uint32{32, 33} {
		row := buffs[4+i*36:]
		binary.LittleEndian.PutUint32(row, id)
		binary.LittleEndian.PutUint32(row[4:], 1)
		binary.LittleEndian.PutUint32(row[8:], 0xffffffff)
	}
	out = append(out, RaidPacket{0, 2789, append(buffs, 0, 0, 0, 0)})
	// PublishHardCoreLocked: re-assert the unlocked instance, location
	// owner and HP together after the field load or the icon disappears.
	out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{diregiePhaseSymbol, phase}, [2]uint32{diregieCoreHPSymbol, maxHP + uint32(core.cureHP)})})
	return diregieChange(out, maxHP, []diregieObject{core}, false), node
}

// The compact native opening snapshot exposes three objects. For the
// sequential route, publish the remaining encounters as they are entered.
// Single and match end at Salgeifer. Heroes has its own two-map route.
func diregieArrival(mode string, dungeon uint32, stage int, maxHP uint32) ([]RaidPacket, uint32) {
	first := diregieOpeningObjects("single")
	if mode != "single" {
		copy(first, diregieOpeningObjects(mode))
	}
	type point struct {
		id  uint32
		obj diregieObject
	}
	path := []point{
		{100004613, first[2]}, {100004614, first[4]}, {100004615, first[6]},
		{100004610, first[1]}, {100004611, first[3]}, {100004612, first[5]},
	}
	hosdig := point{100004608, diregieSpawn(14, 105, 53, 99)}
	salgeifer := point{100004609, first[0]}
	switch mode {
	case "heroes":
		path = []point{{400002242, first[0]}, {400002235, diregieSpawn(11, 100, 77, -1)}}
	case "single", "match":
		path = append(path, hosdig, salgeifer)
	case "normal":
		path = append(path, point{100004616, diregieSpawn(8, 51, 45, 50)},
			point{100004617, diregieSpawn(9, 52, 2, 36)}, salgeifer, hosdig,
			point{100004605, diregieSpawn(11, 106, 57, 103)},
			point{100004606, diregieSpawn(12, 108, 84, 101)},
			point{100004607, diregieSpawn(13, 110, 3, 105)},
			point{100004601, diregieSpawn(16, 102, 57, 103)},
			point{100004602, diregieSpawn(17, 103, 84, 101)},
			point{100004603, diregieSpawn(18, 104, 3, 105)},
			point{100004600, diregieSpawn(19, 100, 77, -1)},
			point{100004604, diregieSpawn(20, 101, 64, -1)})
	}
	if stage < 0 || stage >= len(path) || path[stage].id != dungeon {
		return nil, 0
	}
	var out []RaidPacket
	if stage > 0 {
		out = diregieChange(out, maxHP, []diregieObject{path[stage-1].obj}, true)
	}
	if mode == "normal" && dungeon == hosdig.id || mode == "heroes" && stage == 1 {
		out = append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{diregiePhaseSymbol, 2}, [2]uint32{111, 0})})
	}
	target := path[stage].obj
	return diregieChange(out, maxHP, []diregieObject{target}, false), target.node
}

// DiregieEnteredPackets projects an authoritative solo stage onto the board
// after its room is installed. It never advances the run or grants rewards.
func DiregieEnteredPackets(r RaidRoster, dungeon uint32, stage int, started time.Time) []RaidPacket {
	if r.Request.Raid != 14 || r.Actor == 0 || r.Party > 3 || stage < 0 || started.Unix() < 0 || started.Unix() > 0x7fffffff {
		return nil
	}
	var out []RaidPacket
	var node uint32
	switch mode := r.Request.Difficulty(); mode {
	case "hard":
		out, node = diregieHardArrival(dungeon, stage, r.Request.boardMaxHP())
	case "normal", "match", "single", "heroes":
		out, node = diregieArrival(mode, dungeon, stage, r.Request.boardMaxHP())
	}
	if node == 0 {
		return nil
	}
	route := make([]byte, 32)
	route[0] = 1
	binary.LittleEndian.PutUint32(route[4:], node)
	binary.LittleEndian.PutUint32(route[8:], node)
	clock := binary.LittleEndian.AppendUint32(nil, 1)
	clock = binary.LittleEndian.AppendUint32(clock, uint32(started.Unix()))
	return append(out, RaidPacket{0, 570, inaeSymbols([2]uint32{152, 1})},
		RaidPacket{0, 2781, route}, RaidPacket{0, 2782, clock})
}
