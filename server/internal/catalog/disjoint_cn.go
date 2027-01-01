package catalog

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"strings"

	"dnflocal/internal/pvf"
)

// CNDisjoint keeps the two PVF level groups separate. Each repeated
// candidate in a pool carries one share of the probability.
type CNDisjoint struct {
	cubes                 []int32
	groups                []disjointGroup
	noSoul                map[uint32]bool
	fixed, fusion, events map[uint32][]DisjointReward
	journal               map[uint32][]int32
	recycled              map[string][]DisjointReward
	excluded              map[uint32]bool
	primerPieces          *PrimerPieces567
}

type disjointPool struct {
	ids          []int32
	a, b, chance float64
}

type disjointGroup struct {
	min, max                 int64
	divisor                  float64
	scale                    []float64
	extra, souls, bound, sub []disjointPool
}

func parseDisjointPools(cells []pvf.Token, tag, constants string, rarities int) ([]disjointPool, error) {
	ids, err := textBlockInts(section(cells, tag))
	if err != nil {
		return nil, err
	}
	coeff := section(cells, constants)
	out := make([]disjointPool, rarities)
	for i := range out {
		if len(ids) == 0 || ids[0] < 0 || int(ids[0]) >= len(ids) || len(coeff) == 0 {
			return nil, fmt.Errorf("truncated %s rarity %d", tag, i)
		}
		n := int(ids[0])
		if n == 0 {
			ids, coeff = ids[1:], coeff[1:]
			continue
		}
		if len(coeff) < 3 {
			return nil, fmt.Errorf("missing coefficients for %s", tag)
		}
		p := &out[i]
		p.ids = ids[1 : 1+n]
		for _, id := range p.ids {
			if id <= 0 {
				return nil, fmt.Errorf("invalid item in %s", tag)
			}
		}
		for j, dst := range []*float64{&p.a, &p.b, &p.chance} {
			value, ok := tokenNumber(coeff[j])
			if !ok || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
				return nil, fmt.Errorf("invalid coefficient in %s", tag)
			}
			*dst = value
		}
		if p.a <= 0 || tag == "[additional result]" && p.b <= 0 {
			return nil, fmt.Errorf("invalid divisor in %s", tag)
		}
		ids, coeff = ids[1+n:], coeff[3:]
	}
	if len(ids)+len(coeff) != 0 {
		return nil, fmt.Errorf("unmatched rarity rows for %s", tag)
	}
	return out, nil
}

func parseDisjointGroup(cells []pvf.Token) (disjointGroup, error) {
	var g disjointGroup
	if len(cells) < 2 || cells[0].Type != 0 || cells[1].Type != 0 || cells[0].Value >= cells[1].Value {
		return g, fmt.Errorf("invalid disjoint levels")
	}
	g.min, g.max = int64(cells[0].Value), int64(cells[1].Value)
	values := section(cells, "[cube creation const]")
	if len(values) < 2 {
		return g, fmt.Errorf("missing disjoint cube constants")
	}
	for i, v := range values {
		n, ok := tokenNumber(v)
		if !ok || n <= 0 || math.IsInf(n, 0) || math.IsNaN(n) {
			return g, fmt.Errorf("invalid cube constant")
		}
		if i == 0 {
			g.divisor = n
		} else {
			g.scale = append(g.scale, n)
		}
	}
	for _, p := range []struct {
		tag, coeff string
		target     *[]disjointPool
		optional   bool
	}{
		{"[additional result]", "[additional result const]", &g.extra, false},
		{"[additional result expand]", "[additional result expand const]", &g.souls, false},
		{"[additional result expand by ban tradable option]", "[additional result expand const]", &g.bound, true},
		{"[additional result sub expand]", "[additional result sub expand const]", &g.sub, true},
	} {
		if p.optional && section(cells, p.tag) == nil {
			continue
		}
		rows, err := parseDisjointPools(cells, p.tag, p.coeff, len(g.scale))
		if err != nil {
			return g, err
		}
		*p.target = rows
	}
	return g, nil
}

