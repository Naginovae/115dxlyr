package catalog

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

// The board, fame table and dungeon balance table use different identifiers.
// None of these constants is a client packet offset or a client request byte.
const (
	judgmentBase         = "contents/2026/fallensaintmichaela/"
	judgmentBalance      = judgmentBase + "dungeon/table/heroes_diff.tbl"
	judgmentMode         = "heroes"
	judgmentFameMode     = 7
	judgmentBalanceIndex = 4
)

// MichaelaJudgment is independent of the normal and hard routes. The two
// combat phases and the closing scene use board presets, not a linear course.
type MichaelaJudgment struct {
	MaxParties                                                        uint32
	Channel, MinimumFame, MinimumMembers, WeeklyClears, WeeklyRewards uint32
	Home, Field, CoinLimit, MinimumClears                             uint32
	Dungeons                                                          map[uint32]Dungeon
	RetrySeconds, RetryGroups                                         map[uint32]uint32
	// These are declared but unindexed and have no object, location or preset.
	Unindexed      []uint32
	Objects        map[string]MichaelaJudgmentObject
	Locations      map[uint32]MichaelaJudgmentLocation
	Presets        map[uint32]map[uint32]string
	PhasePresets   [3]uint32
	SymbolIDs      map[string]uint32
	InitialSymbols map[string]uint32
	Rings          []MichaelaJudgmentRing
	Candidates     map[string][]string
	Intervals      []uint32
	FinalSeconds   uint32
	BuffLimits     map[string]uint32
	BossHP         map[uint32][3]float32
	Cards          []RaidReward
	Special        []RaidReward // independent clear draw, including the empty outcome
	Bidding        RaidReward
	BiddingRate    uint32
}

type MichaelaJudgmentRing struct {
	Locations []uint32
	Counts    map[string]uint32
}

type MichaelaJudgmentLocation struct {
	Dungeon        uint32
	XY, SpecificXY [2]int32
	Phases         []uint32
}

type MichaelaJudgmentObject struct {
	ID, Dungeon, Boss, HP, LockedHP                             uint32
	Face                                                        int32
	OpensInner                                                  bool
	StateSymbol                                                 uint32
	Locks                                                       []uint32
	JudgmentDungeon, JudgmentThreshold, AfterJudgment, SharedHP uint32
}

// Read only a record's immediate children. Identically named fields under
// [BIDDING SYSTEM PROB] and the creation window have different semantics.
type judgmentRows map[int][]pvf.CompiledRecord

func judgmentTree(rows []pvf.CompiledRecord) judgmentRows {
	t := make(judgmentRows)
	for _, r := range rows {
		t[r.Parent] = append(t[r.Parent], r)
	}
	return t
}

func (t judgmentRows) rows(parent int, tag string) []pvf.CompiledRecord {
	var found []pvf.CompiledRecord
	for _, r := range t[parent] {
		if r.Name == tag {
			found = append(found, r)
		}
	}
	return found
}

func (t judgmentRows) one(parent int, tag string) pvf.CompiledRecord {
	rows := t.rows(parent, tag)
	if len(rows) != 1 {
		return pvf.CompiledRecord{Index: -2}
	}
	return rows[0]
}

func (t judgmentRows) number(parent int, tag string) uint32 {
	n, err := conquestNumbers(t.one(parent, tag))
	if err != nil || len(n) != 1 {
		return 0
	}
	return n[0]
}

func (t judgmentRows) text(parent int, tag string) string {
	c := t.one(parent, tag).Cells
	if len(c) != 1 {
		return ""
	}
	return c[0].Text
}

func judgmentUint(c pvf.CompiledCell) (uint32, error) {
	n, err := conquestNumbers(pvf.CompiledRecord{Cells: []pvf.CompiledCell{c}})
	if err != nil {
		return 0, err
	}
	return n[0], nil
}

