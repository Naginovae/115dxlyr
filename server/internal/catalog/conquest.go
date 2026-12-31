package catalog

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"dnflocal/internal/pvf"
)

type ConquestArea struct {
	Town, Area uint32
	X, Y       uint16
}

type ConquestWarp struct{ From, To [2]byte }

type ConquestTrial struct {
	Index, Weight, TimeoutSeconds uint32
	BuffType                      string
	Special, VerySpecial          bool
}

type ConquestSpawn struct {
	Template uint32
	X, Y, Z  int32
}

type ConquestSummon struct {
	Object   uint32
	X, Y, Z  int32
	Vote     bool
	Monsters []ConquestSpawn
}

type ConquestStage struct {
	DungeonID uint32
	Mazes     []Dungeon
	Bosses    []uint32
	Warps     []ConquestWarp
	exits     []map[ConquestWarp]bool
}

// AllowsMove checks the authored route only. Phase, gate and combat
// requirements are enforced by the session.
func (s ConquestStage) AllowsMove(maze byte, from, to [2]byte) bool {
	return int(maze) < len(s.exits) && s.exits[maze][ConquestWarp{from, to}]
}

// Conquest holds all authored variants. Route selects an active slot or one
// complete rotation once per admission. Keep the result for all retries.
type Conquest struct {
	Content, Channel                                                 uint16
	Name, Path                                                       string
	CounterDungeon, LootDungeon                                      uint32
	TingItem, TingCount, MonsterPiece                                uint32
	MinimumLevel                                                     byte
	Fame, RequiredQuest                                              uint32
	Fatigue, WeeklyEntries, WeeklyRewards, CoinLimit, Capacity       uint16
	MinCoinLimit, SingleCoinLimit, CoinCorrectionCount               uint16
	TimeLimitSeconds, StartSeconds, RewardSeconds, DisconnectSeconds uint32
	Recruiting, Waiting                                              ConquestArea
	Stages                                                           []ConquestStage
	// Map IDs for which CN has only an index. Their verified supplemental
	// scripts are isolated from the general CN script table.
	IndexedOnly []uint32

	// Nightmare, library and Final Trial.
	RotationStart                                                                                                          time.Time
	Rotations                                                                                                              [][]uint32
	NamedPositions, SavePoints, BuffPositions, BranchPositions                                                             [][2]byte
	BookMonsters                                                                                                           map[uint32]uint32
	ScrollMonsters, RandomBuffs, NamedKillBuffs                                                                            []uint32
	BossLimitSeconds                                                                                                       uint32
	TrialOptions                                                                                                           []ConquestTrial
	ActionPointKillMonster, ActionPointTimePenalty, ActionPointHitPenalty, ActionPointPotionPenalty, ActionPointDiePenalty int32

	// Castle, Moon Lake and Azure Main.
	GatePos, Phase1Start, HiddenPos                              [2]byte
	HiddenNamed                                                  uint32
	HiddenConditions                                             [][2]byte
	DamageRates                                                  map[[2]byte]uint32
	Gatekeeper, Zermio                                           uint32
	ForestNamed, LakeNamed, CampNamed                            uint32
	TroopMaxScore, TroopKillScore, FeverMaxScore, FeverKillScore uint32
	ZermioKillTroopScore, ZermioMoveInterval                     uint32
	GatekeeperBonusCoins                                         uint16
	ZermioStops                                                  [][2]byte
	Krakens                                                      map[[2]byte][]uint32
	KrakenDeaths                                                 map[uint32]uint32

	// Temple phases 0 and 1 summon monsters after room load.
	TempleSummons      map[uint32][]ConquestSummon
	TempleMajor        map[string]uint32
	TempleAliases      map[uint32]uint32
	TempleObjectTypes  map[uint32]int32
	TempleMorale       map[uint32][2]uint32
	TempleSubCards     []uint32
	TempleGrids        map[string][][2]byte
	TempleCards        [][]uint32
	SummonLevel        byte
	Phase1LimitSeconds uint32
}

var conquestSources = []struct {
	content, channel uint16
	name, path       string
}{
	{24, 101, "沉月湖", "2025/moonlake/etc/moonlake.cos"},
	{25, 102, "蔚蓝号", "2025/azuremain/etc/main.cos"},
	{26, 103, "幽冥女神殿", "2025/templeofdeath/etc/templeofdeath.cos"},
	{31, 108, "噩梦周常", "2025/unshacklednightmare/etc/normal.ctp"},
	{32, 109, "噩梦挑战", "2025/unshacklednightmare/etc/challenge.ctp"},
	{35, 116, "灵龟大书库", "2026/grandconstellationturtlelibrary/etc/grandconstellationturtlelibrary.ctp"},
	{36, 117, "叛教者城堡", "2026/castleoftheapostate/etc/castleoftheapostate.ctp"},
	{37, 122, "最后试炼", "2026/thefinaltrial/etc/thefinaltrial.ctp"},
}

var conquestCN = time.FixedZone("CN", 8*3600)

// TrialSeconds is the selected trial's floor limit, subject to the overall
// run deadline. Group and index are both needed: both groups use index 0.
func (c Conquest) TrialSeconds(floor int, special bool, index uint32) uint32 {
	if c.Content == 37 && floor > 0 && floor < len(c.Stages) {
		for _, trial := range c.TrialOptions {
			if trial.Special == special && trial.Index == index {
				return trial.TimeoutSeconds
			}
		}
	}
	return 0
}

