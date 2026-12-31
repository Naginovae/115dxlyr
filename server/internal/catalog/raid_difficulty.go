package catalog

import (
	"errors"
	"fmt"

	"dnflocal/internal/pvf"
)

// The shared-HP fixture and its attackable phase-two counterpart must
// belong to the same mode. Their name and category are verified on import.
var sirocoLiveActor = map[uint32]uint32{
	109011200: 109011129,
	109011826: 109011791,
	109012005: 109011970,
}

type raidDifficulty struct {
	raid          byte
	mode          string
	channel, code int64 // antievilinfo [channel kind] and [mode], or [hard limit fame] if channel is zero
}

var raidDifficulties = []raidDifficulty{
	{2, "single", 45, 2}, {3, "single", 50, 2},
	{6, "hard", 67, 1}, {6, "single", 68, 2}, {6, "apc", 68, 3},
	{7, "single", 78, 2}, {7, "apc", 78, 3},
	{8, "hard", 0, 1}, {11, "hard", 0, 1},
	{12, "hard", 0, 1}, {12, "single", 107, 5}, {12, "match", 107, 6},
	{14, "hard", 112, 1}, {14, "single", 120, 5}, {14, "match", 120, 6}, {14, "heroes", 112, 7},
	{15, "hard", 121, 1}, {15, "match", 126, 6},
}

// ImportRaidDifficultyRoutes keeps a failed script isolated to its own
// difficulty. Michaela's weekly solo course uses ImportMichaelaWeekly.
func ImportRaidDifficultyRoutes(a *pvf.Archive, normal map[byte][]Dungeon) (map[byte]map[string][]Dungeon, error) {
	out := make(map[byte]map[string][]Dungeon)
	for id, stages := range normal {
		if len(stages) > 0 {
			out[id] = map[string][]Dungeon{"normal": stages}
		}
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return out, err
	}
	list, err := ordinaryIndexedPaths(a, "etc/raid/raid.lst")
	if err != nil {
		return out, err
	}
	rules, err := ResolveScript(a, "etc/dungeonetc/antievilinfo.etc")
	if err != nil {
		return out, err
	}
	groups, err := textBlocks(rules.Cells, "specific info")
	if err != nil {
		return out, err
	}
	var problems []error
	for _, mode := range raidDifficulties {
		route, err := idx.raidDifficultyRoute(mode, list[uint32(mode.raid)], groups, normal[mode.raid])
		if err != nil {
			problems = append(problems, fmt.Errorf("raid %d %s: %w", mode.raid, mode.mode, err))
			continue
		}
		if out[mode.raid] == nil {
			out[mode.raid] = make(map[string][]Dungeon)
		}
		out[mode.raid][mode.mode] = route
	}
	return out, errors.Join(problems...)
}

func (m raidDifficulty) fame(groups [][]pvf.Token, cells []pvf.Token) (uint32, error) {
	if m.channel == 0 {
		v := section(cells, "[hard limit fame]")
		if len(v) != 1 || v[0].Type != 0 || v[0].Value <= 0 {
			return 0, fmt.Errorf("missing hard limit fame")
		}
		return uint32(v[0].Value), nil
	}
	var result uint32
	for _, g := range groups {
		channel, _, ok := ordinarySingleInt(g, "[channel kind]")
		if !ok || channel != m.channel {
			continue
		}
		pairs := section(g, "[mode]")
		for i := 0; i < len(pairs); i += 2 {
			if i+1 >= len(pairs) || pairs[i].Type != 0 || pairs[i+1].Type != 0 {
				return 0, fmt.Errorf("malformed fame table")
			}
			if int64(pairs[i].Value) != m.code {
				continue
			}
			if result != 0 || pairs[i+1].Value <= 0 {
				return 0, fmt.Errorf("invalid or duplicate fame")
			}
			result = uint32(pairs[i+1].Value)
		}
	}
	if result == 0 {
		return 0, fmt.Errorf("missing fame for channel %d mode %d", m.channel, m.code)
	}
	return result, nil
}

