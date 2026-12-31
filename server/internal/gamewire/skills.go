package gamewire

import (
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
)

type Skill struct {
	ID    uint16 `json:"id"`
	Level byte   `json:"level"`
	Slot  uint16 `json:"slot"`
}

// Current CN NOTI19 -> 14573ce80 consumes length-prefixed protobuf.
// Generated serializers: 1401fdde0 (level/trees), 1401fe150 (SP,TP,
// skills and optional advanced records), 1401fdf00 (slot,ID,rank).
// No advanced-skill records are supplied for an unadvanced level-one role.
func SkillInfo(level byte, trees [2][]Skill, pointsets ...[2]uint16) ([]byte, error) {
	var points [2]uint16
	if len(pointsets) > 0 {
		points = pointsets[0]
	}
	return SkillInfoWithOptions(level, trees, points, [2]SkillOptions{})
}

type SkillOptions = characters.SkillOptions

func SkillInfoWithOptions(level byte, trees [2][]Skill, points [2]uint16, options [2]SkillOptions) ([]byte, error) {
	return SkillInfoWithCommands(level, trees, points, options, nil)
}

// SkillInfoWithCommands sends N19 with the same per-skill commands on both
// pages. Each input token is an individual field 4 varint in the skill row.
func SkillInfoWithCommands(level byte, trees [2][]Skill, points [2]uint16, options [2]SkillOptions, commands map[uint16][]byte) ([]byte, error) {
	if level == 0 {
		return nil, fmt.Errorf("zero character level")
	}
	field := func(p []byte, tag byte, v uint64) []byte { return binary.AppendUvarint(append(p, tag), v) }
	body := field(nil, 8, uint64(level))
	for index, skills := range trees {
		if len(skills) > 255 {
			return nil, fmt.Errorf("too many skills")
		}
		tree := field(nil, 8, uint64(points[index]))
		tree = field(tree, 16, 0)
		option := options[index]
		if err := validateSkillOptions(option); err != nil {
			return nil, err
		}
		ids := map[uint16]bool{}
		slots := map[uint16]bool{}
		for _, s := range skills {
			if s.ID == 0 || s.Level == 0 || s.Slot > 254 || ids[s.ID] || slots[s.Slot] {
				return nil, fmt.Errorf("invalid/duplicate learned skill")
			}
			ids[s.ID] = true
			slots[s.Slot] = true
			row := SkillRow(s)
			for _, token := range commands[s.ID] {
				row = field(row, 32, uint64(token))
			}
			tree = field(tree, 26, uint64(len(row)))
			tree = append(tree, row...)
		}
		tree = field(tree, 32, uint64(option.Points))
		// NOTI19 represents each breakthrough as (slot,id,choice)
		// and each evolution as (id,choice,flags).
		for i := 0; i < len(option.Enhancement); i += 7 {
			r := option.Enhancement[i:]
			row := field(nil, 8, uint64(i/7))
			row = field(row, 16, uint64(binary.LittleEndian.Uint16(r)))
			row = field(row, 24, uint64(binary.LittleEndian.Uint32(r[2:])))
			tree = field(tree, 42, uint64(len(row)))
			tree = append(tree, row...)
		}
		for i := 0; i < len(option.Evolution); i += 8 {
			r := option.Evolution[i:]
			row := field(nil, 8, uint64(binary.LittleEndian.Uint16(r)))
			row = field(row, 16, uint64(binary.LittleEndian.Uint32(r[2:])))
			row = field(row, 24, uint64(r[6]))
			tree = field(tree, 50, uint64(len(row)))
			tree = append(tree, row...)
		}
		body = field(body, 18, uint64(len(tree)))
		body = append(body, tree...)
	}
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(body))), body...), nil
}
func SkillRow(s Skill) []byte {
	b := binary.AppendUvarint([]byte{8}, uint64(s.Slot))
	b = binary.AppendUvarint(append(b, 16), uint64(s.ID))
	return binary.AppendUvarint(append(b, 24), uint64(s.Level))
}
