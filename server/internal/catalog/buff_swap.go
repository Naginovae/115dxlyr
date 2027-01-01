package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type BuffBranch struct {
	Job    string
	Growth byte
	Skills map[uint16]bool
}
type buffLockTarget struct {
	job                      string
	growth, awakening, skill int32
}
type buffLock struct {
	targets []buffLockTarget
	types   map[string]bool
}
type BuffSwapCatalog struct {
	Branches []BuffBranch
	locks    []buffLock
}

func ImportBuffSwap(a *pvf.Archive) (*BuffSwapCatalog, error) {
	branches, e := ReadScript(a, "skill/switchingsupportskill.etc")
	if e != nil {
		return nil, e
	}
	locks, e := ReadScript(a, "etc/buffswitchinglocklist.cos")
	if e != nil {
		return nil, e
	}
	return parseBuffSwap(branches.Cells, locks.Cells)
}
func parseBuffSwap(b, l []pvf.Token) (*BuffSwapCatalog, error) {
	out := &BuffSwapCatalog{}
	seen := map[string]bool{}
	tag := func(t pvf.Token, n string) bool { return t.Type == 3 && t.Text == n }
	for i := 0; i < len(b); i++ {
		if !tag(b[i], "[character type]") {
			continue
		}
		if i+4 >= len(b) || b[i+1].Type != 6 || b[i+2].Type != 0 || b[i+2].Value < 0 || b[i+2].Value > 255 || !tag(b[i+3], "[skill]") {
			return nil, fmt.Errorf("invalid buff branch")
		}
		br := BuffBranch{Job: "[" + b[i+1].Text + "]", Growth: byte(b[i+2].Value), Skills: map[uint16]bool{}}
		i += 4
		for i < len(b) && !tag(b[i], "[/skill]") {
			if i+1 >= len(b) || b[i].Type != 0 || b[i+1].Type != 0 || b[i].Value <= 0 || b[i].Value > 65535 {
				return nil, fmt.Errorf("invalid buff skill pair")
			}
			br.Skills[uint16(b[i].Value)] = true
			i += 2
		}
		if i == len(b) || len(br.Skills) == 0 {
			return nil, fmt.Errorf("empty or unclosed buff branch")
		}
		k := fmt.Sprintf("%s:%d", br.Job, br.Growth)
		if seen[k] {
			return nil, fmt.Errorf("duplicate buff branch")
		}
		seen[k] = true
		out.Branches = append(out.Branches, br)
	}
	for i := 0; i < len(l); i++ {
		if !tag(l[i], "[info]") {
			continue
		}
		start := i + 1
		j := start
		for j < len(l) && !tag(l[j], "[/info]") {
			j++
		}
		if j == len(l) {
			return nil, fmt.Errorf("unclosed buff lock")
		}
		block := Script{Cells: l[start:j]}
		i = j
		t, types := SectionTokens(block, "[target]"), SectionTokens(block, "[lock parts type]")
		if len(t) == 0 || len(t)%4 != 0 || len(types) == 0 {
			return nil, fmt.Errorf("invalid buff lock sections")
		}
		v := buffLock{types: map[string]bool{}}
		for n := 0; n < len(t); n += 4 {
			if t[n].Type != 6 || t[n+1].Type != 0 || t[n+2].Type != 0 || t[n+3].Type != 0 {
				return nil, fmt.Errorf("invalid buff lock target")
			}
			v.targets = append(v.targets, buffLockTarget{t[n].Text, t[n+1].Value, t[n+2].Value, t[n+3].Value})
		}
		for _, x := range types {
			if x.Type != 6 {
				return nil, fmt.Errorf("invalid buff lock equipment")
			}
			v.types[x.Text] = true
		}
		out.locks = append(out.locks, v)
	}
	if len(out.Branches) == 0 || len(out.locks) == 0 {
		return nil, fmt.Errorf("missing buff rules")
	}
	return out, nil
}
func (c *BuffSwapCatalog) Supports(job string, growth byte, skill uint16) bool {
	if c == nil {
		return false
	}
	if skill == 0 {
		return true
	}
	for _, b := range c.Branches {
		if b.Job == job && b.Growth == growth && b.Skills[skill] {
			return true
		}
	}
	return false
}
func (c *BuffSwapCatalog) Locked(job string, growth, awakening byte, skill uint16, kind string) bool {
	if c == nil {
		return true
	}
	for _, l := range c.locks {
		if !l.types[kind] {
			continue
		}
		for _, t := range l.targets {
			if (t.job == "[all]" || t.job == job) && (t.growth == -1 || t.growth == int32(growth)) && (t.awakening == -1 || t.awakening == int32(awakening)) && (t.skill == 0 || t.skill == int32(skill) || skill == 0 && t.skill > 0 && t.skill <= 65535 && c.Supports(job, growth, uint16(t.skill))) {
				return true
			}
		}
	}
	return false
}
