package catalog

import (
	"fmt"
	"slices"
	"time"

	"dnflocal/internal/pvf"
)

type LegionSolo struct {
	Name                           string
	Content                        uint16
	Town, Area                     uint32
	Level, Fame, Reward, Quantity  uint32
	RewardKind                     string
	RewardStackLimit               uint32
	EntryLimit, WaitX, WaitY       uint16
	RetryLimit                     int32 // per encounter, -1 for unlimited retries
	CampArea                       uint32
	CampX, CampY                   uint16
	SelectionSeconds, MovieSeconds int
	DisconnectSeconds              int
	Fatigue                        uint16
	Limit                          int
	Weekly                         [][]byte
	Epoch                          time.Time
	Maps                           []Dungeon
	Timeouts                       []uint32
	KeepMasks                      []byte
	RelicSource                    [7]uint32
	Missions                       []LegionMission
	Difficulty                     byte
	HPMultiples                    []byte
	OperationAwards                []RaidReward
	modes                          [3]legionMode
	life                           []legionStageLife
}

// Only Venus and Apocalypse choose a difficulty for the whole run.
// The earlier legions choose an operation card for each encounter.
type legionMode struct {
	fame, reward, quantity uint32
	soloCoins              int
	kind                   string
	stackLimit             uint32
	extra                  []uint32
	basic                  []RaidReward
	pool                   []RaidReward
}

func (l LegionSolo) WithDifficulty(d byte) (LegionSolo, bool) {
	if d >= byte(len(l.modes)) || l.modes[d].fame == 0 {
		return l, d == 0 && l.Difficulty == 0
	}
	mode := l.modes[d]
	l.Difficulty, l.Fame = d, mode.fame
	l.Reward, l.Quantity = mode.reward, mode.quantity
	l.RewardKind, l.RewardStackLimit = mode.kind, mode.stackLimit
	return l, true
}

type LegionMission struct {
	ID, Pool, Fixed, Value, Max, Step int16
	kind                              int32
	rewards                           []RaidReward
	coins                             map[int]int
	Weight                            int
}

func (l LegionSolo) Order(now time.Time) []byte {
	if len(l.Weekly) > 0 && !now.Before(l.Epoch) {
		return append([]byte(nil), l.Weekly[int(now.Sub(l.Epoch)/(7*24*time.Hour))%len(l.Weekly)]...)
	}
	order := make([]byte, len(l.Maps))
	for i := range order {
		order[i] = byte(i)
	}
	return order
}

var legionSources = []struct{ name, operation string }{
	{"Ispins", "2022/stolenlandispins/etc/stolenlandispins.etc"},
	{"Dimension Cloister", "2022/dimensioncloister/etc/myresdimensioncloister.etc"},
	{"DuskyIsland", "2023/duskyisland/etc/duskyisland.etc"},
	{"ForestOfAwakeningNormal", "2024/forestofawakening/etc/forestofawakeningnormal.etc"},
	{"ForestOfAwakeningHard", "2024/forestofawakening/etc/forestofawakeninghard.etc"},
	{"Venus Legion", ""}, {"Apocalypse", ""},
}

func ImportLegionSolo(a *pvf.Archive) (map[uint16]LegionSolo, error) {
	out := map[uint16]LegionSolo{}
	idx, err := loadRaidStartIndex(a)
	if err != nil {
		return nil, err
	}
	s, err := ResolveScript(a, "contents/system/legionsystem/legionsystem.cos")
	if err != nil {
		return nil, err
	}
	groups, err := textBlocks(s.Cells, "legion data set")
	if err != nil {
		return nil, err
	}
	stackables, err := ordinaryIndexedPaths(a, "list/stackable.lst")
	if err != nil {
		return nil, err
	}
	var warnings []string
	for _, block := range groups {
		name := section(block, "[contents]")
		if len(name) != 1 {
			continue
		}
		for j, src := range legionSources {
			if src.name != name[0].Text {
				continue
			}
			l, err := idx.legionSolo(uint16(j+101), src.name, src.operation, block, stackables)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("%s: %v", src.name, err))
				continue
			}
			out[l.Content] = l
		}
	}
	if len(out) != len(legionSources) {
		return out, fmt.Errorf("loaded %d legion routes: %v", len(out), warnings)
	}
	return out, nil
}