func ImportMichaelaJudgment(a *pvf.Archive) (*MichaelaJudgment, error) {
	tables := map[string]judgmentRows{}
	var channel uint32
	for _, suffix := range []string{"normal", "heroes", "heroes.object", "heroes.buff", "symbol"} {
		table, err := a.CachedCompiledTable(judgmentBase + "etc/michaelaraid." + suffix + ".ctp")
		if err != nil {
			return nil, err
		}
		if suffix == "normal" {
			modes, err := michaelaWindowModes(table.Records)
			if err != nil {
				return nil, err
			}
			for id, names := range modes {
				if !slices.Contains(names, judgmentMode) {
					continue
				}
				if channel != 0 {
					return nil, fmt.Errorf("ambiguous Michaela heroes channel")
				}
				channel = id
			}
			if channel == 0 {
				return nil, fmt.Errorf("no heroes mode in Michaela raid list")
			}
		}
		tables[suffix] = judgmentTree(table.Records)
	}
	j := &MichaelaJudgment{Channel: channel}
	if err := j.readSymbols(tables["symbol"]); err != nil {
		return nil, err
	}
	if err := j.admission(a, tables["normal"]); err != nil {
		return nil, err
	}
	if err := j.readBoard(tables["heroes"], tables["heroes.object"], tables["heroes.buff"]); err != nil {
		return nil, err
	}
	if err := j.readDungeons(a, tables["heroes"]); err != nil {
		return nil, err
	}
	if err := j.readCards(a); err != nil {
		return nil, err
	}
	return j, nil
}

func (j *MichaelaJudgment) admission(a *pvf.Archive, t judgmentRows) error {
	j.Home = t.number(-1, "[HOME DUNGEON INDEX]")
	j.Field = t.number(-1, "[FIELD DUNGEON INDEX]")
	j.MinimumMembers = t.number(-1, "[RAID START MINIMUM MEMBER]")
	j.MaxParties = t.number(-1, "[RAID PARTY MAX]")
	if j.MaxParties == 0 || j.MaxParties > 3 {
		return fmt.Errorf("invalid Michaela party count %d", j.MaxParties)
	}
	j.WeeklyClears = t.number(-1, "[WEEKLY CLEAR COUNT]")
	j.WeeklyRewards = t.number(-1, "[WEEKLY REWARD COUNT]")
	if j.Home == 0 || j.Field == 0 || j.Home == j.Field || j.MinimumMembers == 0 || j.WeeklyClears == 0 || j.WeeklyRewards == 0 {
		return fmt.Errorf("incomplete Michaela admission settings")
	}
	s, err := a.Tokens("etc/dungeonetc/antievilinfo.etc")
	if err != nil {
		return err
	}
	groups, err := textBlocks(s, "specific info")
	if err != nil {
		return err
	}
	groups = slices.DeleteFunc(groups, func(g []pvf.Token) bool {
		id, _, ok := ordinarySingleInt(g, "[dungeon index]")
		return !ok || id != int64(j.Field)
	})
	j.MinimumFame, err = (raidDifficulty{15, judgmentMode, int64(j.Channel), judgmentFameMode}).fame(groups, nil)
	if err != nil {
		return err
	}
	for _, row := range t.rows(t.one(-1, "[BIDDING SYSTEM PROB]").Index, "[DIFFICULTY]") {
		n, err := conquestNumbers(row)
		if err != nil || len(n) != 2 {
			return fmt.Errorf("invalid bidding probability")
		}
		if n[0] == judgmentBalanceIndex {
			if j.BiddingRate != 0 || n[1] == 0 || n[1] > 10000 {
				return fmt.Errorf("invalid heroes bidding rate")
			}
			j.BiddingRate = n[1]
		}
	}
	if j.BiddingRate == 0 {
		return fmt.Errorf("missing heroes bidding rate")
	}
	return nil
}

