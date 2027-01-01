package main

import (
	"context"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"time"
)

const weaponImprintDefault567 = "false"

func weaponImprintRules567(option, build string, a *pvf.Archive) (catalog.WeaponImprints567, error) {
	if option == "false" {
		return nil, nil
	}
	if option != "true" || build != "56.7.15.0" {
		return nil, fmt.Errorf("weapon-imprint-567 requires explicit true and 56.7.15.0")
	}
	return catalog.ImportWeaponImprints567(a)
}

type weaponImprintRequest567 struct {
	space          byte
	target, ticket uint16
}

func parseWeaponImprint567(p []byte) (weaponImprintRequest567, error) {
	var r weaponImprintRequest567
	// The real CN 56.7.15 C2077 capture uses action 0x00. The older
	// self-repair client used 0x10/0x50/0xD0; keep those exact legacy
	// semantics while still rejecting undefined actions and reserved bytes.
	if len(p) != 8 || (p[0] != 0 && p[0]&0x3f != 0x10) || (p[1] != 0 && p[1] != 3) || p[6] != 0 || p[7] != 0 {
		return r, fmt.Errorf("unexpected C2077 imprint request")
	}
	r = weaponImprintRequest567{p[1], binary.LittleEndian.Uint16(p[2:]), binary.LittleEndian.Uint16(p[4:])}
	if r.target > 32767 || r.ticket > 32767 || r.space == 0 && r.target == r.ticket {
		return r, fmt.Errorf("invalid imprint slots")
	}
	return r, nil
}
func handleWeaponImprint567(store *characters.Store, role characters.Role, p []byte, seq uint16, town bool, rules catalog.WeaponImprints567, gear *catalog.PVFEquipmentLookup, eligible func(uint32) bool, now time.Time) ([]entryPacket, error) {
	ctx := context.Background()
	fail := func(e error) ([]entryPacket, error) {
		b := make([]byte, 8)
		b[1] = 0x11
		return []entryPacket{{"weapon_imprint_rejected", 1, 2077, b}}, e
	}
	req, e := parseWeaponImprint567(p)
	if e != nil {
		return fail(e)
	}
	if !town || len(rules) != 5 || gear == nil || eligible == nil {
		return fail(fmt.Errorf("weapon imprint requires verified town context"))
	}
	digest := sha256.Sum256(p)
	key := fmt.Sprintf("weapon-imprint:%d:%d:%x", role.ID, seq, digest[:8])
	if saved, found, e := store.LookupItemUseReplay(ctx, role.ID, key, digest[:]); e != nil {
		return fail(e)
	} else if found {
		return []entryPacket{{"weapon_imprint_replay", 1, 2077, saved}}, nil
	}
	items, e := store.Items(ctx, role.ID)
	if e != nil {
		return fail(e)
	}
	var target, coupon characters.Item
	for _, i := range items {
		if i.Space == req.space && i.Slot == req.target {
			target = i
		}
		if i.Space == 0 && i.Slot == req.ticket {
			coupon = i
		}
	}
	rule, known := rules[coupon.Template]
	def, ok := gear.Item(target.Template)
	if !known || !ok || target.ID <= 0 || coupon.ID != 0 || coupon.Quantity == 0 || !rule.Eligible(def) {
		return fail(fmt.Errorf("unavailable or incompatible imprint coupon/weapon"))
	}
	// Validate the real weapon, never its selected appearance. The original
	// self-repair handler accepts explicitly authored Bakal amalgamation
	// stones; they are bag-only and have no normal weapon occupation mapping.
	bakalStone := coupon.Template == 490028417 && def.Kind == "[amalgamation stone]" && rule.WeaponIDs[target.Template]
	ordinaryWeapon := def.Kind == "[weapon]" && eligible(target.Template)
	if (!ordinaryWeapon && !bakalStone) || bakalStone && req.space != 0 || int32(role.Level) < def.MinimumLevel || req.space == 3 && req.target != 12 || req.space == 0 && (req.target < 9 || req.target > 64) || def.Durability > 0 && target.Durability < def.Durability {
		return fail(fmt.Errorf("weapon not usable, or must be fully repaired"))
	}
	core := gamewire.InventoryStateRecord(target)
	c := characters.WeaponImprintCommit567{Role: role.ID, TargetID: target.ID, TargetSpace: req.space, TargetSlot: req.target, TicketSlot: req.ticket, Durability: target.Durability, TargetTemplate: target.Template, TicketTemplate: coupon.Template, TicketCount: coupon.Quantity, RawBefore: target.State, CoreBefore: core[:], Key: key, Hash: digest[:], NowMS: now.UnixMilli()}
	committed, e := store.CommitWeaponImprint567(ctx, c)
	if e != nil {
		return fail(e)
	}
	if committed.Replayed {
		return []entryPacket{{"weapon_imprint_replay", 1, 2077, committed.Response}}, nil
	}
	items, e = store.Items(ctx, role.ID)
	if e != nil {
		return fail(e)
	}
	for _, i := range items {
		if i.ID != target.ID {
			continue
		}
		updated := gamewire.StoredItemRecord(i)
		body, e := gamewire.EncodeEquipmentEditSlot(req.space, int16(req.target), updated[:])
		if e != nil {
			return fail(e)
		}
		// Native previous source publishes updated equipment before acknowledging.
		return []entryPacket{{"weapon_imprint_item_updated", 0, 14, body}, {"weapon_imprint_applied", 1, 2077, committed.Response}}, nil
	}
	return fail(fmt.Errorf("committed target missing"))
}
