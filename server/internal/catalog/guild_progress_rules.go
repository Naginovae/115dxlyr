package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

const GuildCoinID uint32 = 490011648

type GuildNPCLevelRule struct{ Level, RequiredGrade, RequiredLevel, Funds, Crystal, Days int }
type GuildNPCRule struct {
	ID       uint32
	Contract bool
	Levels   map[int]GuildNPCLevelRule
}
type GuildBenefitRule struct {
	ID, NPC                       uint32
	MinLevel                      int
	Common                        bool
	Type, Cost1Kind, Cost2Kind    string
	Cost1, Cost2, DurationMinutes int
	Params                        []int
}
type GuildContentRule struct{ ID, Kind, Value, Days, Currency, Item, Flag, Cost int }
type GuildCargoTier struct{ Slots, Gold, Mileage, Cubes, Add int }
type GuildProgressRules struct {
	GuildRules
	MaxCrystal, NPCBonusHours, ContractLimitDays int
	ProperContribution, DonateContribution       int
	WeeklyRewardID, WeeklyRewardCount            uint32
	FundsCap, CoinCap, WeeklyCap, StoneStats     [5]int
	StoneBuff                                    [5]uint32
	TrainerMatchBuff                             uint32 // exact current PVF dungeon_one_match native effect, 0 unsupported
	NPCs                                         map[uint32]GuildNPCRule
	ContractCosts                                map[[2]int]int
	Benefits                                     map[uint32]GuildBenefitRule
	Contents                                     map[int]GuildContentRule
	CargoTiers                                   map[int]GuildCargoTier
	CargoMax                                     int
	CargoBlockedRarity                           []bool
	RewardItems                                  map[uint32]Item
	DeferredRewards                              map[uint32]string
}

