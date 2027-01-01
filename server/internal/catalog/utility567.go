package catalog

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"dnflocal/internal/pvf"
)

const KnightShieldsPath567 = "etc/character/knight/shieldwindownewdata.etc"
const SkyExplorationPath567 = "contents/system/skyofthousandseasexploration/skyofthousandseasexploration.ctp"

type KnightShieldRule567 struct {
	Item          uint32
	Growth, Level byte
	Quest         uint32
}

func (r KnightShieldRule567) Allows(job, growth, level byte, complete func(uint32) bool) bool {
	if r.Item == 0 || job != 12 || (r.Growth != 0 && r.Growth != growth) {
		return false
	}
	if r.Quest != 0 {
		return complete != nil && complete(r.Quest)
	}
	return r.Level != 0 && level >= r.Level
}

// Parse only the current new-data warehouse, not obsolete legacy display data.
// The enclosing tabs contain unrelated display tokens and are not unlock rules.
func ParseKnightShields567(tokens []pvf.Token) (map[uint32]KnightShieldRule567, error) {
	out := map[uint32]KnightShieldRule567{}
	for i := 0; i < len(tokens); i++ {
		if tokens[i].Text != "[shield]" || tokens[i].Type != 3 {
			continue
		}
		fields := map[string]pvf.Token{}
		closed := false
		for i++; i < len(tokens); i++ {
			t := tokens[i]
			if t.Type != 3 {
				continue
			}
			if t.Text == "[/shield]" {
				closed = true
				break
			}
			if t.Text == "[shield]" {
				return nil, fmt.Errorf("nested knight shield")
			}
			switch t.Text {
			case "[item index]", "[grow type]", "[get condition]", "[get shield level]", "[clear quest index]":
				if _, ok := fields[t.Text]; ok || i+1 >= len(tokens) || tokens[i+1].Type == 3 {
					return nil, fmt.Errorf("invalid knight shield field %s", t.Text)
				}
				fields[t.Text] = tokens[i+1]
			}
		}
		if !closed {
			return nil, fmt.Errorf("unclosed knight shield")
		}
		// The source contains one explicit empty placeholder within the warehouse.
		if len(fields) == 0 {
			continue
		}
		n := fields["[item index]"]
		g, hasGrowth := fields["[grow type]"]
		c := fields["[get condition]"]
		l, hasLevel := fields["[get shield level]"]
		q, hasQuest := fields["[clear quest index]"]
		if n.Type != 0 || n.Value <= 0 || !hasGrowth || g.Type != 0 || g.Value < 0 || g.Value > 4 || c.Type != 6 {
			return nil, fmt.Errorf("invalid knight shield identity")
		}
		rule := KnightShieldRule567{Item: uint32(n.Value), Growth: byte(g.Value)}
		switch c.Text {
		case "level":
			if !hasLevel || hasQuest || l.Type != 0 || l.Value < 1 || l.Value > 255 {
				return nil, fmt.Errorf("invalid knight shield level")
			}
			rule.Level = byte(l.Value)
		case "quest":
			if !hasQuest || hasLevel || q.Type != 0 || q.Value <= 0 {
				return nil, fmt.Errorf("invalid knight shield quest")
			}
			rule.Quest = uint32(q.Value)
		default:
			return nil, fmt.Errorf("unknown knight shield condition %s", c.Text)
		}
		if _, ok := out[rule.Item]; ok {
			return nil, fmt.Errorf("duplicate knight shield %d", rule.Item)
		}
		out[rule.Item] = rule
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("missing knight shield rules")
	}
	return out, nil
}

type SkyCost567 struct{ Item, Count uint32 }
type SkyRoute567 struct {
	Index            byte
	Seconds          uint32
	Material, Ticket SkyCost567
	WeeklyFree       byte
	RewardBooster    uint32
}
type SkyExploration567 struct {
	Source        string
	Fame          uint32
	Accelerate    SkyCost567
	ReduceSeconds uint32
	Routes        map[byte]SkyRoute567
}

func LoadSkyExploration567(a *pvf.Archive) (SkyExploration567, error) {
	t, e := a.CachedCompiledTable(SkyExplorationPath567)
	if e != nil {
		return SkyExploration567{}, e
	}
	return ParseSkyExploration567(t)
}