func (c Conquest) HiddenDisappears(cleared map[[2]byte]bool) bool {
	if c.Content != 36 || len(c.HiddenConditions) == 0 {
		return false
	}
	for _, xy := range c.HiddenConditions {
		if !cleared[xy] {
			return false
		}
	}
	return true
}

func (c Conquest) RotationIndex(now time.Time) int {
	switch c.Content {
	case 31:
		if len(c.Stages) > 0 {
			return max(0, int(now.Sub(c.RotationStart)/(7*24*time.Hour))) % len(c.Stages)
		}
	case 32:
		if n := len(c.Stages); n > 0 {
			t, start := now.In(conquestCN).Add(-6*time.Hour), c.RotationStart.In(conquestCN).Add(-6*time.Hour)
			months := (t.Year()-start.Year())*12 + int(t.Month()) - int(start.Month())
			return (months%n + n) % n
		}
	case 35:
		if n := len(c.Rotations); n > 0 {
			weeks := int(math.Floor(now.Sub(c.RotationStart).Hours() / 168))
			return ((5+weeks)%n + n) % n
		}
	case 37:
		if len(c.Rotations) > 0 {
			return rand.IntN(len(c.Rotations))
		}
	}
	return 0
}

func (c Conquest) Route(now time.Time) []ConquestStage {
	return c.RouteAt(c.RotationIndex(now))
}

func (c Conquest) RouteAt(slot int) []ConquestStage {
	if slot < 0 {
		return nil
	}
	if c.Content == 31 || c.Content == 32 {
		if slot >= len(c.Stages) {
			return nil
		}
		return []ConquestStage{c.Stages[slot]}
	}
	out := slices.Clone(c.Stages)
	if c.Content != 35 && c.Content != 37 {
		return out
	}
	if slot >= len(c.Rotations) {
		return nil
	}
	// The import validates the event slots for each variant. Keep independent
	// monster slices so that selecting a new rotation cannot alter a live run.
	rotation := c.Rotations[slot]
	if c.Content == 37 && len(rotation)+1 != len(out) || c.Content == 35 && len(rotation) != len(c.NamedPositions) {
		return nil
	}
	for i := range out {
		if c.Content == 37 && i == 0 {
			continue
		}
		out[i].Mazes = slices.Clone(out[i].Mazes)
		if c.Content == 37 {
			out[i].Bosses = []uint32{rotation[i-1]}
		}
		for j := range out[i].Mazes {
			d := &out[i].Mazes[j]
			d.Rooms = slices.Clone(d.Rooms)
			for k := range d.Rooms {
				r := &d.Rooms[k]
				pos := [2]byte{r.X, r.Y}
				var template uint32
				if c.Content == 35 {
					if key := slices.Index(c.NamedPositions, pos); key >= 0 {
						template = rotation[key]
					}
				} else if pos == d.Boss {
					template = out[i].Bosses[0]
				}
				if template != 0 {
					slot := slices.IndexFunc(r.Monsters, func(m Monster) bool { return m.EventRow == 10000 })
					if slot < 0 {
						return nil
					}
					r.Monsters = slices.Clone(r.Monsters)
					r.Monsters[slot].Template = template
				}
			}
		}
	}
	return out
}

// ImportConquest returns independent complete routes and a diagnostic for
// each unavailable route. Index-only maps are enumerated explicitly.
func ImportConquest(a *pvf.Archive) (map[uint16]Conquest, error) {
	if a == nil {
		return nil, fmt.Errorf("missing conquest archive")
	}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, err
	}
	fame, err := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if err != nil {
		return nil, err
	}
	levels, err := textBlocks(fame, "specific info")
	if err != nil {
		return nil, err
	}
	out := make(map[uint16]Conquest)
	var failures []error
	for _, src := range conquestSources {
		c := Conquest{Content: src.content, Channel: src.channel, Name: src.name, Path: "contents/" + src.path}
		if err := c.importScript(idx, levels); err != nil {
			failures = append(failures, fmt.Errorf("conquest %d (%s): %w", src.content, src.path, err))
			continue
		}
		out[c.Content] = c
	}
	return out, errors.Join(failures...)
}

func (c *Conquest) importScript(idx raidStartIndex, levels [][]pvf.Token) error {
	var tokens []pvf.Token
	var err error
	if strings.HasSuffix(c.Path, ".ctp") {
		table, e := idx.archive.CachedCompiledTable(c.Path)
		if e != nil {
			return e
		}
		tokens, err = c.readTable(table)
	} else {
		tokens, err = idx.archive.Tokens(c.Path)
	}
	if err != nil {
		return err
	}
	if err = c.readRules(tokens); err != nil {
		return err
	}
	for _, block := range levels {
		if conquestValue(block, "dungeon index") != c.CounterDungeon {
			continue
		}
		fame := section(block, "[difficult]")
		if len(fame) >= 2 && fame[1].Type == 0 && fame[1].Value > 0 {
			c.Fame = uint32(fame[1].Value)
		}
		break
	}
	if c.Fame == 0 {
		return fmt.Errorf("missing fame for %d", c.CounterDungeon)
	}
	if !slices.ContainsFunc(c.Stages, func(s ConquestStage) bool { return s.DungeonID == c.CounterDungeon }) {
		return fmt.Errorf("counter %d is not an authored stage", c.CounterDungeon)
	}
	for i := range c.Stages {
		if err = c.readStage(idx, i, tokens); err != nil {
			return fmt.Errorf("stage %d: %w", i, err)
		}
	}
	return c.validateActors(idx)
}
