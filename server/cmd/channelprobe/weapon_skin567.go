package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// The exact 56.7.15 source must contain the weapon-skin page. The common skin
// ownership and selection structures are shared with V7's history fonts and
// Odyssey frames. The category-4 layout is also specified by the original
// C# SkinStorageCn115. Actual category-4 client acceptance is not yet captured.
const weaponSkinDefault567 = "false"

// The baseline clone/odd inventory fixes must not inadvertently enable this
// candidate route. A malformed option or mismatched client fails explicitly.
func weaponSkinEnabled567(option, clientBuild string, a *pvf.Archive) (bool, error) {
	switch option {
	case "false":
		return false, nil
	case "true":
		if clientBuild != "56.7.15.0" || !weaponSkinPage567(a) {
			return false, fmt.Errorf("weapon-skin-567 requires exact 56.7.15.0 and its authored PVF weapon-skin page")
		}
		return true, nil
	default:
		return false, fmt.Errorf("expected -weapon-skin-567 true or false")
	}
}

func weaponSkinPage567(a *pvf.Archive) bool {
	if a == nil {
		return false
	}
	s, err := catalog.ReadScript(a, "skin/weaponskin/baseform.skn")
	if err != nil {
		return false
	}
	kind, title := catalog.SectionTokens(s, "[type]"), catalog.SectionTokens(s, "[title]")
	return len(kind) == 1 && kind[0].Type == 6 && kind[0].Text == "weapon skin" && len(title) == 2 && title[0].Type == 6 && title[1].Type == 0 && title[1].Value == 4
}

func weaponSkinAllowed567(starter catalog.Starter, gear *catalog.PVFEquipmentLookup, role characters.Role, trees [2][]gamewire.Skill) func(uint32) bool {
	p, err := starter.Profession(role.Profession)
	// Keep the first skill tree's original rank data, never borrowing another
	// character's mastery or granting a passive from an item ID.
	learned := make(map[uint16]byte)
	for _, row := range trees[0] {
		if learned[row.ID] < row.Level {
			learned[row.ID] = row.Level
		}
	}
	return func(id uint32) bool {
		if err != nil || gear == nil {
			return false
		}
		d, ok := gear.Item(id)
		return ok && p.WeaponSkinEligible567(d, role.Growth, learned)
	}
}

func weaponSkinSnapshotPackets567(state characters.WeaponSkinState567) ([]entryPacket, error) {
	ids := append([]uint32(nil), state.Owned...)
	slices.Sort(ids)
	if len(ids) > 65535 || len(slices.Compact(append([]uint32(nil), ids...))) != len(ids) {
		return nil, fmt.Errorf("invalid weapon skin ownership extent")
	}
	if state.Selected != 0 && !slices.Contains(ids, state.Selected) {
		return nil, fmt.Errorf("weapon skin selection not owned")
	}
	body := make([]byte, (5+4*len(ids)+5+7)&^7)
	body[0] = 4
	binary.LittleEndian.PutUint16(body[1:], uint16(len(ids)))
	for j, id := range ids {
		if id == 0 || id == ^uint32(0) {
			return nil, fmt.Errorf("invalid skin ID")
		}
		binary.LittleEndian.PutUint32(body[3+j*4:], id)
	}
	// Native N1545 page4 reader 1472def29..1472def37 reads only u32 per character skin.
	// Account list stays empty, followed by the five-byte trailer and alignment.
	return []entryPacket{{"weapon_skins_owned", 0, 1545, body}, weaponSkinSelected567(state.Selected)}, nil
}

// The live 56.7.15 entry capture sends the first selected notification
// roughly 2.5 seconds before the real worn weapon is registered by NOTI14.
// The client can try applying the skin before its weapon exists, showing
// the false "no equipped weapon" warning. Publish ownership now; the
// existing refreshWorn path restores nonzero selection after NOTI14.
func weaponSkinEntryPackets567(state characters.WeaponSkinState567) ([]entryPacket, error) {
	packets, err := weaponSkinSnapshotPackets567(state)
	if err != nil || state.Selected == 0 {
		return packets, err
	}
	return packets[:1], nil
}

func weaponSkinSelected567(id uint32) entryPacket {
	body := make([]byte, 16)
	body[0] = 4
	binary.LittleEndian.PutUint32(body[1:], id)
	return entryPacket{"weapon_skin_selected", 0, 1546, body}
}

func parseWeaponSkinSelect567(body []byte) (id uint32, handled bool, err error) {
	if len(body) < 4 || binary.LittleEndian.Uint32(body) != 4 {
		return 0, false, nil
	}
	// Observed V7 C1565 is a 22-u32 envelope. Only the first ID slot is used
	// for category 4, same as V7 damage-font category 2/6 except zero clears.
	if len(body) != 88 || binary.LittleEndian.Uint32(body[4:8]) != 0 || !bytes.Equal(body[12:], make([]byte, 76)) {
		return 0, true, fmt.Errorf("invalid weapon skin selection extent")
	}
	id = binary.LittleEndian.Uint32(body[8:12])
	if id == ^uint32(0) {
		return 0, true, fmt.Errorf("invalid weapon skin selection ID")
	}
	return id, true, nil
}

// No C1592 destructive forging or C507 consumable interception here. Those
// operations require a real 56.7 request and verified result shape first.
func handleWeaponSkinSelect567(store *characters.Store, role characters.Role, body []byte, town bool, eligible func(uint32) bool) ([]entryPacket, bool, error) {
	id, handled, err := parseWeaponSkinSelect567(body)
	if !handled {
		return nil, false, nil
	}
	fail := func(e error) ([]entryPacket, bool, error) {
		return []entryPacket{{"weapon_skin_rejected", 1, 1565, characters.Refusal()}}, true, e
	}
	if err != nil {
		return fail(err)
	}
	if !town {
		return fail(fmt.Errorf("weapon skin selection requires town"))
	}
	state, err := store.SelectWeaponSkin567(context.Background(), role.ID, id, eligible)
	if err != nil {
		return fail(err)
	}
	ack := make([]byte, 96)
	ack[0] = 1
	copy(ack[1:], body)
	return []entryPacket{weaponSkinSelected567(state.Selected), {"weapon_skin_applied", 1, 1565, ack}}, true, nil
}

// Reassert only the saved skin following a native actor rebuild. The old
// C# town/dungeon handler sends N1546 followed by S1565. No worn equipment row,
// weapon state, imprint, enhancement or combat property is modified.
func weaponSkinReapplyPackets567(state characters.WeaponSkinState567) []entryPacket {
	if state.Selected == 0 || !slices.Contains(state.Owned, state.Selected) {
		return nil
	}
	ack := make([]byte, 96)
	ack[0] = 1
	binary.LittleEndian.PutUint32(ack[1:], 4)
	binary.LittleEndian.PutUint32(ack[9:], state.Selected)
	return []entryPacket{weaponSkinSelected567(state.Selected), {"weapon_skin_reapplied", 1, 1565, ack}}
}

// Stage33 proves native Ack alone does not update the town visual row.
// Refresh one complete profile only when the selected skin actually changes
// and there is a worn weapon. Identical applications are native Ack only.
func weaponSkinNeedsAppearance567(previous, next uint32, items []characters.Item) bool {
	if previous == next {
		return false
	}
	for _, item := range items {
		if item.Space == 3 && item.Slot == 12 {
			return true
		}
	}
	return false
}
