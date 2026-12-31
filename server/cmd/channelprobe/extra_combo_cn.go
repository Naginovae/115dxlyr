package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func hasComboSkillCN(tree []gamewire.Skill, id uint16) bool {
	return slices.ContainsFunc(tree, func(sk gamewire.Skill) bool { return sk.ID == id && sk.Level > 0 })
}

// Skill 452 is the stock skill preset. The external CNCP extension for
// skills 453..460 is not part of C2347 and is absent from the local catalog.
func validatePresetCN(p catalog.Profession, trees [2][]gamewire.Skill, preset []byte) error {
	if len(preset) != 14 || !p.SkillIsActive(452) ||
		!hasComboSkillCN(trees[0], 452) && !hasComboSkillCN(trees[1], 452) {
		return fmt.Errorf("skill preset not available")
	}
	for i := 2; i < 10; i += 2 {
		id := binary.LittleEndian.Uint16(preset[i:])
		if id == 0xffff {
			continue
		}
		if id == 0 || id > 32767 || id >= 452 && id <= 460 || !p.SkillIsActive(id) {
			return fmt.Errorf("invalid preset skill %d", id)
		}
	}
	return nil
}

func isComboSlotCN(p catalog.Profession, id uint16) bool {
	for _, token := range p.SkillDefinitions[id].Cells {
		if token.Type == 3 && token.Text == "[combo set]" {
			return true
		}
	}
	return false
}

// A stale, unlearned, passive, recursive or repeated link is stripped and
// reported back. An unknown skill or unowned slot invalidates the whole edit.
func filterComboPageCN(p catalog.Profession, tree []gamewire.Skill, cells []gamewire.ComboCellCN) (bool, error) {
	known, slots := map[uint16]bool{}, map[uint16]bool{}
	for _, skill := range tree {
		if skill.Level > 0 {
			known[skill.ID] = true
			if isComboSlotCN(p, skill.ID) {
				slots[skill.ID] = true
			}
		}
	}
	if len(slots) == 0 || len(cells) > len(slots) {
		return false, fmt.Errorf("combo page not available")
	}
	used := map[uint16]bool{}
	changed := false
	for i, cell := range cells {
		if !slots[cell.Slot] {
			return false, fmt.Errorf("unavailable combo slot %d", cell.Slot)
		}
		links := cell.Chain[:0]
		for _, id := range cell.Chain {
			if _, ok := p.SkillDefinitions[id]; !ok {
				return false, fmt.Errorf("unknown combo skill %d", id)
			}
			if !known[id] || !p.SkillIsActive(id) || slots[id] || used[id] {
				changed = true
				continue
			}
			links = append(links, id)
			used[id] = true
		}
		cells[i].Chain = links
	}
	slices.SortFunc(cells, func(a, b gamewire.ComboCellCN) int { return int(a.Slot) - int(b.Slot) })
	return changed, nil
}

func saveComboCN(store *characters.Store, role characters.Role, starter catalog.Starter, trees [2][]gamewire.Skill, op uint16, body []byte) (bool, error) {
	p, err := starter.Profession(role.Profession)
	if err != nil {
		return false, err
	}
	if op == 2347 {
		preset, err := gamewire.DecodeComboPresetCN(body)
		if err != nil {
			return false, err
		}
		if err = validatePresetCN(p, trees, preset); err != nil {
			return false, err
		}
		return false, store.SaveComboCN(context.Background(), role, starter.Source.Checksum, characters.SharedPresetCN, preset)
	}
	page, cells, err := gamewire.DecodeComboPageCN(op, body)
	if err != nil {
		return false, err
	}
	changed, err := filterComboPageCN(p, trees[page], cells)
	if err != nil {
		return false, err
	}
	encoded := gamewire.EncodeComboPageCN(page, cells)
	encoded = append(encoded, make([]byte, -len(encoded)&3)...)
	return changed, store.SaveComboCN(context.Background(), role, starter.Source.Checksum, int(page), encoded)
}

func restoreCombosCN(store *characters.Store, role characters.Role, starter catalog.Starter, trees [2][]gamewire.Skill) ([]gamewire.RaidPacket, error) {
	saved, err := store.LoadCombosCN(context.Background(), role, starter.Source.Checksum)
	if err != nil {
		return nil, err
	}
	p, err := starter.Profession(role.Profession)
	if err != nil {
		return nil, err
	}
	var result []gamewire.RaidPacket
	if preset := saved[characters.SharedPresetCN]; preset != nil {
		if err = validatePresetCN(p, trees, preset); err != nil {
			return nil, err
		}
		body, err := gamewire.ComboPresetSnapshotCN(preset)
		if err != nil {
			return nil, err
		}
		result = append(result, gamewire.RaidPacket{ID: 2758, Body: body})
	}
	body := []byte{0, 0}
	for _, raw := range saved[:2] {
		if raw == nil {
			continue
		}
		page, cells, err := gamewire.DecodeComboPageCN(500, raw)
		if err != nil {
			return nil, err
		}
		if _, err := filterComboPageCN(p, trees[page], cells); err != nil {
			return nil, err
		}
		body[1]++
		body = append(body, gamewire.EncodeComboPageCN(page, cells)...)
	}
	if body[1] != 0 {
		result = append(result, gamewire.RaidPacket{ID: 433, Body: body})
	}
	return result, nil
}

// Return the acknowledgement even on a validation error. Failed Dark Knight
// edits get the last committed page state, just like sanitized saves.
func handleComboCN(store *characters.Store, role characters.Role, starter catalog.Starter, trees [2][]gamewire.Skill, op uint16, body []byte) ([]gamewire.RaidPacket, error) {
	changed, err := saveComboCN(store, role, starter, trees, op, body)
	reply := []gamewire.RaidPacket{{Kind: 1, ID: op, Body: []byte{1}}}
	if err != nil {
		reply[0].Body[0] = 0
	}
	if (op == 500 || op == 502) && (changed || err != nil) {
		packets, restoreErr := restoreCombosCN(store, role, starter, trees)
		if restoreErr != nil {
			return reply, restoreErr
		}
		reply = append(reply, packets...)
	}
	return reply, err
}
