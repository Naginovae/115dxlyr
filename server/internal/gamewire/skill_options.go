package gamewire

import (
	"encoding/binary"
	"fmt"
)

func validateSkillOptions(o SkillOptions) error {
	if o.Points > 5 || o.Enhancement != nil && len(o.Enhancement) != 21 || o.Evolution != nil && len(o.Evolution) != 40 {
		return fmt.Errorf("invalid CN skill options")
	}
	return nil
}

// A plain rank change still has two explicit zero section flags.
// Do not pad between the flags and the variable-length sections.
func AppendSkillPurchaseOptions(body []byte, automatic byte, o SkillOptions) ([]byte, error) {
	if err := validateSkillOptions(o); err != nil {
		return nil, err
	}
	body = append(body, automatic)
	if o.Enhancement == nil {
		body = append(body, 0)
	} else {
		body = append(body, 1)
		body = append(body, o.Enhancement...)
	}
	if o.Evolution == nil {
		body = append(body, 0)
	} else {
		body = append(body, 1)
		body = binary.LittleEndian.AppendUint32(body, o.Points)
		body = append(body, o.Evolution...)
	}
	return body, nil
}

// Actor details have two variable lists of 3-byte skills, each followed
// by exactly 3*6 + 5*7 bytes. The last byte of each request row belongs
// to the learning UI only. Keep the two pages independent during refresh.
func skillOptionSlices(tail []byte) ([2][]byte, error) {
	var rows [2][]byte
	cursor := 20 // 19 reserved bytes + active page
	for i := range rows {
		if cursor >= len(tail) {
			return rows, fmt.Errorf("truncated skill page")
		}
		cursor += 1 + 3*int(tail[cursor])
		if cursor+53 > len(tail) {
			return rows, fmt.Errorf("truncated skill options")
		}
		rows[i] = tail[cursor : cursor+53]
		cursor += 53
	}
	return rows, nil
}

func SetActorDetailSkillOptions565(base []byte, options [2]SkillOptions) error {
	if len(base) != actorDetail565Len || !IsEntry565ActorDetail(base) || base[ActorDetail565EquipmentOffset] != 0 {
		return fmt.Errorf("skill options require an empty-equipment actor detail baseline")
	}
	rows, err := skillOptionSlices(base[actorDetail565AfterEquipmentOffset:])
	if err != nil {
		return err
	}
	for _, o := range options {
		if err := validateSkillOptions(o); err != nil {
			return err
		}
	}
	for i, o := range options {
		row := rows[i]
		clear(row)
		for j := 0; j < len(o.Enhancement)/7; j++ {
			copy(row[j*6:], o.Enhancement[j*7:j*7+6])
		}
		for j := 0; j < len(o.Evolution)/8; j++ {
			copy(row[18+j*7:], o.Evolution[j*8:j*8+7])
		}
	}
	return nil
}