func NewCNDisjoint(a *pvf.Archive) (*CNDisjoint, error) {
	rule, err := ReadScript(a, "etc/disjoint.etc")
	if err != nil {
		return nil, err
	}
	c := &CNDisjoint{noSoul: map[uint32]bool{}, fixed: map[uint32][]DisjointReward{}, fusion: map[uint32][]DisjointReward{}, events: map[uint32][]DisjointReward{}, journal: map[uint32][]int32{}}
	cells := rule.Cells
	cubes, err := textBlocks(cells, "cube index")
	if err != nil {
		return nil, err
	}
	for _, row := range cubes {
		if len(row) > 1 && row[0].Type == 6 && row[0].Text == "[no element]" {
			c.cubes, err = textBlockInts(row[1:])
			if err != nil {
				return nil, err
			}
		}
	}
	groups, err := textBlocks(cells, "group")
	if err != nil || len(groups) == 0 {
		return nil, fmt.Errorf("missing disjoint level groups")
	}
	for _, block := range groups {
		group, err := parseDisjointGroup(block)
		if err != nil {
			return nil, err
		}
		if len(group.scale) > len(c.cubes) {
			return nil, fmt.Errorf("incomplete disjoint cube index")
		}
		c.groups = append(c.groups, group)
	}
	ids, err := textBlockInts(section(cells, "[exclude additional result expand]"))
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		c.noSoul[uint32(id)] = true
	}
	if err = c.primerRefunds(a); err != nil {
		return nil, err
	}
	if err = c.specials(cells); err != nil {
		return nil, err
	}
	// Older script packs lack the primer collection entirely. A present
	// current script is parsed strictly; malformed source is not ignored.
	if _, e := a.Tokens(primerPiecePath567); e == nil {
		c.primerPieces, err = ImportPrimerPieces567(a)
		if err != nil {
			return nil, err
		}
	}
	return c, nil
}

// Recycled primers use group 1 of the journal refund table instead of
// the normal drop pools. An explicit empty row means journal credit only.
func (c *CNDisjoint) primerRefunds(a *pvf.Archive) error {
	data, err := a.CachedRule("armory")
	if err != nil {
		return err
	}
	var rules struct {
		Transform []struct {
			Name   string
			Values []json.RawMessage
		}
	}
	if err = json.Unmarshal(data, &rules); err != nil {
		return err
	}
	c.recycled = map[string][]DisjointReward{}
	c.excluded = map[uint32]bool{}
	for _, r := range rules.Transform {
		switch r.Name {
		case "refund primer exclude items":
			for _, token := range r.Values {
				var id uint32
				if json.Unmarshal(token, &id) != nil || id == 0 {
					return fmt.Errorf("invalid primer refund exclusion")
				}
				c.excluded[id] = true
			}
		case "refund primer materials":
			for v := r.Values; len(v) > 0; {
				var level, group, n int
				var name string
				if len(v) < 4 || json.Unmarshal(v[0], &level) != nil || json.Unmarshal(v[1], &name) != nil || json.Unmarshal(v[2], &group) != nil || json.Unmarshal(v[3], &n) != nil || n < 0 || n > (len(v)-4)/2 {
					return fmt.Errorf("invalid primer refund row")
				}
				row := v[4 : 4+2*n]
				v = v[4+2*n:]
				if level != 115 || group != 1 {
					continue
				}
				if _, ok := c.recycled[name]; ok {
					return fmt.Errorf("duplicate primer refund row %s", name)
				}
				var rewards []DisjointReward
				for i := 0; i < len(row); i += 2 {
					var reward DisjointReward
					if json.Unmarshal(row[i], &reward.Template) != nil || reward.Template == 0 || json.Unmarshal(row[i+1], &reward.Count) != nil {
						return fmt.Errorf("invalid primer refund")
					}
					if reward.Count != 0 {
						rewards = append(rewards, reward)
					}
				}
				c.recycled[name] = rewards
			}
		}
	}
	return nil
}

