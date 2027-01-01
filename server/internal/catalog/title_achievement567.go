package catalog

import (
	"fmt"
	"strings"
)

// Count achievements and verified native condition achievements have separate rules.
type TitleAchievementRules567 struct {
	Source     string
	Counts     map[uint32]uint16
	Conditions map[uint32]TitleCondition567
}

// Limit includes the single, independently validated completion of a condition.
func (r TitleAchievementRules567) Limit(id uint32) (uint16, bool) {
	if _, ok := r.Conditions[id]; ok {
		return 1, true
	}
	v, ok := r.Counts[id]
	return v, ok
}

func BuildTitleAchievementRules567(q QuestCatalog, source string) (TitleAchievementRules567, error) {
	r := TitleAchievementRules567{Source: source, Counts: map[uint32]uint16{}, Conditions: map[uint32]TitleCondition567{}}
	if source == "" || q.Source.Checksum != source {
		return r, fmt.Errorf("title achievement source mismatch")
	}
	for id, v := range q.Quests {
		if id == 0 || id >= 65535 || v.Grade != "[title]" || !strings.HasPrefix(v.Script.Path, "n_quest/title/") {
			continue
		}
		if c, ok, err := titleCondition567(id, v); err != nil {
			return r, err
		} else if ok {
			r.Conditions[id] = c
			continue
		}
		tags := 0
		var count int32
		for i, c := range v.Script.Cells {
			if c.Type == 3 && c.Text == "[check count]" {
				tags++
				if i+1 < len(v.Script.Cells) && v.Script.Cells[i+1].Type == 0 {
					count = v.Script.Cells[i+1].Value
				}
			}
		}
		if tags == 1 && count > 0 && count <= 65535 {
			r.Counts[id] = uint16(count)
		}
	}
	if len(r.Counts) == 0 {
		return r, fmt.Errorf("title achievement source missing")
	}
	return r, nil
}
