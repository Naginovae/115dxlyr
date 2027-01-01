package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"sort"
	"time"
)

type AssaultMission567 struct{ Root, Dungeon, Kind, Minimum, Basis, Difficulty, Ticket, Cost, Fatigue uint32 }
type AssaultDay567 struct {
	Roots  []uint32
	Hidden uint32
}
type AssaultPlan567 struct {
	Source                                    string
	World, Town, Area, GateLevel, UnlockQuest uint32
	Roots                                     []uint32
	HiddenRoot                                uint32
	Days                                      map[byte]AssaultDay567
	Missions                                  map[uint32]AssaultMission567
	Ticket                                    Item
	verified                                  bool
}

func (a *AssaultPlan567) Verified() bool { return a != nil && a.verified }
func (a *AssaultPlan567) ContainsID(id uint32) bool {
	if a == nil {
		return false
	}
	if _, ok := a.Missions[id]; ok {
		return true
	}
	for _, v := range a.Roots {
		if v == id {
			return true
		}
	}
	return false
}
func (a *AssaultPlan567) Available(day byte, root uint32, normal, hidden byte, level uint32) []AssaultMission567 {
	if !a.Verified() || day > 6 {
		return nil
	}
	d := a.Days[day]
	out := []AssaultMission567{}
	for _, m := range a.Missions {
		if m.Root != root || level < m.Minimum {
			continue
		}
		allowed := false
		if root == a.HiddenRoot {
			allowed = normal >= 3 && hidden < 1 && m.Dungeon == d.Hidden
		} else if normal < 3 {
			for _, x := range d.Roots {
				allowed = allowed || x == root
			}
		}
		if allowed {
			out = append(out, m)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dungeon < out[j].Dungeon })
	return out
}
func AssaultDayKey567(at time.Time) (string, byte) {
	d := at.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	return d.Format("2006-01-02"), byte(d.Weekday())
}
func LoadAssaultPlan567(a *pvf.Archive) (*AssaultPlan567, error) {
	if a == nil || a.Snapshot().Checksum != EventExchangeSource567 {
		return nil, fmt.Errorf("assault source mismatch")
	}
	scripts := map[string]Script{}
	for k, v := range assaultSources567 {
		s, e := ReadScript(a, v.Path)
		if e != nil || s.SHA256 != v.SHA {
			return nil, fmt.Errorf("assault source mismatch %s", k)
		}
		scripts[k] = s
	}
	p := &AssaultPlan567{Source: scripts["assaultmodedungeoninfo.etc"].SHA256, World: 49, Town: 54, Area: 2, GateLevel: 83, UnlockQuest: 6119, HiddenRoot: 7327, Days: map[byte]AssaultDay567{}, Missions: map[uint32]AssaultMission567{}}
	ints := func(c []pvf.Token) []uint32 {
		var o []uint32
		for _, v := range c {
			if v.Type != 0 || v.Value < 0 {
				return nil
			}
			o = append(o, uint32(v.Value))
		}
		return o
	}
	one := func(s Script, tag string) uint32 {
		v := ints(section(s.Cells, tag))
		if len(v) == 1 {
			return v[0]
		}
		return 0
	}
	info := scripts["assaultmodedungeoninfo.etc"]
	if one(info, "[hidden base dungeon]") != p.HiddenRoot {
		return nil, fmt.Errorf("invalid assault hidden root")
	}
	p.Roots = ints(section(info.Cells, "[exclude display dungeon]"))
	if len(p.Roots) != 6 {
		return nil, fmt.Errorf("invalid assault roots")
	}
	m := ints(section(info.Cells, "[mission info list]"))
	if len(m) != 33 {
		return nil, fmt.Errorf("invalid assault mission directory")
	}
	for i := 0; i < len(m); i += 3 {
		r, id, k := m[i], m[i+1], m[i+2]
		s := scripts[fmt.Sprintf("dungeon-%d", id)]
		ty := section(s.Cells, "[dungeon type]")
		cost := ints(section(s.Cells, "[required item]"))
		if len(ty) != 1 || ty[0].Text != "assaultmode dungeon" || len(cost) != 3 || cost[0] != 10161610 || cost[1] == 0 || cost[2] != 1 || one(s, "[prohibit practice]") != 1 {
			return nil, fmt.Errorf("invalid assault mission %d", id)
		}
		row := AssaultMission567{Root: r, Dungeon: id, Kind: k, Minimum: one(s, "[minimum required level]"), Basis: one(s, "[basis level]"), Difficulty: one(s, "[designate dungeon difficulty]"), Ticket: cost[0], Cost: cost[1], Fatigue: one(s, "[use fatigue only start dungeon]")}
		if row.Minimum != 95 || row.Basis != 98 || row.Fatigue == 0 || row.Difficulty > 4 {
			return nil, fmt.Errorf("invalid assault admission")
		}
		if _, ok := p.Missions[id]; ok {
			return nil, fmt.Errorf("duplicate assault mission")
		}
		p.Missions[id] = row
	}
	for i, t := range info.Cells {
		if t.Text != "[daily open dungeon]" {
			continue
		}
		end := i + 1
		for end < len(info.Cells) && info.Cells[end].Text != "[/daily open dungeon]" {
			end++
		}
		if end >= len(info.Cells) {
			return nil, fmt.Errorf("invalid assault day")
		}
		s := Script{Cells: info.Cells[i+1 : end]}
		ix := ints(section(s.Cells, "[day]"))
		roots := ints(section(s.Cells, "[dungeon]"))
		hidden := one(s, "[hidden dungeon]")
		if len(ix) != 1 || ix[0] > 6 || len(roots) != 1 || roots[0] != 7300 || p.Missions[hidden].Root != p.HiddenRoot {
			return nil, fmt.Errorf("invalid rotation")
		}
		if _, exists := p.Days[byte(ix[0])]; exists {
			return nil, fmt.Errorf("duplicate assault day")
		}
		p.Days[byte(ix[0])] = AssaultDay567{roots, hidden}
	}
	if len(p.Days) != 7 || one(info, "[clear reward display special item index]") != 10305786 {
		return nil, fmt.Errorf("incomplete assault source")
	}
	// Current world contains all roots in its authored dungeon list (not a
	// replacement generic dungeon), and the exact area2 gate points to world49.
	world := scripts["harlem.wdm"]
	for _, r := range p.Roots {
		found := false
		for _, v := range world.Cells {
			found = found || v.Type == 0 && uint32(v.Value) == r
		}
		if !found {
			return nil, fmt.Errorf("missing assault world root")
		}
	}
	town := scripts["blackmarket.twn"]
	validGate := false
	for i, t := range town.Cells {
		if t.Text != "[area]" || i+1 >= len(town.Cells) || town.Cells[i+1].Value != 2 {
			continue
		}
		end := i + 1
		for end < len(town.Cells) && town.Cells[end].Text != "[/area]" {
			end++
		}
		if end >= len(town.Cells) {
			break
		}
		s := Script{Cells: town.Cells[i+2 : end]}
		for j, t := range s.Cells {
			if t.Type == 6 && t.Text == "[dungeon gate]" && j+1 < len(s.Cells) && s.Cells[j+1].Type == 0 && s.Cells[j+1].Value == 49 && one(s, "[need level]") == 83 {
				validGate = true
			}
		}
	}
	if !validGate {
		return nil, fmt.Errorf("assault gate no longer valid")
	}
	quest := scripts["quest-6119"]
	if !roadInts(section(quest.Cells, "[level]"), 95, 10000) || !roadInts(section(quest.Cells, "[pre required quest]"), 6045) || one(quest, "[npc index]") != 605 {
		return nil, fmt.Errorf("assault unlock quest mismatch")
	}
	ticket, e := ProjectBoxItem(10161610, scripts["ticket-10161610"], true)
	if e != nil || !ticket.Stackable || ticket.Kind != "[material]" {
		return nil, fmt.Errorf("invalid assault ticket")
	}
	p.Ticket = ticket
	p.verified = true
	return p, nil
}