func (j *MichaelaJudgment) readCards(a *pvf.Archive) error {
	tables, err := raidRewardTables(a)
	if err != nil {
		return err
	}
	idx, err := newRaidRewardIndex(a)
	if err != nil {
		return err
	}
	j.Cards, err = idx.modeCards(15, tables[15], judgmentMode)
	if err != nil {
		return err
	}
	// Read the independent special draw and auction lot only from clear
	// rewards. The similarly named disconnection table is not a second roll.
	groups, err := textBlocks(tables[15], "phase difficulty")
	if err != nil {
		return err
	}
	for _, group := range groups {
		if len(group) == 0 || group[0].Text != judgmentMode {
			continue
		}
		clear, err := textSingleBlock(group[1:], "clear reward item")
		if err != nil {
			return err
		}
		for _, r := range ordinaryBlocks(clear) {
			if !strings.EqualFold(r.Tag, "[state reward]") || len(r.Values) == 0 {
				continue
			}
			kind := r.Values[0].Text
			if kind != "bidding_item" && kind != "special_item" {
				continue
			}
			v, err := textBlockInts(r.Values[1:])
			if err != nil || len(v) != 5 || v[1] <= 0 {
				return fmt.Errorf("invalid heroes %s row", kind)
			}
			if kind == "special_item" {
				card := RaidReward{Group: kind, Weight: uint32(v[1])}
				if v[2] != -1 {
					if v[2] <= 0 {
						return fmt.Errorf("invalid judgment special recipe %d", v[2])
					}
					card.Recipe = uint32(v[2])
					card.draws, err = idx.recipe(card.Recipe)
					if err != nil {
						return fmt.Errorf("judgment special recipe %d: %w", card.Recipe, err)
					}
				}
				j.Special = append(j.Special, card)
				continue
			}
			if v[2] <= 0 || j.Bidding.Recipe != 0 {
				return fmt.Errorf("invalid heroes bidding item")
			}
			j.Bidding = RaidReward{Group: "bidding_item", Weight: uint32(v[1]), Recipe: uint32(v[2])}
			j.Bidding.draws, err = idx.recipe(j.Bidding.Recipe)
			if err != nil {
				return err
			}
		}
	}
	if j.Bidding.Recipe == 0 {
		return fmt.Errorf("missing heroes bidding item")
	}
	if !j.validSpecial() {
		return fmt.Errorf("incomplete judgment special draw")
	}
	return nil
}

func (j *MichaelaJudgment) validSpecial() bool {
	if j == nil || len(j.Special) != 2 {
		return false
	}
	empty := 0
	for _, card := range j.Special {
		if card.Group != "special_item" || card.Weight == 0 || (card.Recipe == 0) != (len(card.draws) == 0) {
			return false
		}
		if card.Recipe == 0 {
			empty++
		}
	}
	return empty == 1
}

// RollRewards resolves the ordinary cards plus exactly one independent
// special roll. Auction contents are never included in automatic mail.
func (j *MichaelaJudgment) RollRewards(roll func(uint64) uint64) ([]RaidReward, error) {
	if !j.validSpecial() {
		return nil, fmt.Errorf("incomplete judgment special draw")
	}
	items, err := RollRaidRewards(j.Cards, roll)
	if err != nil {
		return nil, err
	}
	special, err := pickRaidReward(j.Special, roll)
	if err != nil {
		return nil, err
	}
	if special.Recipe == 0 {
		return items, nil
	}
	return appendRaidCard(items, special, roll)
}

func (j *MichaelaJudgment) readBalance(a *pvf.Archive) error {
	// A partial export may have all room data but no HP table. Nil is
	// intentional: the caller can audit the maps, never infer hard-mode HP.
	if _, ok := a.FindFile(judgmentBalance); !ok {
		return nil
	}
	tokens, err := a.Tokens(judgmentBalance)
	if err != nil {
		return err
	}
	groups, err := textBlocks(tokens, "index")
	if err != nil {
		return err
	}
	j.BossHP = map[uint32][3]float32{}
	for _, g := range groups {
		if len(g) != 5 || g[0].Type != 0 || g[0].Value <= 0 || g[1].Type != 3 || g[1].Text != "[MAX_HP]" {
			return fmt.Errorf("invalid heroes HP entry")
		}
		id := uint32(g[0].Value)
		if _, exists := j.BossHP[id]; exists {
			return fmt.Errorf("duplicate heroes HP entry %d", id)
		}
		var hp [3]float32
		for i, c := range g[2:] {
			if c.Type != 2 || !(c.Number > 0) || math.IsInf(float64(c.Number), 0) {
				return fmt.Errorf("bad heroes HP for %d", id)
			}
			hp[i] = c.Number
		}
		j.BossHP[id] = hp
	}
	for name, o := range j.Objects {
		if _, ok := j.BossHP[o.Boss]; o.Boss != 0 && !ok {
			return fmt.Errorf("missing heroes HP for %s", name)
		}
	}
	return nil
}
