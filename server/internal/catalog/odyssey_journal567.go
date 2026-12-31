package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"slices"
)

// The journal owns the town landing points and chapter rewards. Its order
// controls which nodes may be visited, independently of character experience.
type OdysseyJournal567 struct {
	Nodes    []OdysseyNode567
	Chapters []OdysseyChapter567
	Gifts    map[uint32]OdysseyItem
	MaxLevel byte
}
type OdysseyNode567 struct {
	Town, Area uint32
	X, Y       uint16
	Dungeons   []uint32
}
type OdysseyChapter567 struct {
	Final uint32
	Gifts []OdysseyGift567
}
type OdysseyGift567 struct{ Item, Count uint32 }

func LoadOdysseyJournal567(a *pvf.Archive, rules Odyssey) (*OdysseyJournal567, error) {
	if a == nil || a.Snapshot().Checksum != rules.Source.Checksum {
		return nil, fmt.Errorf("odyssey journal source mismatch")
	}
	t, err := a.Tokens("contents/2026/aradodyssey/etc/aradodysseyjournal.cos")
	if err != nil {
		return nil, err
	}
	j := &OdysseyJournal567{}
	seen := map[uint32]bool{}
	giftDefs := Odyssey{}
	for _, v := range rules.GrowUpLevelOnClear {
		if v.Level > 255 {
			return nil, fmt.Errorf("invalid Odyssey level %d", v.Level)
		}
		j.MaxLevel = max(j.MaxLevel, byte(v.Level))
	}
	var ch *OdysseyChapter567
	var node *OdysseyNode567
	number := func(i int) int32 {
		if i >= len(t) || t[i].Type != 0 {
			return -1
		}
		return t[i].Value
	}
	for i := 0; i < len(t); i++ {
		if t[i].Type != 3 {
			continue
		}
		switch t[i].Text {
		case "[chapter]":
			j.Chapters = append(j.Chapters, OdysseyChapter567{})
			ch = &j.Chapters[len(j.Chapters)-1]
		case "[reward]":
			if ch == nil {
				return nil, fmt.Errorf("reward outside Odyssey chapter")
			}
			i++
			for ; i < len(t) && t[i].Text != "[/reward]"; i += 2 {
				id, n := number(i), number(i+1)
				if id <= 0 || n <= 0 {
					return nil, fmt.Errorf("invalid Odyssey reward at %d", i)
				}
				ch.Gifts = append(ch.Gifts, OdysseyGift567{uint32(id), uint32(n)})
				giftDefs.CreateReward = append(giftDefs.CreateReward, uint32(id))
			}
		case "[node]":
			if ch == nil || node != nil {
				return nil, fmt.Errorf("invalid Odyssey node")
			}
			j.Nodes = append(j.Nodes, OdysseyNode567{})
			node = &j.Nodes[len(j.Nodes)-1]
		case "[teleport info]":
			town, area, x, y := number(i+1), number(i+2), number(i+3), number(i+4)
			if node == nil || town <= 0 || area < 0 || x < 0 || x > 65535 || y < 0 || y > 65535 {
				return nil, fmt.Errorf("invalid Odyssey landing")
			}
			node.Town, node.Area, node.X, node.Y = uint32(town), uint32(area), uint16(x), uint16(y)
		case "[index]":
			id := uint32(number(i + 1))
			if node == nil || seen[id] || !rules.IsOdysseyDungeon(id) {
				return nil, fmt.Errorf("invalid Odyssey journal dungeon %d", id)
			}
			node.Dungeons = append(node.Dungeons, id)
			seen[id] = true
			ch.Final = id
		case "[/node]":
			if node == nil || len(node.Dungeons) == 0 || node.Town == 0 {
				return nil, fmt.Errorf("empty Odyssey node")
			}
			node = nil
		}
	}
	if node != nil || len(seen) != len(rules.DungeonByLevel) || len(seen) == 0 || len(seen) > 70 || j.MaxLevel == 0 {
		return nil, fmt.Errorf("inconsistent Odyssey journal and dungeon catalog")
	}
	if err := resolveOdysseyRewardItems(a, &giftDefs); err != nil {
		return nil, err
	}
	j.Gifts = giftDefs.RewardItems
	for k, v := range rules.RewardItems {
		j.Gifts[k] = v
	}
	for _, c := range j.Chapters {
		if c.Final == 0 || len(c.Gifts) == 0 {
			return nil, fmt.Errorf("incomplete Odyssey chapter")
		}
		for _, g := range c.Gifts {
			if !j.Gifts[g.Item].Stackable {
				return nil, fmt.Errorf("unsupported Odyssey chapter item %d", g.Item)
			}
		}
	}
	return j, nil
}

// A completed node remains available for replays. The next node opens when
// the preceding node's last missing dungeon is recorded.
func (j *OdysseyJournal567) Destination(town, area uint32, done []uint32) (OdysseyNode567, bool, bool) {
	open := true
	for _, n := range j.Nodes {
		if n.Town == town && n.Area == area {
			return n, true, open
		}
		for _, d := range n.Dungeons {
			if !slices.Contains(done, d) {
				open = false
			}
		}
	}
	return OdysseyNode567{}, false, false
}