func (idx raidStartIndex) legionSolo(content uint16, name, operation string, block []pvf.Token, stackables map[uint32]string) (LegionSolo, error) {
	l := LegionSolo{Name: name, Content: content}
	room := section(block, "[waiting area info]")
	camp := section(block, "[recruiting area info]")
	level := section(block, "[limit level]")
	fatigue := section(block, "[need fatigue]")
	limit := section(block, "[phase reward count]")
	entries := section(block, "[weekly enter count]")
	retries := section(block, "[dungeon retry count]")
	if len(retries) != 1 || retries[0].Type != 0 || retries[0].Value < -1 || retries[0].Value > 65535 {
		return l, fmt.Errorf("invalid legion retry limit")
	}
	l.RetryLimit = retries[0].Value
	if wait := section(block, "[disconn member wait time]"); len(wait) != 0 {
		if len(wait) != 1 || wait[0].Type != 0 || wait[0].Value < 0 {
			return l, fmt.Errorf("invalid legion disconnect window")
		}
		l.DisconnectSeconds = int(wait[0].Value)
	}
	if len(camp) != 4 || len(entries) != 1 || entries[0].Value < 1 || entries[0].Value > 65535 {
		return l, fmt.Errorf("invalid legion recruitment")
	}
	if len(room) != 4 || len(level) != 1 || len(fatigue) != 1 || len(limit) != 1 || limit[0].Value < 1 || fatigue[0].Value < 0 {
		return l, fmt.Errorf("invalid legion entry")
	}
	l.Town, l.Area, l.Level, l.Fatigue, l.Limit = uint32(room[0].Value), uint32(room[1].Value), uint32(level[0].Value), uint16(fatigue[0].Value), int(limit[0].Value)
	if uint32(camp[0].Value) != l.Town {
		return l, fmt.Errorf("legion rooms are in different towns")
	}
	l.CampArea, l.CampX, l.CampY = uint32(camp[1].Value), uint16(camp[2].Value), uint16(camp[3].Value)
	l.WaitX, l.WaitY, l.EntryLimit = uint16(room[2].Value), uint16(room[3].Value), uint16(entries[0].Value)
	if movie := section(block, "[movie time]"); len(movie) == 1 {
		l.MovieSeconds = int(movie[0].Value)
	}
	if err := l.readModes(idx.archive, block, stackables); err != nil {
		return l, err
	}
	l, _ = l.WithDifficulty(0)
	if content == 106 {
		venus, e := ResolveScript(idx.archive, "contents/2025/venus/etc/venus.cos")
		if e != nil {
			return l, e
		}
		if err := l.readVenusOperations(venus.Cells); err != nil {
			return l, err
		}
		relics, e := textBlocks(venus.Cells, "relic data set")
		if e != nil {
			return l, e
		}
		for _, row := range relics {
			id, source := section(row, "[id]"), section(row, "[monster index]")
			if len(id) != 1 || id[0].Value < 0 || id[0].Value >= 7 || len(source) != 1 || source[0].Value <= 0 {
				return l, fmt.Errorf("invalid Venus relic source")
			}
			l.RelicSource[id[0].Value] = uint32(source[0].Value)
		}
	}
	var op Script
	if operation != "" {
		var err error
		op, err = ResolveScript(idx.archive, "contents/"+operation)
		if err != nil {
			return l, err
		}
	}
	selection := section(block, "[operation select limit time]")
	if len(selection) == 0 {
		selection = section(op.Cells, "[operation select limit time]")
	}
	if len(selection) == 1 {
		l.SelectionSeconds = int(selection[0].Value)
	}
	if content != 105 && l.SelectionSeconds <= 0 {
		return l, fmt.Errorf("invalid legion selection time")
	}
	rows := section(block, "[dungeon info data]")
	if len(rows) == 0 {
		rows = section(op.Cells, "[dungeon info data]")
	}
	if len(rows) == 0 || len(rows)%6 != 0 {
		return l, fmt.Errorf("missing stages")
	}
	if content <= 104 {
		var err error
		l.Missions, err = legionMissions(op.Cells, content, len(rows)/6)
		if err != nil {
			return l, err
		}
	}
	for ; len(rows) > 0; rows = rows[6:] {
		id, mon := uint32(rows[1].Value), uint32(rows[2].Value)
		// The Apocalypse navigation room leaves the COS monster column at
		// zero. Its dungeon script names the boss in the clear condition.
		if mon == 0 {
			dgn, e := ResolveScript(idx.archive, idx.dungeons[id])
			if e != nil {
				return l, e
			}
			boss := section(dgn.Cells, "[hunt boss]")
			if len(boss) != 2 || boss[0].Value <= 0 || boss[1].Value != 1 {
				return l, fmt.Errorf("missing legion boss %d", id)
			}
			mon = uint32(boss[0].Value)
		}
		d, err := idx.soloEncounter(id, "", nil, mon, l.Level, l.Fame)
		if err != nil {
			return l, err
		}
		if content == 106 && id == 100003921 {
			if err := idx.venusOpening(&d, mon, l.RelicSource); err != nil {
				return l, err
			}
		} else if rows := section(d.Rooms[0].Source.Cells, "[monster]"); len(rows) < 8 || rows[0].Type != 0 || uint32(rows[0].Value) != mon {
			return l, fmt.Errorf("legion %d has no static spawn row for %d in %d", content, mon, id)
		}
		life, err := readLegionStageLife(content, mon, d.Source.Cells)
		if err != nil {
			return l, fmt.Errorf("legion dungeon %d: %w", id, err)
		}
		l.life = append(l.life, life)
		l.Maps = append(l.Maps, d)
		var seconds uint32
		if timeout := section(d.Source.Cells, "[dungeon timeout]"); len(timeout) == 2 && timeout[0].Value > 0 {
			seconds = uint32(timeout[0].Value)
		}
		l.Timeouts = append(l.Timeouts, seconds)
		l.KeepMasks = append(l.KeepMasks, legionKeepMask(content, d.Source.Cells))
	}
	// Actual 56.7.15 Apocalypse CTP has these phase clocks in every
	// operation (index 1,2,3,5), rather than a DGN dungeon-timeout entry.
	// Verified raw SHA256 927ec9b0266ddc2818671f85ef4270917b7d4b43149051a2b65bfcf62dd0dbdd.
	if content == 107 && idx.archive.Snapshot().Checksum == "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7" {
		ids := []uint32{100005112, 100004995, 100005057, 100004918, 100005111, 100004994}
		if len(l.Maps) != len(ids) {
			return l, fmt.Errorf("unexpected Apocalypse CTP phase count")
		}
		for i, id := range ids {
			if l.Maps[i].ID != id {
				return l, fmt.Errorf("unexpected Apocalypse phase map %d", i)
			}
		}
		l.Timeouts = []uint32{90, 300, 300, 300, 600, 600}
	}
	last := section(block, "[last phase]")
	if len(last) != 1 || last[0].Value < 0 {
		return l, fmt.Errorf("missing last phase")
	}
	n := int(last[0].Value) + 1
	if content <= 103 {
		// In the first three legions each stage has its own basic reward
		// allowance. The solo server commits them together on final clear.
		if n > len(l.Maps) || uint64(l.Quantity)*uint64(n) > 100 {
			return l, fmt.Errorf("invalid number of legion basic awards")
		}
		l.modes[0].quantity *= uint32(n)
		l.Quantity = l.modes[0].quantity
	}
	if week := section(op.Cells, "[weekly dungeon info]"); len(week) > 0 {
		base := section(op.Cells, "[week base time]")
		if len(base) != 1 || len(week)%n != 0 {
			return l, fmt.Errorf("bad weekly route")
		}
		var err error
		l.Epoch, err = time.ParseInLocation("2006-01-02 15:04:05", base[0].Text, time.FixedZone("CN", 8*3600))
		if err != nil {
			return l, err
		}
		for ; len(week) > 0; week = week[n:] {
			var row []byte
			for _, w := range week[:n] {
				if w.Value < 0 || int(w.Value) >= len(l.Maps) {
					return l, fmt.Errorf("invalid weekly index")
				}
				row = append(row, byte(w.Value))
			}
			l.Weekly = append(l.Weekly, row)
		}
	} else if n != len(l.Maps) {
		return l, fmt.Errorf("unexpected phase count %d / %d", n, len(l.Maps))
	}
	return l, nil
}

