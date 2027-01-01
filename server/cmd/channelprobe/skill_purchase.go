package main

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
)

func purchaseSkillPlan(store *characters.Store, r characters.Role, c catalog.Starter, g catalog.Gameplay, h catalog.Hotbar, current [2][]gamewire.Skill, b []byte, baseline ...[]byte) ([2][]gamewire.Skill, []entryPacket, error) {
	return skillPagePlan(29, store, r, c, g, h, current, b, baseline...)
}

func skillPagePlan(op uint16, store *characters.Store, r characters.Role, c catalog.Starter, g catalog.Gameplay, h catalog.Hotbar, current [2][]gamewire.Skill, b []byte, baseline ...[]byte) ([2][]gamewire.Skill, []entryPacket, error) {
	var request characters.SkillPurchase
	var e error
	switch op {
	case 29:
		request, e = characters.DecodeSkillPurchase(b)
	case 483:
		request, e = characters.DecodeSkillReset(b)
	default:
		return current, nil, fmt.Errorf("invalid skill command %d", op)
	}
	if e != nil {
		return current, nil, e
	}
	return applySkillRequest(op, b[0], request, store, r, c, g, h, current, baseline...)
}

func applySkillRequest(op uint16, page byte, request characters.SkillPurchase, store *characters.Store, r characters.Role, c catalog.Starter, g catalog.Gameplay, h catalog.Hotbar, current [2][]gamewire.Skill, baseline ...[]byte) ([2][]gamewire.Skill, []entryPacket, error) {
	if c.Source.Checksum != g.Source.Checksum {
		return current, nil, fmt.Errorf("skill source mismatch")
	}
	ctx := context.Background()
	state, e := store.EnsureInitial(ctx, r, c)
	if e != nil {
		return current, nil, e
	}
	p, e := c.Profession(r.Profession)
	if e != nil {
		return current, nil, e
	}
	baseTrees, e := skillTreesForRole(r, p, state, h, characters.SkillLayout{})
	if e != nil {
		return current, nil, e
	}
	base := [2]map[uint16]byte{{}, {}}
	for tree, skills := range baseTrees {
		for _, sk := range skills {
			base[tree][sk.ID] = sk.Level
		}
	}
	commands, e := store.SkillCommands(ctx, r.ID)
	if e != nil {
		return current, nil, e
	}
	xp, e := store.TotalExperience(ctx, r.ID)
	if e != nil {
		return current, nil, e
	}
	level := g.Level(xp)
	var detail []byte
	if len(baseline) != 0 && gamewire.IsEntry565ActorDetail(baseline[0]) {
		detail = bytes.Clone(baseline[0])
	}
	var next [2][]gamewire.Skill
	var packets []entryPacket
	preview := func(learned [2][]characters.LearnedSkill, points [2]uint16, options [2]characters.SkillOptions) (characters.SkillLayout, error) {
		state.Learned = learned
		state.RemainingSP = points
		layout := storedSkillLayout(current)
		if request.Reset {
			layout[request.Tree] = nil
		}
		// A newly learned tree-zero active skill enters the first free current-CN
		// shortcut slot. The client uses 0..5 for the primary row and 198..203 for
		// its extension row; 6..197 are grouped skill-tree slots. Existing learned
		// ranks and every user-moved slot keep their saved placement.
		usedShortcut := map[uint16]bool{}
		known := map[uint16]bool{}
		for _, skill := range current[request.Tree] {
			known[skill.ID] = true
			if isSkillShortcutSlot(skill.Slot) {
				usedShortcut[skill.Slot] = true
			}
		}
		for _, change := range request.Changes {
			if request.Tree != 0 || change.Decrease || known[change.ID] || !p.SkillIsActive(change.ID) {
				continue
			}
			for _, slot := range skillShortcutSlots() {
				if !usedShortcut[slot] {
					layout[request.Tree][change.ID] = slot
					usedShortcut[slot] = true
					break
				}
			}
		}
		var err error
		next, err = skillTreesForRole(r, p, state, h, layout)
		if err != nil {
			return characters.SkillLayout{}, err
		}
		if !request.Reset && len(request.Changes) == 0 {
			next = current
		}
		if detail != nil {
			if err = gamewire.SetActorDetailSkillOptions565(detail, options); err != nil {
				return characters.SkillLayout{}, err
			}
		}
		info, err := gamewire.SkillInfoWithCommands(level, next, points, options, p.SkillCommandsWithDefaults(commands))
		if err != nil {
			return characters.SkillLayout{}, err
		}
		ack := []byte{1, request.Tree, request.Mode, 0x9e, 0xe0, 0x81, 0x24, 0x3e}
		name := "skill_reset_ack"
		if !request.Reset {
			name = "skill_purchase_ack"
			ack, err = skillPurchaseAck(page, request, points, next, options, current)
			if err != nil {
				return characters.SkillLayout{}, err
			}
		}
		packets = []entryPacket{{name, 1, op, ack}, {"learned_skills_updated", 0, 19, info}, {"skill_points_updated", 0, 37, gamewire.ExperiencePoints(level, xp, points)}}
		return storedSkillLayout(next), nil
	}
	if _, _, e = store.ApplySkillPage(ctx, r.ID, request, p, base, g, preview); e != nil {
		return current, nil, e
	}
	if detail != nil {
		copy(baseline[0], detail)
	}
	return next, packets, nil
}

func skillPurchaseAck(page byte, request characters.SkillPurchase, points [2]uint16, next [2][]gamewire.Skill, options [2]characters.SkillOptions, current [2][]gamewire.Skill) ([]byte, error) {
	ack := []byte{1, page}
	ack = binary.LittleEndian.AppendUint16(ack, points[request.Tree])
	ack = binary.LittleEndian.AppendUint16(ack, 0)
	ack = append(ack, byte(len(request.Changes)))
	for _, change := range request.Changes {
		slot := byte(255)
		rank := byte(0)
		for _, sk := range next[request.Tree] {
			if sk.ID == change.ID {
				slot = byte(sk.Slot)
				rank = sk.Level
				break
			}
		}
		if rank == 0 {
			// The client clears the slot that held the last rank.
			for _, sk := range current[request.Tree] {
				if sk.ID == change.ID {
					slot = byte(sk.Slot)
					break
				}
			}
		}
		ack = append(ack, slot)
		ack = binary.LittleEndian.AppendUint16(ack, change.ID)
		ack = append(ack, rank, 0)
	}
	// Both presence flags are required, including for a plain SP change.
	// Only return sections submitted by this request, using committed values.
	changed := options[request.Tree]
	if request.Enhancement == nil {
		changed.Enhancement = nil
	}
	if request.Evolution == nil {
		changed.Evolution = nil
	}
	return gamewire.AppendSkillPurchaseOptions(ack, request.FinalMode, changed)
}