func (idx raidStartIndex) raidDifficultyRoute(m raidDifficulty, path string, groups [][]pvf.Token, normal []Dungeon) ([]Dungeon, error) {
	var src Script
	var err error
	if m.raid < 14 {
		src, err = ResolveScript(idx.archive, path)
		if err != nil {
			return nil, err
		}
	}
	fame, err := m.fame(groups, src.Cells)
	if err != nil {
		return nil, err
	}
	if m.raid >= 14 {
		return idx.modernDifficulty(m, normal, fame)
	}
	for _, spec := range normalRaidRoutes {
		if spec.id != m.raid {
			continue
		}
		var cells []pvf.Token
		if spec.id == 12 {
			const root = "contents/2025/artificialgodraid/etc/"
			cfg, err := ResolveScript(idx.archive, root+"artificialgod_"+m.mode+".etc")
			if err != nil {
				return nil, err
			}
			spec.objectTable = root + "nabelobject_" + m.mode + ".cos"
			cells = cfg.Cells
		} else {
			phase := map[string]string{"hard": "raid phase of hardmode", "single": "single raid phase", "apc": "single apc raid phase"}[m.mode]
			phases, err := textBlocks(src.Cells, phase)
			if err != nil {
				return nil, err
			}
			for _, p := range phases {
				cells = append(cells, p...)
			}
			if spec.id == 8 {
				// Bakal shares the road locations but hard mode has its
				// own patrol assignments. Do not copy ordinary patrols.
				locations, err := textBlocks(src.Cells, "locations")
				if err != nil {
					return nil, err
				}
				if len(locations) != 1 {
					return nil, fmt.Errorf("missing Bakal road layout")
				}
				cells = append(cells, locations[0]...)
			}
		}
		return idx.projectRaidRoute(spec, cells, fame)
	}
	return nil, fmt.Errorf("missing raid route specification")
}

// Board presets from Cn110DiregieWorldBoard and Cn110MichaelaFieldR32.
// The cache has the dungeons but no CTP board files. Project each board
// to one local party, visiting a shared encounter only once.
func (idx raidStartIndex) modernDifficulty(m raidDifficulty, normal []Dungeon, fame uint32) ([]Dungeon, error) {
	var ids []uint32
	switch {
	case m.raid == 14 && (m.mode == "single" || m.mode == "match"):
		ids = []uint32{100004613, 100004614, 100004615, 100004610, 100004611, 100004612, 100004608, 100004609}
	case m.raid == 14 && m.mode == "hard":
		ids = []uint32{100004601, 100004602, 100004603, 100004600, 100004683}
	case m.raid == 14 && m.mode == "heroes":
		// 56.7.15 delezieraid.heroes.object.ctp: objects 102/103/104
		// share the health of 300 (400002242). Only the former are fights.
		// One of the three opens 100. Object 200 uses the Nightmare finale.
		ids = []uint32{100004601, 100004602, 100004603, 100004600, 400002235}
	case m.raid == 15 && m.mode == "hard":
		// Begins in phase two. Both Lutariel slots use the same battlefield.
		ids = []uint32{100005137, 100005138, 100005139, 100005140, 100005142, 100005143, 100005144, 100005149, 100005145, 100005153, 100005154, 100005155, 100005156, 100005157, 100005158}
	case m.raid == 15 && m.mode == "match":
		ids = []uint32{100005126, 100005127, 100005128, 100005130, 100005131, 100005142, 100005144}
	default:
		return nil, fmt.Errorf("unknown board preset")
	}
	stages := make(map[uint32]Dungeon)
	for _, d := range normal {
		stages[d.ID] = d
	}
	out := make([]Dungeon, 0, len(ids))
	for _, id := range ids {
		d, ok := stages[id]
		if !ok && m.raid == 14 {
			src, err := ResolveScript(idx.archive, idx.dungeons[id])
			if err != nil {
				return nil, err
			}
			at, hunt := section(src.Cells, "[boss map]"), section(src.Cells, "[hunt boss]")
			if len(at) != 2 || at[0].Type != 0 || at[1].Type != 0 || at[0].Value < 0 || at[0].Value > 254 || at[1].Value < 0 || at[1].Value > 254 ||
				len(hunt) != 2 || hunt[0].Type != 0 || hunt[0].Value <= 0 || hunt[1].Value != 1 || !hasSection(src.Cells, "[no fatigue]") {
				return nil, fmt.Errorf("invalid board encounter %d", id)
			}
			xy := [2]byte{byte(at[0].Value), byte(at[1].Value)}
			d, err = idx.soloEncounter(id, "delezie raid", &xy, uint32(hunt[0].Value), 115, fame)
			if err != nil {
				return nil, err
			}
		} else if !ok {
			return nil, fmt.Errorf("missing encounter %d", id)
		}
		d.MinimumFame = fame
		out = append(out, d)
	}
	return out, nil
}
