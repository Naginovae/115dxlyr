package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"fmt"
	"strings"
)

// A source-listed reward still must belong to the selected character's job.
// Owning a collectible weapon does not itself equip it; equipment-specific
// required skills remain governed by the existing wear/transmog validators.
func (src selectionSource) checkSoulWeaponProfession(role characters.Role, id uint32) error {
	job, e := src.tickets.SelectionProfessionJob(role.Profession)
	if e != nil {
		return e
	}
	def, ok := src.equipment.Item(id)
	if !ok || def.Stackable || def.Kind != "[weapon]" {
		return fmt.Errorf("invalid soul weapon source")
	}
	allowed := false
	jobs := catalog.SectionTokens(def.Source, "[usable job]")
	for _, t := range jobs {
		if t.Type != 6 {
			return fmt.Errorf("malformed soul weapon job restriction")
		}
		if t.Text == "[all]" || strings.EqualFold(t.Text, job) {
			allowed = true
		}
	}
	if !allowed {
		return fmt.Errorf("soul weapon belongs to another profession")
	}
	for _, t := range catalog.SectionTokens(def.Source, "[impossible jobs]") {
		if t.Type != 6 {
			return fmt.Errorf("malformed soul weapon restriction")
		}
		if strings.EqualFold(strings.Trim(t.Text, "[]"), strings.Trim(job, "[]")) {
			return fmt.Errorf("soul weapon excludes this profession")
		}
	}
	for _, tag := range []string{"[possible job and grow type]", "[impossible job and grow type]"} {
		v := catalog.SectionTokens(def.Source, tag)
		if len(v) == 0 {
			continue
		}
		if len(v)%2 != 0 {
			return fmt.Errorf("malformed soul weapon growth restriction")
		}
		matched := false
		for i := 0; i < len(v); i += 2 {
			if v[i].Type != 6 || v[i+1].Type != 0 {
				return fmt.Errorf("malformed soul weapon growth restriction")
			}
			if strings.EqualFold(v[i].Text, job) && v[i+1].Value == int32(role.Growth) {
				matched = true
			}
		}
		if (tag == "[possible job and grow type]") != matched {
			return fmt.Errorf("soul weapon does not match this growth")
		}
	}
	return nil
}
