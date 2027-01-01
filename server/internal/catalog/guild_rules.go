package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"time"
)

type GuildRules struct {
	LevelExp                       [5][10]uint32
	FoundingGold, WeeklyContribAim uint32
	WeeklyResetDay                 time.Weekday
}

// ImportGuildRules reads all required values from current scripts rather than
// assuming the previous build's founding fee or weekly thresholds.
func ImportGuildRules(a *pvf.Archive) (GuildRules, error) {
	if a == nil {
		return GuildRules{}, fmt.Errorf("guild script source absent")
	}
	guild, e := a.Tokens("etc/guild.etc")
	if e != nil {
		return GuildRules{}, e
	}
	reform, e := a.Tokens("etc/guildreform.etc")
	if e != nil {
		return GuildRules{}, e
	}
	return guildRulesFromTokens(guild, reform)
}
func guildRulesFromTokens(guild, reform []pvf.Token) (GuildRules, error) {
	value := func(c []pvf.Token, tag string) (int32, error) {
		var found bool
		var n int32
		for i, v := range c {
			if v.Type != 3 || v.Text != tag {
				continue
			}
			if found || i+1 >= len(c) || c[i+1].Type != 0 && c[i+1].Type != 1 {
				return 0, fmt.Errorf("invalid duplicate or noninteger guild tag %s", tag)
			}
			found = true
			n = c[i+1].Value
		}
		if !found {
			return 0, fmt.Errorf("missing guild tag %s", tag)
		}
		return n, nil
	}
	cost, e := value(guild, "[guild create cost]")
	if e != nil || cost <= 0 {
		return GuildRules{}, fmt.Errorf("invalid guild creation cost: %v", e)
	}
	aim, e := value(guild, "[aim]")
	if e != nil || aim <= 0 {
		return GuildRules{}, fmt.Errorf("invalid guild contribution aim: %v", e)
	}
	day, e := value(reform, "[reset weekly day of week]")
	if e != nil || day < 0 || day > 6 {
		return GuildRules{}, fmt.Errorf("invalid guild weekly day: %v", e)
	}
	levels, e := guildLevelThresholds(reform)
	if e != nil {
		return GuildRules{}, e
	}
	return GuildRules{FoundingGold: uint32(cost), WeeklyContribAim: uint32(aim), WeeklyResetDay: time.Weekday(day), LevelExp: levels}, nil
}

func guildLevelThresholds(c []pvf.Token) ([5][10]uint32, error) {
	var out [5][10]uint32
	grades := map[string]int{"low class": 0, "mid class": 1, "high class": 2, "guardian": 3, "conqueror": 4}
	sectionStart, done := false, false
	for i := 0; i < len(c); i++ {
		t := c[i]
		if !sectionStart {
			if t.Type == 3 && t.Text == "[guild level exp]" {
				sectionStart = true
			}
			continue
		}
		if t.Type == 3 && t.Text == "[/guild level exp]" {
			done = true
			break
		}
		grade, ok := grades[t.Text]
		if !ok || t.Type != 6 || i+2 >= len(c) {
			return out, fmt.Errorf("invalid guild level EXP row")
		}
		lv, n := c[i+1].Value, c[i+2].Value
		if (c[i+1].Type != 0 && c[i+1].Type != 1) || (c[i+2].Type != 0 && c[i+2].Type != 1) || lv < 1 || lv > 10 || n <= 0 || out[grade][lv-1] != 0 {
			return out, fmt.Errorf("invalid guild level threshold")
		}
		out[grade][lv-1] = uint32(n)
		i += 2
	}
	if !done {
		return out, fmt.Errorf("missing guild level thresholds")
	}
	for _, grade := range out {
		var last uint32
		for _, n := range grade {
			if n <= last {
				return out, fmt.Errorf("missing or nonmonotonic guild level threshold")
			}
			last = n
		}
	}
	return out, nil
}
func (r GuildRules) GuildLevel(stone int, exp int64) (int, error) {
	if stone < 1 || stone > 5 || exp < 0 || r.LevelExp[stone-1][9] == 0 {
		return 0, fmt.Errorf("guild grade/experience unsupported")
	}
	for i, threshold := range r.LevelExp[stone-1] {
		if exp < int64(threshold) {
			return i + 1, nil
		}
	}
	return 10, nil
}
