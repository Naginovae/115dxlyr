package catalog

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"dnflocal/internal/pvf"
)

const CollectBoxInfoPath567 = "localization/collectbox/collectboxinfo.etc"
const CollectBoxBuffPath567 = "localization/collectbox/collectboxbuffinfo.etc"

// CollectBox567 is the account orb collection, not the explorer collection.
// The two scripts exported from the actual CN 56.7.15 package on 2026-12-31
// were compared cell-by-cell with these paths in the runtime script cache.
// Both semantic token sequences are identical (1812 and 300 cells).
type CollectBox567 struct {
	Boxes map[byte]map[uint32]uint32 // box -> visible orb -> enchant rule
	Buffs map[uint32]CollectBoxBuff567
}

type CollectBoxEffect567 struct {
	Label string
	// Preserve the actual token types (including float32 bits and min/max
	// pairs); callers must not guess an unsupported combat interpretation.
	Values []pvf.Token
}

type CollectBoxBuff567 struct {
	Fame    uint32
	Effects []CollectBoxEffect567
}

func LoadCollectBox567(a *pvf.Archive) (*CollectBox567, error) {
	if a == nil {
		return nil, fmt.Errorf("collectbox missing archive")
	}
	box, e := a.Tokens(CollectBoxInfoPath567)
	if e != nil {
		return nil, e
	}
	buff, e := a.Tokens(CollectBoxBuffPath567)
	if e != nil {
		return nil, e
	}
	return ParseCollectBox567(box, buff)
}

