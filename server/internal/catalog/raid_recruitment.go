package catalog

import (
	"fmt"

	"dnflocal/internal/pvf"
)

// RaidRecruitment describes a lobby, not permission to start a battle.
// A retry item is not an entry ticket.
type RaidRecruitment struct {
	Raid                 byte
	Parties, HardParties byte
	Normal, Hard, Single []RaidTicket
}

type RaidTicket struct {
	Item, Count uint32
}

func ImportRaidRecruitment(a *pvf.Archive, raid byte, town uint32) (RaidRecruitment, error) {
	var rule RaidRecruitment
	index, err := ordinaryIndexedPaths(a, "etc/raid/raid.lst")
	if err != nil {
		return rule, err
	}
	s, err := ResolveScript(a, index[uint32(raid)])
	if err != nil {
		return rule, err
	}
	room := section(s.Cells, "[waiting room]")
	if len(room) != 2 || room[0].Type != 0 || uint32(room[0].Value) != town || room[1].Type != 0 || room[1].Value != 2 {
		return rule, fmt.Errorf("raid %d waiting room does not match town %d", raid, town)
	}
	limit := func(tag string, divisor int32) byte {
		v := section(s.Cells, tag)
		if len(v) != 1 || v[0].Type != 0 || v[0].Value < divisor || v[0].Value > 8*divisor || v[0].Value%divisor != 0 {
			return 0
		}
		return byte(v[0].Value / divisor)
	}
	switch raid {
	case 2:
		rule.Parties = limit("[fiendwar member max]", 1)
	case 3:
		rule.Parties = limit("[raid member max]", 4)
	default:
		rule.Parties = limit("[raid party max]", 1)
	}
	if section(s.Cells, "[hard raid party max]") != nil {
		rule.HardParties = limit("[hard raid party max]", 1)
	} else {
		rule.HardParties = rule.Parties
	}
	if rule.Parties == 0 || rule.HardParties == 0 {
		return RaidRecruitment{}, fmt.Errorf("invalid raid %d party limit", raid)
	}
	for tag, target := range map[string]*[]RaidTicket{
		"[entry cost]": &rule.Normal, "[hard entry cost]": &rule.Hard, "[single entry cost]": &rule.Single,
	} {
		cells := section(s.Cells, tag)
		for len(cells) != 0 {
			if len(cells) < 2 || cells[0].Type != 0 || cells[1].Type != 0 || cells[0].Value <= 0 || cells[1].Value <= 0 {
				return RaidRecruitment{}, fmt.Errorf("invalid raid %d %s", raid, tag)
			}
			*target = append(*target, RaidTicket{uint32(cells[0].Value), uint32(cells[1].Value)})
			cells = cells[2:]
		}
	}
	rule.Raid = raid
	return rule, nil
}
