package characters

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

type bandBlock struct {
	Energy uint32
	Reward attendanceItem
}

type bandSpec struct {
	Id, Reset, WeeklyDay, Loops, RewardEvent int
	Mission                                  string
	Character                                bool
	Conditions                               [][]int
	Goal, RewardPoints                       uint32
}

type LocalBandPlan struct {
	Event      int
	LevelLimit byte
	Edition    string
	Specs      []bandSpec
	Town       struct {
		Event              int
		Edition, MailTitle string
		Villages           [][]bandBlock
		Sub                []bandBlock
	}
}

// The general spec catalog also contains entries that changed IDs in 56.5.
// Only the matched 388/2833 pair is used. Labyrinth and simulator objectives
// stay unearned until their own gameplay handlers can supply those actions.
func DecodeLocalBand(raw []byte, items *sql.DB) (*LocalBandPlan, error) {
	var all struct {
		Events []LocalBandPlan
		Town   json.RawMessage
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		return nil, err
	}
	var p *LocalBandPlan
	for i := range all.Events {
		if all.Events[i].Event == 388 {
			p = &all.Events[i]
			break
		}
	}
	if p == nil || len(all.Town) == 0 || string(all.Town) == "null" {
		return nil, nil
	}
	if err := json.Unmarshal(all.Town, &p.Town); err != nil {
		return nil, err
	}
	t := &p.Town
	if p.Edition == "" || t.Event != 2833 || t.Edition != "live/event/chn/2026/0910_wanderingbandtown/chn_wanderingbandtownevent.ctp" ||
		len(t.Villages) != 4 || len(t.Sub) == 0 || len(p.Specs) != 10 {
		return nil, errors.New("incompatible wandering band catalog")
	}
	for i, spec := range p.Specs {
		if i != spec.Id || spec.Goal == 0 || spec.Loops != 1 || spec.Character || spec.RewardEvent != 2833 ||
			spec.RewardPoints == 0 || spec.Reset != 1+i/5 || spec.WeeklyDay != 4 {
			return nil, fmt.Errorf("invalid band mission %d", i)
		}
		switch i % 5 {
		case 0:
			if spec.Mission != "daily login" {
				return nil, errors.New("wrong band login mission")
			}
		case 1:
			if spec.Mission != "affected by other event" || len(spec.Conditions) != 1 || !slices.Equal(spec.Conditions[0], []int{313, 1}) {
				return nil, errors.New("wrong band honey mission")
			}
		case 4:
			if spec.Mission != "complete spec" || len(spec.Conditions) != 4 {
				return nil, errors.New("wrong band completion mission")
			}
			for j, c := range spec.Conditions {
				if len(c) != 1 || c[0] != i-4+j {
					return nil, errors.New("unknown band prerequisite")
				}
			}
		}
	}
	for v := 0; v <= 4; v++ {
		blocks := t.Sub
		if v < 4 {
			blocks = t.Villages[v]
		}
		if len(blocks) == 0 {
			return nil, errors.New("empty band village")
		}
		for i := range blocks {
			if blocks[i].Energy == 0 {
				return nil, errors.New("missing band block cost")
			}
			if err := blocks[i].Reward.resolve(items); err != nil {
				return nil, err
			}
		}
	}
	return p, nil
}

type LocalBandState struct {
	Edition        string
	Day, Login     int64
	Progress       [10]uint32
	Collector      [10]int64
	Energy         uint32
	Unlocked       [4]uint32
	Village, Block int32
	Entered        bool
	SubRequests    map[string]uint32
}

func (s *LocalBandState) roll(p *LocalBandPlan, day int64, login, honey bool) error {
	edition := p.Edition + "|" + p.Town.Edition
	if s.Edition != edition {
		*s = LocalBandState{Edition: edition, Village: -1, Block: -1}
	}
	if s.Day > day {
		return errors.New("stale band clock")
	}
	for v, n := range s.Unlocked {
		if n > uint32(len(p.Town.Villages[v])) {
			return errors.New("invalid band progress")
		}
	}
	if day != s.Day {
		n := 5
		if day/7 != s.Day/7 {
			n = 10
		}
		clear(s.Progress[:n])
		clear(s.Collector[:n])
		s.Day = day
	}
	add := func(index int) {
		for _, i := range []int{index, index + 5} {
			if s.Progress[i] < p.Specs[i].Goal {
				s.Progress[i]++
			}
		}
	}
	if login && s.Login != day {
		add(0)
		s.Login = day
	}
	if honey {
		add(1)
	}
	return nil
}

func (s *LocalBandState) collect(p *LocalBandPlan, id uint32, role int64) bool {
	if id >= uint32(len(p.Specs)) {
		return false
	}
	if owner := s.Collector[id]; owner != 0 {
		return role == owner
	}
	spec := p.Specs[id]
	if s.Progress[id] < spec.Goal || spec.RewardPoints > ^uint32(0)-s.Energy {
		return false
	}
	s.Collector[id] = role
	s.Energy += spec.RewardPoints
	total := 4 + (int(id)/5)*5
	var count uint32
	for _, c := range p.Specs[total].Conditions {
		if s.Collector[c[0]] != 0 {
			count++
		}
	}
	s.Progress[total] = count
	return true
}

func (s *LocalBandState) exchange(p *LocalBandPlan, req LocalAttendanceAction) attendanceClaim {
	var no attendanceClaim
	v, b := req.Index, req.Confirm
	if v > 4 {
		return no
	}
	t := &p.Town
	blocks := t.Sub
	if v < 4 {
		blocks = t.Villages[v]
	} else {
		for i, count := range s.Unlocked {
			if count != uint32(len(t.Villages[i])) {
				return no
			}
		}
		if req.ExchangeKey == "" {
			return no
		}
	}
	if b >= uint32(len(blocks)) {
		return no
	}
	block := blocks[b]
	c := attendanceClaim{key: fmt.Sprintf("2833:%s:%d:%d", s.Edition, v, b), title: t.MailTitle, items: []attendanceItem{block.Reward}}
	if v < 4 {
		if b < s.Unlocked[v] {
			c.replay = true
			return c
		}
		if b != s.Unlocked[v] {
			return no
		}
	} else {
		c.key += ":" + req.ExchangeKey
		if previous, ok := s.SubRequests[req.ExchangeKey]; ok {
			if previous != b {
				return no
			}
			c.replay = true
			return c
		}
	}
	if s.Energy < block.Energy {
		return no
	}
	s.Energy -= block.Energy
	s.Village, s.Block, s.Entered = int32(v), int32(b), true
	if v < 4 {
		s.Unlocked[v]++
	} else {
		if s.SubRequests == nil {
			s.SubRequests = make(map[string]uint32)
		}
		s.SubRequests[req.ExchangeKey] = b
	}
	return c
}
