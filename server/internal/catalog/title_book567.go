package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

const TitleBookSpace567 = 100
const TitleBookStride567 = 4096

type TitleBookRules567 struct {
	Source    string
	ItemSlots map[uint32]uint16
	Wildcards map[uint16]bool
	Sizes     [5]uint16
}

func ImportTitleBook567(a *pvf.Archive) (TitleBookRules567, error) {
	r := TitleBookRules567{ItemSlots: map[uint32]uint16{}, Wildcards: map[uint16]bool{}}
	if a == nil {
		return r, fmt.Errorf("no title source")
	}
	r.Source = a.Snapshot().Checksum
	s, e := ResolveScript(a, "etc/titlebook.etc")
	if e != nil {
		return r, e
	}
	cats := map[string]int{"general": 0, "specific": 1, "pvp": 2, "despair": 3, "event": 4}
	for i, c := range s.Cells {
		if c.Type != 3 || c.Text != "[title collection info]" {
			continue
		}
		if i+2 >= len(s.Cells) {
			return r, fmt.Errorf("short titlebook category")
		}
		cat, ok := cats[s.Cells[i+1].Text]
		if !ok || r.Sizes[cat] != 0 || s.Cells[i+2].Type != 0 || s.Cells[i+2].Value <= 0 || s.Cells[i+2].Value > 4096 {
			return r, fmt.Errorf("invalid titlebook category")
		}
		r.Sizes[cat] = uint16(s.Cells[i+2].Value)
		var nums []int32
		for j := i + 3; j < len(s.Cells) && s.Cells[j].Type != 3; j++ {
			if s.Cells[j].Type != 0 {
				return r, fmt.Errorf("invalid collection cell")
			}
			nums = append(nums, s.Cells[j].Value)
		}
		for k := 0; k < len(nums); {
			if k+2 > len(nums) {
				return r, fmt.Errorf("truncated collection")
			}
			index, flag := nums[k], nums[k+1]
			k += 2
			if index < 0 || index >= int32(r.Sizes[cat]) {
				return r, fmt.Errorf("invalid collection index")
			}
			if flag < 0 {
				continue
			}
			if k+2 > len(nums) {
				return r, fmt.Errorf("missing title group")
			}
			count := nums[k+1]
			k += 2
			if count < 0 || int(count) > len(nums)-k {
				return r, fmt.Errorf("invalid title group count")
			}
			slot := uint16(cat*TitleBookStride567) + uint16(index)
			for _, v := range nums[k : k+int(count)] {
				if v == -1 {
					r.Wildcards[slot] = true
				} else if v > 0 {
					if _, ok := r.ItemSlots[uint32(v)]; !ok {
						r.ItemSlots[uint32(v)] = slot
					}
				}
			}
			k += int(count)
		}
	}
	for _, n := range r.Sizes {
		if n == 0 {
			return r, fmt.Errorf("missing titlebook category")
		}
	}
	if len(r.ItemSlots) == 0 {
		return r, fmt.Errorf("no title mappings")
	}
	return r, nil
}
func (r TitleBookRules567) ValidSlot(slot uint16) bool {
	cat := int(slot / TitleBookStride567)
	return cat < 5 && slot%TitleBookStride567 < r.Sizes[cat]
}
func (r TitleBookRules567) Allows(template uint32, slot uint16) bool {
	if !r.ValidSlot(slot) {
		return false
	}
	if correct, ok := r.ItemSlots[template]; ok {
		return correct == slot
	}
	return r.Wildcards[slot]
}