func guildInt(t pvf.Token) (int, error) {
	if t.Type != 0 && t.Type != 1 {
		return 0, fmt.Errorf("expected guild integer")
	}
	return int(t.Value), nil
}
func guildSection(c []pvf.Token, open, close string) ([]pvf.Token, error) {
	start := -1
	for i, t := range c {
		if t.Type == 3 && t.Text == open {
			if start != -1 {
				return nil, fmt.Errorf("duplicate guild section %s", open)
			}
			start = i + 1
		}
		if start >= 0 && t.Type == 3 && t.Text == close {
			return c[start:i], nil
		}
	}
	return nil, fmt.Errorf("missing guild section %s", open)
}
func guildVal(c []pvf.Token, tag string) (int, error) {
	for i, t := range c {
		if t.Type == 3 && t.Text == tag && i+1 < len(c) {
			return guildInt(c[i+1])
		}
	}
	return 0, fmt.Errorf("missing guild tag %s", tag)
}
func guildNumericRows(c []pvf.Token, width int) ([][]int, error) {
	var out [][]int
	for i := 0; i < len(c); {
		if c[i].Type == 3 && c[i].Text == "" {
			i++
			continue
		}
		if c[i].Type == 6 && c[i].Text == "" {
			i++
			continue
		}
		if i+width > len(c) {
			return nil, fmt.Errorf("short guild numeric row")
		}
		row := make([]int, width)
		for j := range row {
			n, e := guildInt(c[i+j])
			if e != nil {
				return nil, e
			}
			row[j] = n
		}
		out = append(out, row)
		i += width
	}
	return out, nil
}
func ImportGuildProgressRules(a *pvf.Archive) (*GuildProgressRules, error) {
	base, e := ImportGuildRules(a)
	if e != nil {
		return nil, e
	}
	guild, e := a.Tokens("etc/guild.etc")
	if e != nil {
		return nil, e
	}
	reform, e := a.Tokens("etc/guildreform.etc")
	if e != nil {
		return nil, e
	}
	r := &GuildProgressRules{GuildRules: base, NPCs: map[uint32]GuildNPCRule{}, ContractCosts: map[[2]int]int{}, Benefits: map[uint32]GuildBenefitRule{}, Contents: map[int]GuildContentRule{}, CargoTiers: map[int]GuildCargoTier{}, RewardItems: map[uint32]Item{}}
	if r.MaxCrystal, e = guildVal(reform, "[guild crystal max]"); e != nil {
		return nil, e
	}
	if r.NPCBonusHours, e = guildVal(reform, "[daily attendance npc levelup time bonus]"); e != nil {
		return nil, e
	}
	if r.ContractLimitDays, e = guildVal(reform, "[npc contract limit days]"); e != nil {
		return nil, e
	}
	if r.ProperContribution, e = guildVal(guild, "[proper dungeon clear]"); e != nil {
		return nil, e
	}
	if r.DonateContribution, e = guildVal(guild, "[guild donate]"); e != nil {
		return nil, e
	}
	weekly, e := guildSection(guild, "[guild member reward]", "[/guild member reward]")
	if e != nil {
		return nil, e
	}
	for i, t := range weekly {
		if t.Type == 3 && t.Text == "[item]" && i+2 < len(weekly) {
			id, e := guildInt(weekly[i+1])
			if e != nil {
				return nil, e
			}
			count, e := guildInt(weekly[i+2])
			if e != nil || id <= 0 || count <= 0 {
				return nil, fmt.Errorf("invalid guild reward")
			}
			r.WeeklyRewardID, r.WeeklyRewardCount = uint32(id), uint32(count)
		}
	}
	if r.WeeklyRewardID == 0 || r.MaxCrystal <= 0 || r.ContractLimitDays <= 0 || r.ProperContribution <= 0 {
		return nil, fmt.Errorf("invalid guild progression source")
	}
	grades := map[string]int{"low class": 0, "mid class": 1, "high class": 2, "guardian": 3, "conqueror": 4}
	for i := 0; i < len(reform); i++ {
		if reform[i].Type != 3 || reform[i].Text != "[npc index]" {
			continue
		}
		if i+1 >= len(reform) {
			return nil, fmt.Errorf("truncated guild NPC")
		}
		id, e := guildInt(reform[i+1])
		if e != nil || id < 400001060 || id > 400001067 {
			return nil, fmt.Errorf("unknown guild NPC")
		}
		end := i + 2
		for end < len(reform) && !(reform[end].Type == 3 && reform[end].Text == "[/npc index]") {
			end++
		}
		if end == len(reform) {
			return nil, fmt.Errorf("unterminated guild NPC")
		}
		c := reform[i+2 : end]
		levels, e := guildSection(c, "[level info]", "[/level info]")
		if e != nil {
			return nil, e
		}
		npc := GuildNPCRule{ID: uint32(id), Contract: id >= 400001064, Levels: map[int]GuildNPCLevelRule{}}
		if len(levels)%9 != 0 {
			return nil, fmt.Errorf("invalid guild NPC level rows")
		}
		for j := 0; j < len(levels); j += 9 {
			row := levels[j : j+9]
			lv, e := guildInt(row[0])
			if e != nil {
				return nil, e
			}
			grade, ok := grades[row[2].Text]
			if !ok || row[4].Text != "public funds" || row[6].Text != "guild crystal" {
				return nil, fmt.Errorf("unknown guild NPC costs")
			}
			req, e := guildInt(row[3])
			if e != nil {
				return nil, e
			}
			fund, e := guildInt(row[5])
			if e != nil {
				return nil, e
			}
			crystal, e := guildInt(row[7])
			if e != nil {
				return nil, e
			}
			days, e := guildInt(row[8])
			if e != nil || lv < 1 || fund < 0 || crystal < 0 || days < 0 {
				return nil, fmt.Errorf("invalid guild NPC level cost")
			}
			npc.Levels[lv] = GuildNPCLevelRule{Level: lv, RequiredGrade: grade, RequiredLevel: req, Funds: fund, Crystal: crystal, Days: days}
		}
		r.NPCs[npc.ID] = npc
		i = end
	}
	if len(r.NPCs) != 8 {
		return nil, fmt.Errorf("missing guild NPC rules")
	}
	contract, e := guildSection(reform, "[npc contract info]", "[/npc contract info]")
	if e != nil {
		return nil, e
	}
	cr, e := guildNumericRows(contract, 3)
	if e != nil {
		return nil, e
	}
	for _, x := range cr {
		if x[0] < 1 || x[1] < 1 || x[2] < 1 {
			return nil, fmt.Errorf("invalid guild NPC contract")
		}
		r.ContractCosts[[2]int{x[0], x[1]}] = x[2]
	}
	benefits, e := guildSection(reform, "[npc benefit info]", "[/npc benefit info]")
	if e != nil {
		return nil, e
	}
	for i := 0; i < len(benefits); {
		if i+11 > len(benefits) {
			return nil, fmt.Errorf("short guild benefit")
		}
		v := benefits[i : i+11]
		id, e := guildInt(v[0])
		if e != nil {
			return nil, e
		}
		npc, e := guildInt(v[1])
		if e != nil {
			return nil, e
		}
		lv, e := guildInt(v[2])
		if e != nil {
			return nil, e
		}
		cost1, e := guildInt(v[6])
		if e != nil {
			return nil, e
		}
		cost2, e := guildInt(v[8])
		if e != nil {
			return nil, e
		}
		duration, e := guildInt(v[9])
		if e != nil {
			return nil, e
		}
		n, e := guildInt(v[10])
		if e != nil || n < 0 || n > 3 || i+11+n > len(benefits) {
			return nil, fmt.Errorf("invalid guild benefit params")
		}
		b := GuildBenefitRule{ID: uint32(id), NPC: uint32(npc), MinLevel: lv, Common: v[3].Text == "common", Type: v[4].Text, Cost1Kind: v[5].Text, Cost2Kind: v[7].Text, Cost1: cost1, Cost2: cost2, DurationMinutes: duration}
		if (v[3].Text != "common" && v[3].Text != "individual") || lv < 1 || cost1 < 0 || cost2 < 0 || duration < 0 {
			return nil, fmt.Errorf("invalid guild benefit")
		}
		for j := 0; j < n; j++ {
			x, e := guildInt(benefits[i+11+j])
			if e != nil {
				return nil, e
			}
			b.Params = append(b.Params, x)
		}
		r.Benefits[b.ID] = b
		i += 11 + n
		if npc == 400001060 && lv <= 5 && len(b.Params) > 0 {
			switch b.Type {
			case "public guild funds":
				r.FundsCap[lv-1] = b.Params[0]
			case "private guild coins":
				r.CoinCap[lv-1] = b.Params[0]
			case "weekly guild contrib":
				r.WeeklyCap[lv-1] = b.Params[0]
			case "guild various buff":
				if len(b.Params) != 2 {
					return nil, fmt.Errorf("invalid guardian stone buff")
				}
				r.StoneBuff[lv-1] = uint32(b.Params[0])
				r.StoneStats[lv-1] = b.Params[1]
			}
		}
	}
	for i := 0; i < 5; i++ {
		if r.FundsCap[i] <= 0 || r.CoinCap[i] <= 0 || r.WeeklyCap[i] <= 0 || r.StoneStats[i] <= 0 || r.StoneBuff[i] == 0 {
			return nil, fmt.Errorf("missing guild stone benefit level %d", i+1)
		}
	}
	contents, e := guildSection(guild, "[guild contents list]", "[/guild contents list]")
	if e != nil {
		return nil, e
	}
	rows, e := guildNumericRows(contents, 8)
	if e != nil {
		return nil, e
	}
	for _, x := range rows {
		r.Contents[x[0]] = GuildContentRule{ID: x[0], Kind: x[1], Value: x[2], Days: x[3], Currency: x[4], Item: x[5], Flag: x[6], Cost: x[7]}
	}
	cargo, e := guildSection(guild, "[guild storage upgrade info]", "[/guild storage upgrade info]")
	if e != nil {
		return nil, e
	}
	tiers, e := guildNumericRows(cargo, 5)
	if e != nil {
		return nil, e
	}
	for _, x := range tiers {
		r.CargoTiers[x[0]] = GuildCargoTier{Slots: x[0], Gold: x[1], Mileage: x[2], Cubes: x[3], Add: x[4]}
	}
	if r.CargoMax, e = guildVal(guild, "[guild cargo size limit]"); e != nil {
		return nil, e
	}
	blocked, e := guildSection(guild, "[guild cargo unavailable equipment rarity grade]", "[/guild cargo unavailable equipment rarity grade]")
	if e != nil {
		return nil, e
	}
	for _, x := range blocked {
		n, e := guildInt(x)
		if e != nil || n < 0 || n > 1 {
			return nil, fmt.Errorf("invalid guild cargo rarity rule")
		}
		r.CargoBlockedRarity = append(r.CargoBlockedRarity, n == 1)
	}
	stack, e := a.Tokens("list/stackable.lst")
	if e != nil {
		return nil, e
	}
	paths, e := IndexedPaths(stack)
	if e != nil {
		return nil, e
	}
	needed := map[uint32]bool{GuildCoinID: true, r.WeeklyRewardID: true}
	for _, v := range r.Contents {
		if v.Kind == 10 && v.Item > 0 {
			needed[uint32(v.Item)] = true
		}
	}
	for _, b := range r.Benefits {
		if b.Type == "crafting item" && len(b.Params) >= 2 && b.Params[0] > 0 {
			needed[uint32(b.Params[0])] = true
		}
	}
	r.DeferredRewards = map[uint32]string{}
	for id := range needed {
		path := paths[id]
		if path == "" {
			return nil, fmt.Errorf("guild reward %d not in PVF", id)
		}
		source, e := ReadScript(a, path)
		if e != nil {
			return nil, e
		}
		item, e := ProjectBoxItem(id, source, true)
		if e != nil {
			if strings.Contains(e.Error(), "reward expiry") {
				r.DeferredRewards[id] = e.Error()
			} else {
				return nil, fmt.Errorf("guild reward %d: %w", id, e)
			}
		}
		r.RewardItems[id] = item
	}
	// A missing/mismatched optional effect cannot disable unrelated guild
	// functionality. Only the exact grammar below enables the 1281 run path.
	if buff, e := guildTrainerMatchBuff567(a); e == nil {
		r.TrainerMatchBuff = buff
	}
	return r, nil
}

