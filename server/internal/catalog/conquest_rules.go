package catalog

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"dnflocal/internal/pvf"
)

// Read top-level rules shared with COS into typed fields. Nested CTP
// records stay scoped to their parents (especially trial indexes and names).
func (c *Conquest) readTable(t pvf.CompiledTable) ([]pvf.Token, error) {
	var out []pvf.Token
	for _, r := range t.Records {
		if r.Parent != -1 {
			if c.Content == 32 && t.Records[r.Parent].Name == "[action point value]" {
				if len(r.Cells) != 1 || float64(int32(r.Cells[0].Number)) != r.Cells[0].Number {
					return nil, fmt.Errorf("invalid action point %s", r.Name)
				}
				n := int32(r.Cells[0].Number)
				switch r.Name {
				case "[kill monster]":
					c.ActionPointKillMonster = n
				case "[time penalty]":
					c.ActionPointTimePenalty = n
				case "[hit penalty]":
					c.ActionPointHitPenalty = n
				case "[use potion penalty]":
					c.ActionPointPotionPenalty = n
				case "[die penalty]":
					c.ActionPointDiePenalty = n
				}
			}
			continue
		}
		out = append(out, pvf.Token{Type: 3, Text: r.Name})
		for _, v := range r.Cells {
			switch v.Type {
			case 1, 2:
				out = append(out, pvf.Token{Type: 6, Text: v.Text})
			case 3:
				out = append(out, pvf.Token{Type: 0, Value: int32(v.Byte)})
			case 4, 5:
				if float64(int32(v.Number)) == v.Number {
					out = append(out, pvf.Token{Type: 0, Value: int32(v.Number)})
				} else {
					out = append(out, pvf.Token{Type: 2})
				}
			default:
				out = append(out, pvf.Token{Type: 255})
			}
		}
	}
	if c.Content != 36 && c.Content != 37 {
		return out, nil
	}
	children := func(parent int, name string) []pvf.CompiledRecord {
		var records []pvf.CompiledRecord
		for _, r := range t.Records {
			if r.Parent == parent && r.Name == "["+name+"]" {
				records = append(records, r)
			}
		}
		return records
	}
	var err error
	one := func(parent int, name string) pvf.CompiledRecord {
		rows := children(parent, name)
		if len(rows) != 1 {
			err = fmt.Errorf("expected one [%s] under %d", name, parent)
			return pvf.CompiledRecord{Index: -2}
		}
		return rows[0]
	}
	value := func(parent int, name string) pvf.CompiledCell {
		row := one(parent, name)
		if len(row.Cells) == 0 {
			err = fmt.Errorf("missing [%s] value", name)
			return pvf.CompiledCell{}
		}
		return row.Cells[0]
	}
	number := func(parent int, name string) uint32 {
		cell := value(parent, name)
		if (cell.Type != 4 && cell.Type != 5) || float64(uint32(cell.Number)) != cell.Number {
			err = fmt.Errorf("invalid [%s] number", name)
		}
		return uint32(cell.Number)
	}
	if c.Content == 36 {
		positions := func(parent int, name string) [][2]byte {
			row := one(parent, name)
			var positions [][2]byte
			for i := 0; i+1 < len(row.Cells); i += 2 {
				x, y := row.Cells[i].Number, row.Cells[i+1].Number
				if float64(byte(x)) != x || float64(byte(y)) != y {
					err = fmt.Errorf("invalid [%s]", name)
					break
				}
				positions = append(positions, [2]byte{byte(x), byte(y)})
			}
			if len(positions) == 0 || len(row.Cells)%2 != 0 {
				err = fmt.Errorf("missing [%s]", name)
				return [][2]byte{{}}
			}
			return positions
		}
		phases := children(one(-1, "dungeon phase").Index, "phase")
		if len(phases) != 2 {
			return nil, fmt.Errorf("invalid castle phases")
		}
		for _, phase := range phases {
			switch number(phase.Index, "order") {
			case 0:
				c.GatePos = positions(phase.Index, "gate pos")[0]
			case 1:
				c.Phase1Start = positions(phase.Index, "start pos")[0]
			}
		}
		hidden := one(-1, "hidden named disappear condition").Index
		c.HiddenNamed = number(hidden, "monster index")
		c.HiddenPos = positions(hidden, "named pos")[0]
		c.HiddenConditions = positions(hidden, "condition pos")
		return out, err
	}
	byName := make(map[string]uint32)
	for _, info := range children(one(-1, "BOSS INFO").Index, "INFO") {
		byName[value(info.Index, "TYPE").Text] = number(info.Index, "MONSTERS")
	}
	for _, rotation := range children(one(-1, "BOSS ROTATION").Index, "ROTATION") {
		var bosses []uint32
		for _, v := range rotation.Cells {
			id := byName[v.Text]
			if id == 0 {
				return nil, fmt.Errorf("missing trial boss %s", v.Text)
			}
			bosses = append(bosses, id)
		}
		if len(bosses) != 4 {
			return nil, fmt.Errorf("invalid trial rotation")
		}
		c.Rotations = append(c.Rotations, bosses)
	}
	for _, group := range children(one(-1, "TRIAL GROUP INFO").Index, "GROUP INFO") {
		kind := value(group.Index, "GROUP TYPE").Text
		if kind != "normal" && kind != "special" {
			return nil, fmt.Errorf("invalid trial type %s", kind)
		}
		for _, opt := range children(group.Index, "INFO") {
			i := opt.Index
			c.TrialOptions = append(c.TrialOptions, ConquestTrial{
				Index: number(i, "INDEX"), Weight: number(i, "RATE"), TimeoutSeconds: number(i, "DUNGEON TIME OUT SECOND"),
				BuffType: value(i, "BUFF TYPE").Text, Special: kind == "special", VerySpecial: len(children(i, "IS VERY SPECIAL")) > 0,
			})
		}
	}
	if len(c.Rotations) == 0 || len(c.TrialOptions) == 0 {
		return nil, fmt.Errorf("missing trial rotations or options")
	}
	return out, err
}

