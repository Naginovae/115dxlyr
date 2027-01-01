package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"strings"
)

var buffAvatarSlots = map[string]byte{"[hat avatar]": 0, "[hair avatar]": 1, "[face avatar]": 2, "[coat avatar]": 3, "[pants avatar]": 4, "[shoes avatar]": 5, "[breast avatar]": 6, "[waist avatar]": 7, "[skin avatar]": 8, "[aurora avatar]": 9, "[weapon avatar]": 10}

func makeBuffPolicy(r characters.Role, prof catalog.Profession, tree []gamewire.Skill, c *catalog.BuffSwapCatalog, lookup func(uint32) (catalog.Item, bool)) characters.BuffSwapPolicy {
	return characters.BuffSwapPolicy{
		Skill: func(skill uint16) bool {
			if !c.Supports(prof.Job, r.Growth, skill) {
				return false
			}
			if skill == 0 {
				return true
			}
			for _, s := range tree {
				if s.ID == skill && s.Level > 0 {
					return true
				}
			}
			return false
		},
		Item: func(skill uint16, target byte, i characters.Item, flags byte, cap uint16) bool {
			if target > 26 || target == 11 || i.ID == 0 || i.Quantity != 0 || !characters.EquipmentSlotUnlocked(flags, uint16(target)) {
				return false
			}
			if len(i.State) != 0 && (len(i.State) != 212 || binary.LittleEndian.Uint32(i.State[2:6]) != i.Template) {
				return false
			}
			d, ok := lookup(i.Template)
			if !ok || d.Stackable || c.Locked(prof.Job, r.Growth, r.Awakening, skill, d.Kind) {
				return false
			}
			correction := int32(0)
			cc := catalog.SectionTokens(d.Source, "[correction equipped level]")
			if len(cc) > 0 {
				if len(cc) != 1 || cc[0].Type != 0 {
					return false
				}
				correction = cc[0].Value
			}
			if int64(r.Level) < int64(d.MinimumLevel)+int64(correction) {
				return false
			}
			if !packageMatchesJob(d.Source, "[usable job]", prof.Job) && !packageMatchesJob(d.Source, "[usable job]", "[all]") {
				return false
			}
			body, ordinary := characters.BodySlots[d.Kind]
			avatar, appearance := buffAvatarSlots[d.Kind]
			creature := d.Kind == "[creature]"
			if ordinary && uint16(target) != body || appearance && target != avatar || creature && target != 26 || !ordinary && !appearance && !creature {
				return false
			}
			switch i.Space {
			case 0:
				return ordinary && i.Slot >= 3
			case 1:
				return appearance && i.Slot < 300
			case 2:
				return ordinary && i.Slot < cap
			case 3:
				return i.Slot == uint16(target)
			case 7:
				return creature && !strings.HasPrefix(d.Kind, "[artifact")
			}
			return false
		},
	}
}
