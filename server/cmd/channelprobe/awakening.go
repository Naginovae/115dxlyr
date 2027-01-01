package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

const awakeningCommand uint16 = 2177

// The CN request includes a skill page selector (FF in the observed
// request), a 32-bit target stage and three trailing zeroes.
func awakeningTarget(body []byte) (byte, error) {
	if len(body) != 8 || body[5] != 0 || body[6] != 0 || body[7] != 0 {
		return 0, fmt.Errorf("invalid awakening request")
	}
	stage := binary.LittleEndian.Uint32(body[1:])
	if stage < 1 || stage > 3 {
		return 0, fmt.Errorf("invalid awakening target %d", stage)
	}
	return byte(stage), nil
}

type awakeningUpdate struct {
	role     characters.Role
	baseline []byte
	trees    [2][]gamewire.Skill
	packets  []entryPacket
}

// Prepare the complete in-town refresh before committing. A character with
// missing skill or appearance data must not be left in an unusable stage.
func prepareAwakening(store *characters.Store, r characters.Role, starter catalog.Starter, gp catalog.Gameplay, hotbar catalog.Hotbar, base []byte) (awakeningUpdate, error) {
	var empty awakeningUpdate
	ctx := context.Background()
	items, err := store.Items(ctx, r.ID)
	if err != nil {
		return empty, err
	}
	identity, err := gamewire.UserInfoBasic565WithEquipment(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level, validatedMigratedLooks(items))
	if err != nil {
		return empty, err
	}
	base = bytes.Clone(base)
	var points [2]uint16
	trees, skills, err := loadRoleSkillSnapshot(store, r, starter, gp, hotbar, &points, base)
	if err != nil {
		return empty, err
	}
	xp, err := store.TotalExperience(ctx, r.ID)
	if err != nil {
		return empty, err
	}
	detail, err := equipmentDetailBody(base, r.ID, items, trees, xp)
	if err != nil {
		return empty, err
	}
	update := awakeningUpdate{role: r, baseline: base, trees: trees, packets: []entryPacket{
		{"awakening_identity", 0, 2, identity},
		{"awakening_skills", 0, 19, skills},
		{"awakening_detail", 0, 2, detail},
		{"awakening_ack", 1, awakeningCommand, []byte{1, 0, 0, 0, 0, 0, 0, 0}},
	}}
	// A character advanced directly from the tutorial can still have
	// its level-2 N37. Use the same post-refund SP snapshot as N19.
	if store.SkillEnhancement567Enabled() && r.Awakening == 3 {
		update.packets = append(update.packets, entryPacket{"awakening_points", 0, 37,
			gamewire.ExperiencePoints(r.Level, xp, points)})
	}
	return update, nil
}

func awakenInTown(store *characters.Store, role characters.Role, starter catalog.Starter, qc *catalog.QuestCatalog, gp catalog.Gameplay, hotbar catalog.Hotbar, base, body []byte) (awakeningUpdate, error) {
	var empty awakeningUpdate
	target, err := awakeningTarget(body)
	if err != nil {
		return empty, err
	}
	p, err := starter.Profession(role.Profession)
	if err != nil {
		return empty, err
	}
	candidate := role
	if p.SupportsAwakening(role.Growth, target) && target == role.Awakening+1 {
		candidate.Awakening = target
	}
	update, err := prepareAwakening(store, candidate, starter, gp, hotbar, base)
	if err != nil {
		return empty, err
	}
	saved, err := store.Awaken(context.Background(), role.ID, target, &starter, qc)
	if err != nil {
		return empty, err
	}
	// The database is authoritative on duplicates and concurrent sessions.
	if saved.Awakening != candidate.Awakening || saved.Level != candidate.Level {
		role.Awakening, role.Level = saved.Awakening, saved.Level
		return prepareAwakening(store, role, starter, gp, hotbar, base)
	}
	return update, nil
}
