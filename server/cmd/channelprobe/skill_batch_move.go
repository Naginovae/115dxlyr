package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
)

// C2179 applies the automatic preset's slot exchanges in order. Either end
// can be empty. A later invalid move must leave the entire live page intact.
func moveSkillBatch(p catalog.Profession, current [2][]gamewire.Skill, b []byte) ([2][]gamewire.Skill, []byte, error) {
	if len(b) < 6 || b[0] > 1 || b[1] == 0 {
		return current, nil, fmt.Errorf("invalid skill batch header")
	}
	page, end := b[0], 2+2*int(b[1])
	if len(b) < end+4 || len(b) > end+4+15 || binary.LittleEndian.Uint32(b[end:]) != ^uint32(0) || len(bytes.TrimRight(b[end+4:], "\x00")) != 0 {
		return current, nil, fmt.Errorf("invalid skill batch suffix")
	}
	var slots [204]*gamewire.Skill
	next := current
	next[page] = slices.Clone(current[page])
	for i := range next[page] {
		sk := &next[page][i]
		if sk.Slot >= uint16(len(slots)) || slots[sk.Slot] != nil {
			return current, nil, fmt.Errorf("invalid saved skill slot %d", sk.Slot)
		}
		slots[sk.Slot] = sk
	}
	// Auto layouts reserve all slots below the palette, including 6..13.
	blocked := func(sk *gamewire.Skill, dst byte) bool {
		return sk != nil && (dst < 14 || dst >= 198) && !p.SkillIsActive(sk.ID)
	}
	for i := 2; i < end; i += 2 {
		from, to := b[i], b[i+1]
		if int(from) >= len(slots) || int(to) >= len(slots) {
			return current, nil, fmt.Errorf("invalid skill batch slots %d/%d", from, to)
		}
		a, z := slots[from], slots[to]
		if a == nil && z == nil {
			return current, nil, fmt.Errorf("both skill slots %d/%d are empty", from, to)
		}
		if blocked(a, to) || blocked(z, from) {
			return current, nil, fmt.Errorf("passive skill cannot enter shortcut")
		}
		if a != nil {
			a.Slot = uint16(to)
		}
		if z != nil {
			z.Slot = uint16(from)
		}
		slots[from], slots[to] = z, a
	}
	// Success uses FF for page zero, echoes the count and pairs, and has
	// the five-byte CN batch trailer before the 16-byte alignment.
	ack := make([]byte, (1+end+5+15)&^15)
	ack[0] = 1
	copy(ack[1:], b[:end])
	if page == 0 {
		ack[1] = 0xff
	}
	copy(ack[1+end:], []byte{0xb9, 0x0e, 0xd3, 0xc5, 0x33})
	return next, ack, nil
}
