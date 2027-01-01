package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type WeiyangOddPower567 struct {
	Color                                        string
	Minimum, Maximum, MinimumPower, MaximumPower uint32
}
type WeiyangDrop567 struct{ Item, Weight uint32 }
type WeiyangDropGroup567 struct {
	Kind, Group string
	Entries     []WeiyangDrop567
}

func (c *WeiyangCatalog567) importWeiyangOddDrops567(a *pvf.Archive, floors map[uint32]bool) error {
	odd, e := a.Tokens("etc/gcontents/200618_miangdevilpalace/odddata.etc")
	if e != nil {
		return e
	}
	virtual := section(odd, "[virtual odd data]")
	if len(virtual) == 0 || len(virtual)%10 != 0 {
		return fmt.Errorf("invalid virtual odd data")
	}
	c.VirtualOdd = map[byte]WeiyangOddPower567{}
	for j := 0; j < len(virtual); j += 10 {
		r := virtual[j : j+10]
		code := weiyangOptionCodes567[r[0].Text]
		if code == 0 || r[0].Type != 6 || r[1].Type != 6 {
			return fmt.Errorf("unknown odd option")
		}
		if _, ok := c.VirtualOdd[code]; ok {
			return fmt.Errorf("duplicate odd option")
		}
		for i := 2; i <= 5; i++ {
			if r[i].Type != 0 || r[i].Value < 0 {
				return fmt.Errorf("invalid odd power")
			}
		}
		color := ""
		switch r[1].Text {
		case "[virtual_red]":
			color = "[red]"
		case "[virtual_blue]":
			color = "[blue]"
		case "[virtual_green]":
			color = "[green]"
		default:
			return fmt.Errorf("unknown odd color")
		}
		if r[2].Value > r[3].Value || r[3].Value > 255 {
			return fmt.Errorf("invalid virtual range")
		}
		c.VirtualOdd[code] = WeiyangOddPower567{color, uint32(r[2].Value), uint32(r[3].Value), uint32(r[4].Value), uint32(r[5].Value)}
	}
	c.Drops = map[uint32][]WeiyangDropGroup567{}
	// Source groups are imported as raw weights, not a fabricated probability or reward.
	for floor := range floors {
		cells, e := a.Tokens(fmt.Sprintf("etc/gcontents/200618_miangdevilpalace/droptable/floor_%d.etc", floor))
		if e != nil {
			return e
		}
		kind := ""
		for i := 0; i < len(cells); i++ {
			v := cells[i]
			if v.Type != 3 {
				return fmt.Errorf("unexpected drop token")
			}
			switch v.Text {
			case "[common]", "[follower]", "[villain]", "[boss]":
				kind = v.Text
			case "[/common]", "[/follower]", "[/villain]", "[/boss]":
				kind = ""
			case "[group]", "[group single play]", "[group party play]":
				if kind == "" {
					return fmt.Errorf("orphan group")
				}
				group := WeiyangDropGroup567{Kind: kind, Group: v.Text}
				end := "[/" + v.Text[1:]
				j := i + 1
				for j < len(cells) && !(cells[j].Type == 3 && cells[j].Text == end) {
					if j+1 >= len(cells) || cells[j].Type != 0 || cells[j+1].Type != 0 || cells[j].Value <= 0 || cells[j+1].Value < 0 {
						return fmt.Errorf("malformed floor %d reward %s", floor, v.Text)
					}
					group.Entries = append(group.Entries, WeiyangDrop567{uint32(cells[j].Value), uint32(cells[j+1].Value)})
					j += 2
				}
				if j >= len(cells) {
					return fmt.Errorf("unclosed drop group")
				}
				c.Drops[floor] = append(c.Drops[floor], group)
				i = j
			default:
				return fmt.Errorf("unknown reward tag %s", v.Text)
			}
		}
	}
	return nil
}

// VirtualOddPower checks the range/type of each actual worn virtual option.
func (c *WeiyangCatalog567) VirtualOddPower(state []byte, slot uint16) (uint32, error) {
	if len(state) != 212 || slot < 201 || slot > 208 {
		return 0, fmt.Errorf("invalid virtual odd instance")
	}
	color := "[red]"
	if slot >= 207 {
		color = "[green]"
	} else if slot >= 204 {
		color = "[blue]"
	}
	var sum uint32
	for i := 0; i < 4; i++ {
		id, val := state[128+i], uint32(state[132+i])
		if id == 0 && val == 0 {
			continue
		}
		r, ok := c.VirtualOdd[id]
		if !ok || r.Color != color || val < r.Minimum || val > r.Maximum {
			return 0, fmt.Errorf("invalid virtual option %d/%d", id, val)
		}
		n := r.MaximumPower
		if val < r.Maximum && r.Maximum > 0 {
			n = uint32(float32(r.MaximumPower) * float32(val) / float32(r.Maximum))
		}
		if n == 0 {
			n = 1
		}
		sum += n
	}
	return sum, nil
}