func (c *CNDisjoint) specials(cells []pvf.Token) error {
	independent, err := textSingleBlock(cells, "independent result")
	if err != nil {
		return err
	}
	parts, err := textBlocks(independent, "particular item")
	if err != nil {
		return err
	}
	for _, p := range parts {
		ids, err := textBlockInts(section(p, "[input index]"))
		if err != nil {
			return err
		}
		tiered := section(p, "[fixed output item by amalgam reinforce]")
		raw := section(p, "[output index]")
		table := c.fixed
		if tiered != nil {
			raw = tiered
			table = c.fusion
		}
		values, err := textBlockInts(raw)
		if err != nil || len(values) == 0 || len(values)%3 != 0 {
			return fmt.Errorf("invalid independent result")
		}
		var out []DisjointReward
		for i := 0; i < len(values); i += 3 {
			id, weight, count := values[i], values[i+1], values[i+2]
			if tiered != nil {
				id, weight = weight, 1000
				if int(values[i]) != i/3 {
					return fmt.Errorf("invalid engraving tier")
				}
			}
			if id <= 0 || weight != 1000 || count <= 0 {
				return fmt.Errorf("invalid fixed disjoint output")
			}
			out = append(out, DisjointReward{uint32(id), uint32(count)})
		}
		for _, id := range ids {
			table[uint32(id)] = out
		}
	}
	event, err := textBlockInts(section(cells, "[event result]"))
	if err != nil || len(event)%3 != 0 {
		return fmt.Errorf("invalid disjoint event")
	}
	for i := 0; i < len(event); i += 3 {
		id := uint32(event[i])
		if id == 0 || event[i+1] <= 0 || event[i+2] <= 0 {
			return fmt.Errorf("invalid event reward")
		}
		c.events[id] = append(c.events[id], DisjointReward{uint32(event[i+1]), uint32(event[i+2])})
	}
	registrations, err := textBlocks(cells, "equipment journal registration with specificitem")
	if err != nil {
		return err
	}
	for _, b := range registrations {
		inputs, err := textBlocks(b, "input index")
		if err != nil {
			return err
		}
		outputs, err := textBlocks(b, "output index")
		if err != nil || len(inputs) != len(outputs) {
			return fmt.Errorf("incomplete journal disjoint rule")
		}
		for i, row := range inputs {
			ids, err := textBlockInts(row)
			if err != nil {
				return err
			}
			vals, err := textBlockInts(outputs[i])
			if err != nil || len(vals) == 0 || len(vals)%3 != 0 {
				return fmt.Errorf("invalid journal output row")
			}
			for j := 0; j < len(vals); j += 3 {
				if vals[j] < -1 || vals[j] == 0 || vals[j+1] <= 0 || vals[j+2] <= 0 {
					return fmt.Errorf("invalid journal weight")
				}
			}
			for _, id := range ids {
				if id <= 0 || c.journal[uint32(id)] != nil {
					return fmt.Errorf("invalid journal input %d", id)
				}
				c.journal[uint32(id)] = vals
			}
		}
	}
	return nil
}

// Roll reads the full equipment script, not the abbreviated shop entry.
// A missing sale value is valid for primers. No reward pages or inventory
// rows are touched until the entire batch has been resolved.
func (c *CNDisjoint) Roll(item Item, state []byte, registration bool) ([]DisjointReward, error) {
	return c.roll(item, state, registration, rand.IntN)
}