func conquestUint(t pvf.Token) uint32 {
	if t.Type != 0 || t.Value < 0 {
		return 0
	}
	return uint32(t.Value)
}

func conquestValue(cells []pvf.Token, name string) uint32 {
	row := section(cells, "["+name+"]")
	if len(row) == 0 {
		return 0
	}
	return conquestUint(row[0])
}

func conquestText(cells []pvf.Token, name string) string {
	row := section(cells, "["+name+"]")
	if len(row) == 0 {
		return ""
	}
	return row[0].Text
}

func conquestPositions(values []pvf.Token, width int) [][2]byte {
	if len(values)%width != 0 {
		return nil
	}
	var result [][2]byte
	for i := 0; i < len(values); i += width {
		x, y := values[i+width-2], values[i+width-1]
		if x.Type != 0 || y.Type != 0 || x.Value < 0 || y.Value < 0 || x.Value > 255 || y.Value > 255 {
			return nil
		}
		result = append(result, [2]byte{byte(x.Value), byte(y.Value)})
	}
	return result
}

func (c *Conquest) readRules(t []pvf.Token) error {
	var err error
	get := func(name string) uint32 { return conquestValue(t, name) }
	small := func(name string) uint16 {
		n := get(name)
		if n > math.MaxUint16 {
			err = fmt.Errorf("invalid conquest %s", name)
		}
		return uint16(n)
	}
	area := func(name string) ConquestArea {
		row := section(t, "["+name+"]")
		if len(row) != 4 || conquestUint(row[0]) == 0 || conquestUint(row[2]) > 65535 || conquestUint(row[3]) > 65535 {
			err = fmt.Errorf("invalid area %s", name)
			return ConquestArea{}
		}
		return ConquestArea{conquestUint(row[0]), conquestUint(row[1]), uint16(row[2].Value), uint16(row[3].Value)}
	}
	c.CounterDungeon = get("incount dungeon index")
	c.LootDungeon = c.CounterDungeon
	c.RequiredQuest = get("need quest party join")
	c.Capacity = small("member limit for client")
	c.Fatigue = small("need fatigue")
	c.MinCoinLimit, c.SingleCoinLimit, c.CoinCorrectionCount = small("MIN COIN LIMIT"), small("single coin limit"), small("coin correction count")
	c.WeeklyEntries, c.WeeklyRewards = small("weekly max dungeon incount"), small("weekly max reward count")
	c.TimeLimitSeconds, c.StartSeconds = get("dungeon clear limit time"), get("start time")
	c.RewardSeconds, c.DisconnectSeconds = get("reward time"), get("disconnect wait time")
	c.CoinLimit = small("start coin")
	if c.CoinLimit == 0 {
		c.CoinLimit = small("coin limit")
	}
	c.Recruiting, c.Waiting = area("recruiting area"), area("party waiting area")
	c.MonsterPiece = get("monster piece reward")
	ting := section(t, "[ting reward data]")
	for i := 0; i+3 < len(ting); i += 4 {
		if ting[i].Text == "normal" && ting[i+1].Text == "basic" {
			c.TingItem, c.TingCount = conquestUint(ting[i+2]), conquestUint(ting[i+3])
			break
		}
	}
	if err != nil {
		return err
	}
	if c.CounterDungeon == 0 || c.Capacity == 0 || c.TimeLimitSeconds == 0 || c.DisconnectSeconds == 0 ||
		c.Content != 32 && (c.WeeklyEntries == 0 || c.WeeklyRewards == 0 || c.Fatigue == 0) {
		return fmt.Errorf("invalid conquest admission rules")
	}
	add := func(id uint32, boss uint32) {
		stage := ConquestStage{DungeonID: id}
		if boss > 0 {
			stage.Bosses = []uint32{boss}
		}
		c.Stages = append(c.Stages, stage)
	}
	switch c.Content {
	case 24:
		troop, e := textSingleBlock(t, "troop gauge")
		if e != nil {
			return e
		}
		fever, e := textSingleBlock(t, "fever gauge")
		if e != nil {
			return e
		}
		c.TroopMaxScore, c.TroopKillScore = conquestValue(troop, "max score"), conquestValue(troop, "score per kill")
		c.FeverMaxScore, c.FeverKillScore = conquestValue(fever, "max score"), conquestValue(fever, "score per kill")
		c.ForestNamed, c.LakeNamed, c.CampNamed = get("forest"), get("lake"), get("camp")
		c.GatekeeperBonusCoins = 4 // CN solo gatekeeper bonus, separate from retry correction.
		c.ZermioKillTroopScore, c.ZermioMoveInterval = get("kill troop score"), get("move interval")
		c.Gatekeeper, c.Zermio = get("door keeper"), get("zermio")
		c.ZermioStops = conquestPositions(section(t, "[next at]"), 2)
		add(get("floor 1 dungeon index"), c.Gatekeeper)
		add(get("floor 2 dungeon index"), get("floor 2 boss index"))
	case 25:
		add(get("dungeon index"), get("last boss monster index"))
		groups, err := textBlocks(t, "kraken")
		if err != nil {
			return err
		}
		c.Krakens = map[[2]byte][]uint32{}
		c.KrakenDeaths = map[uint32]uint32{}
		for _, g := range groups {
			pos := conquestPositions(section(g, "[show coordinate]"), 2)
			if len(pos) != 1 {
				return fmt.Errorf("invalid kraken position")
			}
			id := conquestValue(g, "index")
			c.Krakens[pos[0]] = append(c.Krakens[pos[0]], id)
			c.KrakenDeaths[id] = conquestValue(g, "died monster index")
		}
	case 26:
		phase := section(t, "[dungeon phase]")
		if len(phase) != 6 {
			return fmt.Errorf("invalid temple phase order")
		}
		for i := 0; i < 6; i += 2 {
			if int(phase[i].Value) != 1+i/2 {
				return fmt.Errorf("invalid temple phase")
			}
			add(conquestUint(phase[i+1]), 0)
		}
		c.Stages[2].Bosses = []uint32{get("last monster index")}
		c.SummonLevel = byte(get("summon monster level"))
		c.Phase1LimitSeconds = get("phase 1 limit sec")
		c.TempleSummons = map[uint32][]ConquestSummon{}
		c.TempleMajor = map[string]uint32{}
		major := section(t, "[major monster type]")
		for i := 0; i+1 < len(major); i += 2 {
			c.TempleMajor[major[i+1].Text] = conquestUint(major[i])
		}
		c.TempleAliases = map[uint32]uint32{}
		aliases := section(t, "[real monster index]")
		for i := 0; i+1 < len(aliases); i += 2 {
			c.TempleAliases[conquestUint(aliases[i+1])] = conquestUint(aliases[i])
		}
		c.TempleObjectTypes = map[uint32]int32{}
		objects := section(t, "[interactive object type]")
		for i := 0; i+2 < len(objects); i += 3 {
			c.TempleObjectTypes[conquestUint(objects[i+1])] = int32(i/3 + 1)
		}
		c.TempleMorale = map[uint32][2]uint32{}
		morale := section(t, "[morale add value]")
		for i := 0; i+2 < len(morale); i += 3 {
			id := conquestUint(morale[i])
			value := c.TempleMorale[id]
			switch morale[i+1].Text {
			case "lv":
				value[0] = conquestUint(morale[i+2])
			case "exp":
				value[1] = conquestUint(morale[i+2])
			default:
				return fmt.Errorf("invalid morale type %s", morale[i+1].Text)
			}
			c.TempleMorale[id] = value
		}
		for _, v := range section(t, "[sub effect id list]") {
			c.TempleSubCards = append(c.TempleSubCards, conquestUint(v))
		}
		c.TempleGrids = map[string][][2]byte{}
		grids, e := textBlocks(t, "target")
		if e != nil {
			return e
		}
		for _, g := range grids {
			c.TempleGrids[conquestText(g, "type")] = conquestPositions(section(g, "[grid]"), 2)
		}
		cards, e := textBlocks(t, "card")
		if e != nil {
			return e
		}
		for _, g := range cards {
			var ids []uint32
			for _, v := range section(g, "[effect id list]") {
				ids = append(ids, conquestUint(v))
			}
			c.TempleCards = append(c.TempleCards, ids)
		}
	case 31, 32:
		slots := section(t, "[dungeon slot info list]")
		if len(slots) == 0 || len(slots)%3 != 0 {
			return fmt.Errorf("invalid nightmare slots")
		}
		for i := 0; i < len(slots); i += 3 {
			add(conquestUint(slots[i]), conquestUint(slots[i+2]))
		}
		c.RotationStart, err = time.ParseInLocation("2006-01-02 15:04:05", conquestText(t, "rotation start time"), conquestCN)
		if err != nil {
			return err
		}
		if c.Content == 31 { // CN weekly rule, absent in the DGN
			c.CoinLimit = 4
		} else { // Challenge rankings have no weekly card roll.
			c.LootDungeon = 0
		}
	case 35:
		add(c.CounterDungeon, get("last boss monster index"))
		c.BossLimitSeconds = get("boss limit time")
		c.SavePoints = conquestPositions(section(t, "[save point]"), 3)
		c.NamedPositions = conquestPositions(section(t, "[named monster map pos]"), 3)
		c.BuffPositions = conquestPositions(section(t, "[buff map pos]"), 3)
		c.BranchPositions = conquestPositions(section(t, "[branch path]"), 3)
		c.BookMonsters = map[uint32]uint32{}
		books := section(t, "[book monster info]")
		for i := 0; i+1 < len(books); i += 2 {
			c.BookMonsters[conquestUint(books[i])] = conquestUint(books[i+1])
		}
		for _, v := range section(t, "[scroll monster info]") {
			c.ScrollMonsters = append(c.ScrollMonsters, conquestUint(v))
		}
		buffs := section(t, "[random buff passive index]")
		for i := 0; i+1 < len(buffs); i += 2 {
			c.RandomBuffs = append(c.RandomBuffs, conquestUint(buffs[i]))
		}
		kills := section(t, "[named kill buff index]")
		c.NamedKillBuffs = make([]uint32, len(kills)/2)
		for i := 0; i+1 < len(kills); i += 2 {
			slot := int(conquestUint(kills[i])) - 1
			if slot < 0 || slot >= len(c.NamedKillBuffs) || c.NamedKillBuffs[slot] != 0 {
				return fmt.Errorf("invalid named kill buff slot")
			}
			c.NamedKillBuffs[slot] = conquestUint(kills[i+1])
		}
		rotation := section(t, "[named monster weekly placing rotation]")
		if len(c.NamedPositions) != 3 || len(rotation) == 0 || len(rotation)%3 != 0 {
			return fmt.Errorf("invalid library rotation")
		}
		c.RotationStart = time.Date(2026, 10, 22, 6, 0, 0, 0, conquestCN)
		for i := 0; i < len(rotation); i += 3 {
			c.Rotations = append(c.Rotations, []uint32{conquestUint(rotation[i]), conquestUint(rotation[i+1]), conquestUint(rotation[i+2])})
		}
	case 36:
		add(c.CounterDungeon, get("boss name"))
		c.DamageRates = map[[2]byte]uint32{}
		rates := section(t, "[damage rate info]")
		if len(rates)%3 != 0 {
			return fmt.Errorf("invalid castle damage table")
		}
		for i := 0; i < len(rates); i += 3 {
			xy := conquestPositions(rates[i:i+2], 2)
			if len(xy) != 1 {
				return fmt.Errorf("invalid castle damage coordinate")
			}
			c.DamageRates[xy[0]] = conquestUint(rates[i+2])
		}
	case 37:
		if c.MinCoinLimit == 0 || c.MinCoinLimit > c.CoinLimit {
			return fmt.Errorf("invalid trial coin limits")
		}
		floors := section(t, "[DUNGEONS]")
		if len(floors) != 10 {
			return fmt.Errorf("invalid trial dungeon list")
		}
		for i := 0; i < len(floors); i += 2 {
			if !strings.EqualFold(floors[i].Text, fmt.Sprintf("%df", i/2)) {
				return fmt.Errorf("invalid trial floor")
			}
			add(conquestUint(floors[i+1]), 0)
		}
		for _, rotation := range c.Rotations {
			for i, id := range rotation {
				s := &c.Stages[i+1]
				if !slices.Contains(s.Bosses, id) {
					s.Bosses = append(s.Bosses, id)
				}
			}
		}
	}
	return nil
}
