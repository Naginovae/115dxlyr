package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

const proficiencyDefault567 = "false"

// Default disabled: current PVF and old C# prove progression semantics, but
// C30 and N37's proficiency fields require actual 56.7 client acceptance.
func proficiencyEnabled567(option, clientBuild string, a *pvf.Archive) (catalog.Proficiency567, bool, error) {
	if option == "false" {
		return catalog.Proficiency567{}, false, nil
	}
	if option != "true" || clientBuild != "56.7.15.0" || a == nil {
		return catalog.Proficiency567{}, false, fmt.Errorf("-proficiency-567 requires true or false, exact 56.7.15.0 and source PVF")
	}
	rules, err := catalog.ImportProficiency567(a)
	if err != nil {
		return catalog.Proficiency567{}, false, err
	}
	return rules, true, nil
}

func proficiencyCapsuleLookup567(t *catalog.UpgradeTicketCatalog) func(uint32) (catalog.ProficiencyCapsule567, bool) {
	return func(id uint32) (catalog.ProficiencyCapsule567, bool) {
		if t == nil {
			return catalog.ProficiencyCapsule567{}, false
		}
		it, ok := t.StackableDef(id)
		if !ok {
			return catalog.ProficiencyCapsule567{}, false
		}
		return catalog.ParseProficiencyCapsule567(it)
	}
}

func validProficiencyRequest567(body []byte) bool {
	return len(body) == 16 && binary.LittleEndian.Uint16(body) < 32768 && body[2] != 0 && bytes.Equal(body[3:], make([]byte, 13))
}

// Handler intentionally uses only an exact C30 body in town during opt-in
// replay. All values are read from the actual slot and live PVF, not a guessed
// amount or template supplied by the requester. Its state transaction is
// complete before ACK. N37 then uses the outgoing projection wrapper.
func handleProficiency567(store *characters.Store, role characters.Role, connectionKey string, seq uint16, body []byte, town bool, rules catalog.Proficiency567, gp catalog.Gameplay, resolve func(uint32) (catalog.ProficiencyCapsule567, bool)) ([]entryPacket, bool, error) {
	if len(body) != 16 {
		return nil, false, nil
	}
	fail := func(e error) ([]entryPacket, bool, error) {
		return []entryPacket{{"proficiency_rejected", 1, 30, make([]byte, 16)}}, true, e
	}
	if !town || !validProficiencyRequest567(body) {
		return fail(fmt.Errorf("invalid proficiency capsule town request"))
	}
	ctx := context.Background()
	// Ensure ordinary XP/SP can be reconciled before the capsule is consumed.
	xp, err := store.TotalExperience(ctx, role.ID)
	if err != nil {
		return fail(err)
	}
	points, err := store.RemainingSkillPoints(ctx, role.ID, role.Level, gp)
	if err != nil {
		return fail(err)
	}
	result, err := store.UseProficiency567(ctx, role.ID, fmt.Sprintf("%s:%d", connectionKey, seq), body, rules, resolve)
	if err != nil {
		return fail(err)
	}
	out := []entryPacket{{"proficiency_capsule_ack", 1, 30, result.Response}, {"proficiency_experience_refresh", 0, 37, gamewire.ExperiencePoints(role.Level, xp, points)}}
	// A replay may name a slot now holding equipment or nothing. Always hydrate
	// the live row (including its full migrated raw state) instead of sending
	// the now-stale capsule receipt's previous quantity/template.
	items, err := store.Items(ctx, role.ID)
	if err != nil {
		return out, true, err
	}
	slot := binary.LittleEndian.Uint16(body)
	row := gamewire.EmptyItemRecord(slot)
	if it, found := findSlotItem(items, 0, slot); found {
		row = gamewire.StoredItemRecord(it)
	}
	out = append(out, entryPacket{"proficiency_inventory_refresh", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{row}, false)})
	return out, true, nil
}