func (c *CNDisjoint) roll(item Item, state []byte, registration bool, draw func(int) int) ([]DisjointReward, error) {
	if item.Stackable || item.ID == 0 || item.Kind == "" || strings.HasSuffix(item.Kind, " avatar]") || item.Kind == "[creature]" || item.Kind == "[odd]" || strings.HasPrefix(item.Kind, "[artifact ") {
		return nil, fmt.Errorf("invalid disjoint source kind %q", item.Kind)
	}
	cells := item.Source.Cells
	skipSoul := c.noSoul[item.ID]
	for _, v := range cells {
		if v.Type != 3 {
			continue
		}
		tag := strings.ToLower(v.Text)
		if tag == "[except disjoint additional expand item]" {
			skipSoul = true
			continue
		}
		if strings.Contains(tag, "disjoint") || strings.Contains(tag, "remodel") || strings.Contains(tag, "growth") {
			return nil, fmt.Errorf("separate equipment rule %s", tag)
		}
	}
	for _, v := range section(cells, "[impossible contents]") {
		if strings.Contains(strings.ToLower(v.Text), "disjoint") {
			return nil, fmt.Errorf("disjoint prohibited")
		}
	}
	level, ok, valid := ordinarySingleInt(cells, "[minimum level]")
	if !ok || !valid || level < 0 {
		return nil, fmt.Errorf("missing equipment level")
	}
	rarity, ok, valid := ordinarySingleInt(cells, "[rarity]")
	if !ok || !valid || rarity < 0 {
		return nil, fmt.Errorf("missing equipment rarity")
	}
	var g *disjointGroup
	for i := range c.groups {
		if level >= c.groups[i].min && level < c.groups[i].max {
			g = &c.groups[i]
			break
		}
	}
	if g == nil || int(rarity) >= len(g.scale) || c.cubes[rarity] <= 0 {
		return nil, fmt.Errorf("unsupported disjoint level/rarity %d/%d", level, rarity)
	}
	var zero, bound bool
	var tier byte
	if len(state) != 0 {
		if len(state) != 212 {
			return nil, fmt.Errorf("invalid equipment record")
		}
		zero, bound = state[187]&2 != 0, state[123]&128 != 0
		if state[123]&16 != 0 {
			if !registration && level != 115 {
				return nil, fmt.Errorf("journal disjoint required")
			}
			return nil, nil
		}
		if bound && level == 115 && IsOathEquipment(item) {
			if !registration || item.Kind == "[oath]" || c.excluded[item.ID] {
				return nil, nil
			}
			name := map[int64]string{2: "rare", 3: "unique", 6: "legendary", 4: "epic", 8: "primeval"}[rarity]
			rewards, ok := c.recycled[name]
			if !ok {
				return nil, fmt.Errorf("missing recycled primer refund for rarity %d", rarity)
			}
			return append([]DisjointReward(nil), rewards...), nil
		}
		if c.fusion[item.ID] != nil {
			total := 0
			for _, n := range state[192:196] {
				total += int(n)
				tier = max(tier, n)
			}
			if total > 3 {
				return nil, fmt.Errorf("invalid fusion engraving")
			}
		}
	}
	chance := func(percent float64) bool { return float64(draw(1000000)) < min(100.0, max(0.0, percent))*10000 }
	levelCount := func(divisor float64) uint32 {
		n := float64(max(1, level)) / divisor
		count := uint32(math.Floor(n))
		if chance((n - math.Floor(n)) * 100) {
			count++
		}
		return max(1, count)
	}
	var out []DisjointReward
	add := func(id int32, count uint32) { out = append(out, DisjointReward{uint32(id), count}) }
	if !zero {
		value, present, valid := ordinarySingleInt(cells, "[value]")
		if present && (!valid || value < 0) {
			return nil, fmt.Errorf("bad equipment value")
		}
		// CN NPC sale rate is 200 per thousand. Truncate before multiplying.
		n := math.Floor(float64(value/5) * g.scale[rarity] / g.divisor)
		if n > math.MaxUint32 {
			return nil, fmt.Errorf("cube count overflow")
		}
		add(c.cubes[rarity], max(1, uint32(n)))
	}
	if p := g.extra[rarity]; len(p.ids) > 0 {
		id := p.ids[draw(len(p.ids))]
		div := p.b
		if chance(p.chance) {
			div = p.a
		}
		add(id, levelCount(div))
	}
	soul := func(p disjointPool) {
		if skipSoul || len(p.ids) == 0 || !chance(p.chance) {
			return
		}
		id := p.ids[draw(len(p.ids))]
		n := levelCount(p.a)
		if chance(p.b) {
			n++
		}
		add(id, n)
	}
	if bound {
		if g.bound == nil {
			return nil, fmt.Errorf("missing bound reward rule")
		}
		soul(g.bound[rarity])
	} else {
		soul(g.souls[rarity])
	}
	if rows := c.fusion[item.ID]; rows != nil {
		if int(tier) >= len(rows) {
			return nil, fmt.Errorf("unknown engraving tier")
		}
		out = append(out, rows[tier])
	} else {
		out = append(out, c.fixed[item.ID]...)
	}
	out = append(out, c.events[item.ID]...)
	if r := c.journal[item.ID]; registration && len(r) > 0 {
		sum := 0
		for i := 1; i < len(r); i += 3 {
			sum += int(r[i])
		}
		n := draw(sum)
		for i := 0; i < len(r); i += 3 {
			n -= int(r[i+1])
			if n < 0 {
				if r[i] > 0 {
					add(r[i], uint32(r[i+2]))
				}
				break
			}
		}
	}
	if !bound && g.sub != nil {
		soul(g.sub[rarity])
	}
	// Physical, non-journal-generated primers yield the exact piece
	// defined in primercollection.cos in addition to existing materials.
	// The earlier journal-only and recycled-source exits stay unchanged.
	if piece, ok, err := c.primerPieces.Reward(item, rarity); err != nil {
		return nil, err
	} else if ok {
		out = append(out, piece)
	}
	return out, nil
}