func legionKeepMask(content uint16, cells []pvf.Token) byte {
	if content == 104 || content == 105 {
		return 5
	}
	if content < 106 || !hasSection(cells, "[direct move keep state]") {
		return 0
	}
	mask := byte(1)
	for key, flag := range map[string]byte{
		"[keep character death]": 2, "[keep hp mp]": 8, "[keep skill cooltime]": 16,
		"[keep skill use count]": 32, "[reset item escape use count]": 64,
	} {
		if v := section(cells, key); len(v) == 1 && v[0].Value == 1 {
			mask |= flag
		}
	}
	if v := section(cells, "[keep buff and summons]"); len(v) == 1 {
		switch v[0].Value {
		case 1:
			mask |= 4
		case 2:
			mask |= 128
		}
	}
	return mask
}

// The normal operation table selects the cards for a one-member team too.
// The range rows in this CN build are marked "party" even for that team.
// Dusky has extra rows for other modes, so scanning all data sets directly
// would mix out-of-mode effects into the normal draw.
func legionMissions(cells []pvf.Token, content uint16, stages int) ([]LegionMission, error) {
	ops, err := textBlocks(cells, "operation")
	if err != nil {
		return nil, err
	}
	allowed := map[int32]bool{}
	for _, op := range ops {
		if mode := section(op, "[type]"); len(mode) == 1 && mode[0].Text == "normal" {
			for _, id := range section(op, "[index]") {
				allowed[id.Value] = true
			}
		}
	}
	data, err := textBlocks(cells, "operation data set")
	if err != nil {
		return nil, err
	}
	var out []LegionMission
	for _, m := range data {
		id, pool, weight := section(m, "[index]"), section(m, "[select pool]"), section(m, "[probability]")
		if len(id) != 1 || !allowed[id[0].Value] || len(pool) != 1 || len(weight) != 1 || weight[0].Value <= 0 {
			continue
		}
		card := LegionMission{ID: int16(id[0].Value), Pool: int16(pool[0].Value), Weight: int(weight[0].Value)}
		kind := section(m, "[type]")
		if len(kind) != 1 {
			return nil, fmt.Errorf("invalid legion operation type %d", card.ID)
		}
		card.kind = kind[0].Value
		card.coins, err = legionCoinRules(content, stages, section(m, "[allow coin]"))
		if err != nil {
			return nil, fmt.Errorf("legion operation %d: %w", card.ID, err)
		}
		for v := section(m, "[reward data]"); len(v) >= 6; v = v[6:] {
			if v[0].Text != "normal" {
				continue
			}
			if v[1].Value <= 0 || v[2].Value != 1 || v[3].Value <= 0 {
				return nil, fmt.Errorf("invalid legion operation reward %d", card.ID)
			}
			card.rewards = append(card.rewards, RaidReward{Recipe: uint32(v[1].Value), Weight: uint32(v[3].Value)})
		}
		if fixed := section(m, "[type fixed value]"); len(fixed) == 1 {
			card.Fixed = int16(fixed[0].Value)
		}
		for v := section(m, "[random range value]"); len(v) >= 5; v = v[5:] {
			if v[1].Text != "normal" {
				continue
			}
			if v[2].Value < -32768 || v[3].Value > 32767 || v[3].Value < v[2].Value || v[4].Value < 0 || v[4].Value > 32767 {
				return nil, fmt.Errorf("invalid legion operation range %d", card.ID)
			}
			card.Value, card.Max, card.Step = int16(v[2].Value), int16(v[3].Value), int16(v[4].Value)
			out = append(out, card)
			break
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("missing normal legion operations")
	}
	return out, nil
}

// The first Venus map only has event positions. The three relic actors
// use the dynamic spawn format (level 1), including two non-target bosses.
func (idx raidStartIndex) venusOpening(d *Dungeon, boss uint32, relics [7]uint32) error {
	hunt := section(d.Source.Cells, "[hunt boss]")
	if len(d.Rooms) != 1 || d.Rooms[0].ID != 100011986 || boss != 109016982 ||
		len(hunt) != 2 || uint32(hunt[0].Value) != boss || hunt[1].Value != 1 {
		return fmt.Errorf("unrecognized Venus opening target %d", boss)
	}
	room := &d.Rooms[0]
	if len(section(room.Source.Cells, "[monster]")) != 0 || len(section(room.Source.Cells, "[event monster position]")) == 0 {
		return fmt.Errorf("unexpected Venus spawn layout in map %d", room.ID)
	}
	var actors []Monster
	for i, code := range [...]uint32{109016980, 109016981, 109016982} {
		if !slices.Contains(relics[:], code) {
			return fmt.Errorf("missing Venus relic monster %d", code)
		}
		if err := idx.monster(code); err != nil {
			return err
		}
		actors = append(actors, Monster{Template: code, Row: uint32(i), Level: 1, Rank: 3, Team: 100})
	}
	// This maze names (0,0) in N28 even though the scripted fight
	// takes place at (1,0). Death validation uses the installed room.
	xy := section(d.Source.Cells, "[boss map]")
	if len(xy) != 2 || xy[0].Value != 0 || xy[1].Value != 0 || d.Start != [2]byte{1, 0} {
		return fmt.Errorf("unexpected Venus maze")
	}
	d.Boss = [2]byte{0, 0}
	room.DynamicBoss, room.Monsters = boss, actors
	return nil
}
