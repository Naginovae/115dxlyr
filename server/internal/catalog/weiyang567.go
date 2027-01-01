package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

const WeiyangCompassSpace byte = 48
const WeiyangCompassCapacity uint16 = 100

type WeiyangCompassRoute567 struct {
	Item, Dungeon                    uint32
	Floor, Options, Altars, OddPower uint32
	MinimumLevel, PartyLimit         uint32
	EntryFatigue, MinimumFatigue     uint32
	DisableClearReward               bool
	DungeonPath, DungeonType         string
}
type WeiyangCatalog567 struct {
	Routes     map[uint32]WeiyangCompassRoute567
	VirtualOdd map[byte]WeiyangOddPower567
	Drops      map[uint32][]WeiyangDropGroup567
}

// ImportWeiyangCatalog567 reads the original floor table and verifies the
// actual corresponding item and dungeon scripts. It never infers a route
// from a name or the numerical proximity of template IDs.
func ImportWeiyangCatalog567(a *pvf.Archive) (*WeiyangCatalog567, error) {
	if a == nil {
		return nil, fmt.Errorf("weiyang source unavailable")
	}
	cells, e := a.Tokens("etc/gcontents/200618_miangdevilpalace/compassdata.etc")
	if e != nil {
		return nil, e
	}
	items, e := ordinaryIndexedPaths(a, "list/stackable.lst")
	if e != nil {
		return nil, e
	}
	dungeons, e := ordinaryIndexedPaths(a, "list/dungeon.lst")
	if e != nil {
		return nil, e
	}
	out := &WeiyangCatalog567{Routes: map[uint32]WeiyangCompassRoute567{}}
	floors := map[uint32]bool{}
	for i := 0; i < len(cells); i++ {
		if cells[i].Type != 3 || cells[i].Text != "[floor]" {
			continue
		}
		j := i + 1
		for j < len(cells) && !(cells[j].Type == 3 && cells[j].Text == "[/floor]") {
			j++
		}
		if j >= len(cells) || i+1 >= j || cells[i+1].Type != 0 || cells[i+1].Value < 1 {
			return nil, fmt.Errorf("malformed weiyang floor")
		}
		floor := uint32(cells[i+1].Value)
		if floors[floor] {
			return nil, fmt.Errorf("duplicate floor %d", floor)
		}
		floors[floor] = true
		block := cells[i+2 : j]
		op, _, ok := ordinarySingleInt(block, "[option count]")
		alt, _, ok2 := ordinarySingleInt(block, "[alter count]")
		pow, _, ok3 := ordinarySingleInt(block, "[odd power require]")
		row := section(block, "[upgrade info]")
		if !ok || !ok2 || !ok3 || op < 1 || op > 8 || alt < 0 || pow < 0 || len(row) < 11 || (len(row)-4)%7 != 0 {
			return nil, fmt.Errorf("invalid floor %d", floor)
		}
		for k := 4; k < len(row); k += 7 {
			for _, v := range row[k : k+7] {
				if v.Type != 0 {
					return nil, fmt.Errorf("noninteger route")
				}
			}
			if row[k].Value <= 0 || row[k+1].Value <= 0 {
				return nil, fmt.Errorf("invalid route identity")
			}
			id, dgn := uint32(row[k].Value), uint32(row[k+1].Value)
			if _, exists := out.Routes[id]; exists {
				return nil, fmt.Errorf("duplicate route %d", id)
			}
			if items[id] == "" || dungeons[dgn] == "" {
				return nil, fmt.Errorf("missing route source %d/%d", id, dgn)
			}
			def, e := a.Tokens(items[id])
			if e != nil {
				return nil, e
			}
			typ := section(def, "[stackable type]")
			if len(typ) == 0 || typ[0].Type != 6 || typ[0].Text != "[compass]" {
				return nil, fmt.Errorf("not compass %d", id)
			}
			dc, e := a.Tokens(dungeons[dgn])
			if e != nil {
				return nil, e
			}
			dt := section(dc, "[dungeon type]")
			lvl, _, ok := ordinarySingleInt(dc, "[minimum required level]")
			party, _, _ := ordinarySingleInt(dc, "[limit party count]")
			fat, _, fatOK := ordinarySingleInt(dc, "[use fatigue only start dungeon]")
			minFat, _, minOK := ordinarySingleInt(dc, "[minimum enter fatigue]")
			if !fatOK || !minOK || fat <= 0 || fat > 65535 || minFat <= 0 || minFat > fat {
				return nil, fmt.Errorf("invalid fatigue route %d", dgn)
			}
			noClear := false
			for _, v := range dc {
				if v.Type == 3 && v.Text == "[disable clear reward]" {
					noClear = true
				}
			}
			if !noClear {
				return nil, fmt.Errorf("unverified clear reward rule")
			}
			if len(dt) != 1 || dt[0].Type != 6 || !ok || lvl < 1 || party < 0 || party > 4 {
				return nil, fmt.Errorf("invalid dungeon %d", dgn)
			}
			switch dt[0].Text {
			case "miang devil palace", "miang devil palace damaged", "miang devil palace special":
			default:
				return nil, fmt.Errorf("wrong dungeon type %s", dt[0].Text)
			}
			out.Routes[id] = WeiyangCompassRoute567{id, dgn, floor, uint32(op), uint32(alt), uint32(pow), uint32(lvl), uint32(party), uint32(fat), uint32(minFat), noClear, dungeons[dgn], dt[0].Text}
		}
		i = j
	}
	if len(floors) == 0 {
		return nil, fmt.Errorf("no weiyang floors")
	}
	if e := out.importWeiyangOddDrops567(a, floors); e != nil {
		return nil, e
	}
	return out, nil
}