func (r *GuildProgressRules) ContractCost(level, days int) (int, error) {
	if r == nil || level < 1 || days < 1 || days > r.ContractLimitDays {
		return 0, fmt.Errorf("invalid guild contract")
	}
	if cost := r.ContractCosts[[2]int{level, days}]; cost > 0 {
		return cost, nil
	}
	if perDay := r.ContractCosts[[2]int{level, 1}]; perDay > 0 {
		return perDay * days, nil
	}
	return 0, fmt.Errorf("missing guild contract cost")
}

// Source-backed settlement grants from the old actual CN implementation.
// Only an authoritative completed run may use these values.
type GuildGrant struct {
	Contrib, Exp, Funds, Crystal, Mileage int
	Coins                                 uint32
}

func (r *GuildProgressRules) GrantForClear(kind string) (GuildGrant, error) {
	switch kind {
	case "raid":
		return GuildGrant{250, 50000, 35000, 10, 100, 200}, nil
	case "legion":
		return GuildGrant{150, 25000, 20000, 5, 50, 120}, nil
	case "conquest", "special":
		return GuildGrant{100, 15000, 12000, 3, 30, 80}, nil
	case "abyss", "odyssey", "weiyang":
		return GuildGrant{50, 6000, 6000, 2, 20, 40}, nil
	case "festival-minigame":
		return GuildGrant{20, 1500, 2000, 1, 10, 30}, nil
	case "ordinary":
		return GuildGrant{max(30, r.ProperContribution*3), 3000, 3000, 1, 10, 25}, nil
	}
	return GuildGrant{}, fmt.Errorf("unsupported guild clear kind")
}
