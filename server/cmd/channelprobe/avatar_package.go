package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

const avatarCeraPackage = "[cera package]"

var (
	errAvatarPackageJob    = errors.New("结婚礼服与当前角色职业不符，请使用对应职业开启。礼包已保留。")
	errAvatarPackageOption = errors.New("装扮属性与礼包不符，请重新选择。礼包已保留。")
)

type avatarPackageSource struct {
	selectionSource
	starter catalog.Starter
	role    characters.Role
}

// CeraPackageCn115: source slot, choice count, repeated (item ID, ability
// index) and zero padding. The client never decides which pieces are given.
func package510Choices(p []byte) (map[uint32]uint16, error) {
	if len(p) < 8 {
		return nil, errPackage510Slot
	}
	end := 3 + int(p[2])*5
	if len(p) != (end+7)&^7 {
		return nil, errPackage510Slot
	}
	for _, b := range p[end:] {
		if b != 0 {
			return nil, errPackage510Slot
		}
	}
	options := make(map[uint32]uint16, p[2])
	for at := 3; at < end; at += 5 {
		id := binary.LittleEndian.Uint32(p[at:])
		if _, duplicate := options[id]; duplicate || id == 0 || id == ^uint32(0) {
			return nil, errAvatarPackageOption
		}
		options[id] = uint16(p[at+4])
	}
	return options, nil
}

func packageMatchesJob(s catalog.Script, tag, job string) bool {
	for _, cell := range catalog.SectionTokens(s, tag) {
		if cell.Type == 6 && cell.Text == job {
			return true
		}
	}
	return false
}

// Wedding packages have ten fixed, distinct parts. Validate the source
// and all choices before deducting the box or placing any item.
func (src avatarPackageSource) open(store *characters.Store, slot uint16, template uint32, choices map[uint32]uint16) ([]characters.BoosterGranted, error) {
	if !permanentItems || src.index == nil || src.equipment == nil || src.tickets == nil || !src.tickets.Source.PermanentItems {
		return nil, errPackage510Item
	}
	ctx := context.Background()
	box, ok := src.tickets.StackableDef(template)
	if !ok || box.Kind != avatarCeraPackage || !packageMatchesJob(box.Source, "[usable job]", "[all]") {
		return nil, errPackage510Item
	}
	if err := src.check(ctx, box); err != nil {
		return nil, err
	}
	p, err := src.starter.Profession(src.role.Profession)
	if err != nil || !packageMatchesJob(box.Source, "[suitable job]", p.Job) {
		return nil, errAvatarPackageJob
	}
	rewards, err := ceraPackageEntries(ctx, src.index, template)
	if err != nil {
		return nil, err
	}
	maxLevel, err := verifyCeraPackage(box.Source, rewards)
	if err != nil {
		return nil, err
	}
	if len(rewards) != 10 || int32(src.role.Level) < box.MinimumLevel || maxLevel != 0 && uint32(src.role.Level) > maxLevel {
		return nil, errPackage510Item
	}
	seen := map[byte]bool{}
	matched := 0
	for i := range rewards {
		r := &rewards[i]
		item, known := src.equipment.Item(r.Template)
		part, supported := avatarPartKinds[item.Kind]
		if !known || item.Stackable || !supported || part == 9 || part > 10 || seen[part] || r.Count != 1 {
			return nil, errPackage510Item
		}
		if err = src.check(ctx, item); err != nil {
			return nil, err
		}
		if !packageMatchesJob(item.Source, "[usable job]", p.Job) {
			return nil, errAvatarPackageJob
		}
		seen[part] = true
		opts, err := src.equipment.AvatarOptions(item)
		if err != nil || len(opts) == 0 {
			return nil, fmt.Errorf("unknown avatar options for %d", item.ID)
		}
		option, explicit := choices[r.Template]
		if explicit {
			if !slices.Contains(opts, option) {
				return nil, errAvatarPackageOption
			}
			matched++
		} else {
			// CN uses the first valid script option for unselected parts.
			// It can be non-zero, particularly for coats.
			option = opts[0]
		}
		r.Avatar, r.Durability = true, option
	}
	if matched != len(choices) {
		return nil, errAvatarPackageOption
	}
	_, grants, err := store.UseBooster(ctx, characters.BoosterUse{
		Role: src.role.ID, Slot: slot, Template: template, Count: 1,
		Origin: fmt.Sprintf("avatar-package:%d:%d", src.role.ID, time.Now().UnixNano()), Rewards: rewards,
	})
	return grants, err
}
