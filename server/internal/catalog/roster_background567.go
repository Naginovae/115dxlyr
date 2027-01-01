package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type RosterBackground567 struct {
	Category byte
	ID       uint16
}
type RosterBackgroundRules567 struct {
	Source string
	Images map[RosterBackground567]bool
}

func ImportRosterBackground567(a *pvf.Archive) (RosterBackgroundRules567, error) {
	r := RosterBackgroundRules567{Images: map[RosterBackground567]bool{}}
	if a == nil {
		return r, fmt.Errorf("missing PVF")
	}
	r.Source = a.Snapshot().Checksum
	s, e := ResolveScript(a, "etc/selectcharacterver2/selectcharacterver2.etc")
	if e != nil {
		return r, e
	}
	in, im := false, false
	group := -1
	for i, c := range s.Cells {
		if c.Type != 3 {
			continue
		}
		switch c.Text {
		case "[background image]":
			if !in {
				in = true
			}
		case "[/background image]":
			if !in || im || group != -1 {
				return r, fmt.Errorf("bad background end")
			}
			in = false
		case "[group]":
			if !in {
				continue
			}
			if group != -1 || i+1 >= len(s.Cells) || s.Cells[i+1].Type != 0 {
				return r, fmt.Errorf("bad background group")
			}
			group = int(s.Cells[i+1].Value)
		case "[/group]":
			if !in {
				continue
			}
			if group < 0 || im {
				return r, fmt.Errorf("bad group end")
			}
			group = -1
		case "[image]":
			if !in {
				continue
			}
			if group < 0 || group > 1 || im || i+1 >= len(s.Cells) || s.Cells[i+1].Type != 0 || s.Cells[i+1].Value < 0 || s.Cells[i+1].Value > 32767 {
				return r, fmt.Errorf("bad background image")
			}
			k := RosterBackground567{byte(group), uint16(s.Cells[i+1].Value)}
			if r.Images[k] {
				return r, fmt.Errorf("duplicate background")
			}
			r.Images[k] = true
			im = true
		case "[/image]":
			if !in {
				continue
			}
			if !im {
				return r, fmt.Errorf("bad image end")
			}
			im = false
		}
	}
	if in || im || group != -1 || !r.Images[RosterBackground567{}] {
		return r, fmt.Errorf("missing valid default background")
	}
	return r, nil
}
