package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// The shipped 56.7 PVF defines ID 1281 as a dynamic effect driven by the
// trainer selection. It applies to all dungeon types for one match and
// overlaps at most once; do not synthesize additive actor stats.
func guildTrainerMatchBuff567(a *pvf.Archive) (uint32, error) {
	c, e := a.Tokens("etc/variousbufflist.etc")
	if e != nil {
		return 0, e
	}
	var b []pvf.Token
	for i, x := range c {
		if x.Type != 3 || x.Text != "[index]" || i+1 >= len(c) || c[i+1].Type != 0 || c[i+1].Value != 1281 {
			continue
		}
		if b != nil {
			return 0, fmt.Errorf("duplicate trainer buff")
		}
		for j := i + 2; j < len(c); j++ {
			if c[j].Type == 3 && c[j].Text == "[/index]" {
				b = c[i+2 : j]
				break
			}
		}
	}
	if b == nil {
		return 0, fmt.Errorf("trainer buff missing")
	}
	text := func(c []pvf.Token, tag, want string) bool {
		v := section(c, tag)
		return len(v) == 1 && v[0].Type == 6 && v[0].Text == want
	}
	ints := func(c []pvf.Token, tag string, want ...int32) bool {
		v := section(c, tag)
		if len(v) != len(want) {
			return false
		}
		for i, n := range want {
			if v[i].Type != 0 || v[i].Value != n {
				return false
			}
		}
		return true
	}
	effect, e := textSingleBlock(b, "effect")
	if e != nil {
		return 0, e
	}
	apply, e := textSingleBlock(b, "apply type")
	if e != nil {
		return 0, e
	}
	if !text(b, "[system group]", "guild reform training") || !text(effect, "[name]", "guild_npc_trainer_buff") || !ints(effect, "[param]", 0) || !text(apply, "[type]", "dungeon_one_match") || !ints(apply, "[param]", 1, 0) || !ints(b, "[overlap]", 1) || !ints(b, "[overlap max]", 1) || !text(b, "[apply dungeon type]", "all") {
		return 0, fmt.Errorf("unverified trainer match effect")
	}
	return 1281, nil
}