// Read the actual CTP, with a strict parent-child relationship. The reward
// booster is only a source reference: it must be resolved by a separate,
// atomic, server-owned delivery path before a paid route is ever enabled.
func ParseSkyExploration567(t pvf.CompiledTable) (SkyExploration567, error) {
	o := SkyExploration567{Source: t.SHA256, Routes: map[byte]SkyRoute567{}}
	get := func(parent int, name string) ([]pvf.CompiledCell, error) {
		var cells []pvf.CompiledCell
		found := false
		for _, r := range t.Records {
			if r.Parent == parent && r.Name == name {
				if found {
					return nil, fmt.Errorf("duplicate %s", name)
				}
				found = true
				cells = r.Cells
			}
		}
		if !found {
			return nil, fmt.Errorf("missing %s", name)
		}
		return cells, nil
	}
	number := func(c pvf.CompiledCell) (uint32, error) {
		if (c.Type != 4 && c.Type != 5) || c.Number < 0 || c.Number > math.MaxUint32 || math.Trunc(c.Number) != c.Number {
			return 0, fmt.Errorf("invalid sky number")
		}
		return uint32(c.Number), nil
	}
	one := func(p int, name string) (uint32, error) {
		c, e := get(p, name)
		if e != nil || len(c) != 1 {
			return 0, fmt.Errorf("invalid sky field %s", name)
		}
		return number(c[0])
	}
	pair := func(p int, name string) (SkyCost567, error) {
		c, e := get(p, name)
		if e != nil || len(c) != 2 {
			return SkyCost567{}, fmt.Errorf("invalid sky cost %s", name)
		}
		a, e := number(c[0])
		if e != nil {
			return SkyCost567{}, e
		}
		b, e := number(c[1])
		if e != nil || a == 0 || b == 0 {
			return SkyCost567{}, fmt.Errorf("empty sky cost %s", name)
		}
		return SkyCost567{a, b}, nil
	}
	duration := func(p int, name string) (uint32, error) {
		c, e := get(p, name)
		if e != nil || len(c) != 1 || c[0].Type != 1 {
			return 0, fmt.Errorf("invalid sky duration %s", name)
		}
		parts := strings.Split(c[0].Text, ":")
		if len(parts) != 3 {
			return 0, fmt.Errorf("invalid time")
		}
		var a [3]uint64
		for i, v := range parts {
			a[i], e = strconv.ParseUint(v, 10, 32)
			if e != nil {
				return 0, e
			}
		}
		if a[1] >= 60 || a[2] >= 60 || a[0] > 24*30 {
			return 0, fmt.Errorf("invalid time bounds")
		}
		seconds := a[0]*3600 + a[1]*60 + a[2]
		if seconds == 0 {
			return 0, fmt.Errorf("zero duration")
		}
		return uint32(seconds), nil
	}
	var e error
	o.Fame, e = one(-1, "[required fame value]")
	if e != nil || o.Fame == 0 {
		return SkyExploration567{}, fmt.Errorf("invalid sky fame")
	}
	accel := false
	for _, r := range t.Records {
		if r.Parent != -1 {
			continue
		}
		switch r.Name {
		case "[time acceleration]":
			if accel {
				return SkyExploration567{}, fmt.Errorf("duplicate accelerator")
			}
			accel = true
			o.Accelerate, e = pair(r.Index, "[need material]")
			if e != nil {
				return SkyExploration567{}, e
			}
			o.ReduceSeconds, e = duration(r.Index, "[reduce time]")
			if e != nil {
				return SkyExploration567{}, e
			}
		case "[exploration info]":
			j, e := one(r.Index, "[index]")
			if e != nil || j >= 5 {
				return SkyExploration567{}, fmt.Errorf("invalid route index")
			}
			k := byte(j)
			if _, ok := o.Routes[k]; ok {
				return SkyExploration567{}, fmt.Errorf("duplicate route index")
			}
			route := SkyRoute567{Index: k}
			route.Seconds, e = duration(r.Index, "[duration]")
			if e != nil {
				return SkyExploration567{}, e
			}
			route.Material, e = pair(r.Index, "[need material]")
			if e != nil {
				return SkyExploration567{}, e
			}
			route.Ticket, e = pair(r.Index, "[ticket]")
			if e != nil {
				return SkyExploration567{}, e
			}
			f, e := one(r.Index, "[weekly free count]")
			if e != nil || f > 255 {
				return SkyExploration567{}, fmt.Errorf("invalid weekly free count")
			}
			route.WeeklyFree = byte(f)
			route.RewardBooster, e = one(r.Index, "[reward item index]")
			if e != nil || route.RewardBooster == 0 {
				return SkyExploration567{}, fmt.Errorf("invalid reward")
			}
			o.Routes[k] = route
		}
	}
	if !accel || len(o.Routes) == 0 {
		return SkyExploration567{}, fmt.Errorf("missing sky source rules")
	}
	return o, nil
}

func (o SkyExploration567) Remaining(route byte, start, now int64, accelerations uint32) (uint32, error) {
	r, ok := o.Routes[route]
	if !ok || start <= 0 || now < start || o.ReduceSeconds == 0 {
		return 0, fmt.Errorf("invalid exploration state")
	}
	elapsed := uint64(now-start) + uint64(accelerations)*uint64(o.ReduceSeconds)
	if elapsed >= uint64(r.Seconds) {
		return 0, nil
	}
	return r.Seconds - uint32(elapsed), nil
}