func collectBoxBlocks567(t []pvf.Token, name string) ([][]pvf.Token, error) {
	var out [][]pvf.Token
	start := "[" + name + "]"
	end := "[/" + name + "]"
	for i := 0; i < len(t); {
		if t[i].Type != 3 || !strings.EqualFold(t[i].Text, start) {
			return nil, fmt.Errorf("unexpected collectbox %s block at %d", name, i)
		}
		j := i + 1
		for ; j < len(t); j++ {
			if t[j].Type == 3 && strings.EqualFold(t[j].Text, end) {
				break
			}
			if t[j].Type == 3 && strings.EqualFold(t[j].Text, start) {
				return nil, fmt.Errorf("nested collectbox %s block", name)
			}
		}
		if j == len(t) {
			return nil, fmt.Errorf("unclosed collectbox %s", name)
		}
		out = append(out, t[i+1:j])
		i = j + 1
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("missing collectbox %s", name)
	}
	return out, nil
}
func collectBoxInts567(block []pvf.Token, name string) ([]int32, error) {
	for i, t := range block {
		if t.Type == 3 && strings.EqualFold(t.Text, "["+name+"]") {
			var out []int32
			for _, v := range block[i+1:] {
				if v.Type == 3 {
					break
				}
				if v.Type != 0 {
					return nil, fmt.Errorf("noninteger collectbox %s", name)
				}
				out = append(out, v.Value)
			}
			if len(out) == 0 {
				return nil, fmt.Errorf("empty collectbox %s", name)
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("missing collectbox %s", name)
}

func ParseCollectBox567(box, buff []pvf.Token) (*CollectBox567, error) {
	c := &CollectBox567{Boxes: map[byte]map[uint32]uint32{}, Buffs: map[uint32]CollectBoxBuff567{}}
	buffs, e := collectBoxBlocks567(buff, "enchant info")
	if e != nil {
		return nil, e
	}
	for _, b := range buffs {
		if len(b) < 2 || b[0].Type != 0 || b[0].Value <= 0 {
			return nil, fmt.Errorf("invalid collectbox enchant id")
		}
		id := uint32(b[0].Value)
		if _, ok := c.Buffs[id]; ok {
			return nil, fmt.Errorf("duplicate collectbox enchant id %d", id)
		}
		var row CollectBoxBuff567
		seen := map[string]bool{}
		for i := 1; i < len(b); {
			if b[i].Type != 3 || b[i].Text == "" {
				return nil, fmt.Errorf("invalid collectbox enchant property %d", id)
			}
			name := strings.ToLower(b[i].Text)
			if seen[name] {
				return nil, fmt.Errorf("duplicate collectbox effect %s", name)
			}
			seen[name] = true
			j := i + 1
			for j < len(b) && b[j].Type != 3 {
				j++
			}
			vals := append([]pvf.Token(nil), b[i+1:j]...)
			if len(vals) == 0 {
				return nil, fmt.Errorf("empty collectbox effect %s", name)
			}
			for _, v := range vals {
				if v.Type != 0 && v.Type != 2 {
					return nil, fmt.Errorf("unsupported collectbox effect cell %s", name)
				}
				if v.Type == 2 && (math.IsNaN(float64(math.Float32frombits(uint32(v.Value)))) || math.IsInf(float64(math.Float32frombits(uint32(v.Value))), 0)) {
					return nil, fmt.Errorf("invalid collectbox effect float")
				}
			}
			if name == "[fame value]" {
				if len(vals) != 1 || vals[0].Type != 0 || vals[0].Value < 0 {
					return nil, fmt.Errorf("invalid collectbox fame")
				}
				row.Fame = uint32(vals[0].Value)
			} else {
				row.Effects = append(row.Effects, CollectBoxEffect567{Label: name, Values: vals})
			}
			i = j
		}
		c.Buffs[id] = row
	}
	boxes, e := collectBoxBlocks567(box, "collect box info")
	if e != nil {
		return nil, e
	}
	for _, b := range boxes {
		id, e := collectBoxInts567(b, "index")
		if e != nil || len(id) != 1 || id[0] <= 0 || id[0] > 255 {
			return nil, fmt.Errorf("invalid collectbox index")
		}
		key := byte(id[0])
		if _, ok := c.Boxes[key]; ok {
			return nil, fmt.Errorf("duplicate collectbox %d", key)
		}
		pos, e := collectBoxInts567(b, "item position info")
		if e != nil || len(pos) < 2 || pos[0] <= 0 || pos[1] <= 0 || int64(pos[0])*int64(pos[1]) > 32 || int64(len(pos)) != 2+2*int64(pos[0])*int64(pos[1]) {
			return nil, fmt.Errorf("invalid collectbox grid %d", key)
		}
		vis, e := collectBoxInts567(b, "visible item list")
		if e != nil {
			return nil, e
		}
		visible := map[uint32]bool{}
		for _, v := range vis {
			if v <= 0 {
				continue
			}
			if visible[uint32(v)] {
				return nil, fmt.Errorf("duplicate visible collectbox item %d", v)
			}
			visible[uint32(v)] = true
		}
		byItem := map[uint32]uint32{}
		for i := 2; i < len(pos); i += 2 {
			if pos[i] <= 0 || !visible[uint32(pos[i])] {
				continue
			}
			v := uint32(pos[i])
			rule := uint32(pos[i+1])
			if _, ok := c.Buffs[rule]; !ok {
				return nil, fmt.Errorf("unknown collectbox buff %d", rule)
			}
			if _, ok := byItem[v]; ok {
				return nil, fmt.Errorf("duplicate collectbox item %d", v)
			}
			byItem[v] = rule
		}
		if len(byItem) != len(visible) || len(byItem) == 0 {
			return nil, fmt.Errorf("collectbox visible grid mismatch %d", key)
		}
		c.Boxes[key] = byItem
	}
	return c, nil
}

func (c *CollectBox567) BoxIDs() []byte {
	if c == nil {
		return nil
	}
	ids := make([]byte, 0, len(c.Boxes))
	for id := range c.Boxes {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}
func (c *CollectBox567) Contains(box byte, item uint32) bool {
	if c == nil {
		return false
	}
	_, ok := c.Boxes[box][item]
	return ok
}

// Project never counts inactive boxes, duplicate item IDs or expired boxes.
// It returns exact source effects for delivery using the selected-box native
// notification, in addition to the server-authoritative additive fame.
func (c *CollectBox567) Project(box byte, items []uint32) (uint32, []CollectBoxEffect567, error) {
	if c == nil || c.Boxes[box] == nil {
		return 0, nil, fmt.Errorf("unknown collectbox %d", box)
	}
	var total uint64
	var effects []CollectBoxEffect567
	seen := map[uint32]bool{}
	for _, item := range items {
		rule, ok := c.Boxes[box][item]
		if !ok || seen[item] {
			return 0, nil, fmt.Errorf("invalid or duplicate collectbox item %d", item)
		}
		seen[item] = true
		b := c.Buffs[rule]
		total += uint64(b.Fame)
		for _, effect := range b.Effects {
			effects = append(effects, CollectBoxEffect567{Label: effect.Label, Values: append([]pvf.Token(nil), effect.Values...)})
		}
	}
	if total > math.MaxUint32 {
		return 0, nil, fmt.Errorf("collectbox fame overflow")
	}
	return uint32(total), effects, nil
}
