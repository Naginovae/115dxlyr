package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
)

// This local adapter is intentionally NOT routed on current client. The
// 16 professions require the original authorized resource mod and matching
// runtime; the current native indexes expose only 452, not 453..460.
func validateExtraComboCNCP(p catalog.Profession, trees [2][]gamewire.Skill, r characters.ExtraComboPresetCNCP) error {
	if !r.Valid() || p.ID > 17 || p.ID == 9 || p.ID == 10 || !p.SkillIsActive(r.Skill) || !hasComboSkillCN(trees[r.Page], r.Skill) {
		return fmt.Errorf("extra combo is not owned by this profession/page")
	}
	for _, id := range r.Entries[:4] {
		if id == 65535 {
			continue
		}
		if id == 0 || id > 32767 || id >= 452 && id <= 460 || !p.SkillIsActive(id) {
			return fmt.Errorf("inactive or recursive combo entry")
		}
	}
	return nil
}
func handleExtraComboCNCP(store *characters.Store, r characters.Role, c catalog.Starter, trees [2][]gamewire.Skill, raw []byte) ([]byte, error) {
	if r.ID <= 0 || uint64(r.ID) > 4294967295 {
		return nil, fmt.Errorf("invalid selected combo owner")
	}
	p, err := c.Profession(r.Profession)
	if err != nil {
		return nil, err
	}
	records, err := gamewire.DecodeExtraComboCNCP(raw, uint32(r.ID))
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if err = validateExtraComboCNCP(p, trees, record); err != nil {
			return nil, err
		}
	}
	ctx := context.Background()
	if err = store.ApplyExtraComboCNCP(ctx, r, c.Source.Checksum, records); err != nil {
		return nil, err
	}
	records, err = store.LoadExtraComboCNCP(ctx, r, c.Source.Checksum)
	if err != nil {
		return nil, err
	}
	valid := records[:0]
	for _, record := range records {
		if validateExtraComboCNCP(p, trees, record) == nil {
			valid = append(valid, record)
		}
	}
	return gamewire.EncodeExtraComboCNCP(uint32(r.ID), valid)
}
