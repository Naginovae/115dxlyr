package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"sort"
)

// OddInventorySnapshot retains the earlier native space-47 NOTI13 layout:
// u8 47 + u16 row count + 212 bytes per row, including worn slots 200..208.
// Enabled only for the matching 56.7.15 client.
func OddInventorySnapshot(items []characters.Item) ([]byte, error) {
	rows := make([]ItemRecord, 0)
	seen := map[uint16]bool{}
	for _, i := range items {
		if i.Space != 47 {
			continue
		}
		if i.Slot > 208 || seen[i.Slot] || i.Template == 0 || i.Template == ^uint32(0) || i.Quantity != 0 || len(i.State) != 0 && len(i.State) != 212 {
			return nil, fmt.Errorf("invalid odd inventory row at %d", i.Slot)
		}
		seen[i.Slot] = true
		rows = append(rows, StoredItemRecord(i))
	}
	return ItemList(47, rows, true), nil
}

// ActorDetailOdds565 fills the mode1 equipment auxiliary list omitted by the
// zero-row template. The C# TownSlayerStats reference splits the existing
// 14-byte tail into 13 reserved bytes and one odd count. Each worn row is
// [u8 slot,u32 template,16 bytes raw state 128:144]. No bag row belongs here.
// Keep ordinary equipment, skill options and trailing actor data unchanged.
func ActorDetailOdds565(body []byte, worn []SpaceRow, items []characters.Item) ([]byte, error) {
	if !IsEntry565ActorDetail(body) {
		return nil, fmt.Errorf("odd actor detail: invalid mode1 body")
	}
	section, e := EquipmentDetailSection(worn)
	if e != nil {
		return nil, e
	}
	at := ActorDetail565EquipmentOffset + len(section) - 1
	if at >= len(body) || !bytes.Equal(body[ActorDetail565EquipmentOffset:at+1], section) || body[at] != 0 {
		return nil, fmt.Errorf("odd actor detail: equipment boundary mismatch")
	}
	var odds []characters.Item
	seen := map[uint16]bool{}
	for _, i := range items {
		if i.Space != 47 || i.Slot < 200 {
			continue
		}
		if i.Slot > 208 || i.Template == 0 || i.Template == ^uint32(0) || i.Quantity != 0 || len(i.State) != 212 || seen[i.Slot] {
			return nil, fmt.Errorf("invalid worn odd item slot %d", i.Slot)
		}
		seen[i.Slot] = true
		odds = append(odds, i)
	}
	if len(odds) == 0 {
		return body, nil
	}
	sort.Slice(odds, func(i, j int) bool { return odds[i].Slot < odds[j].Slot })
	out := make([]byte, 0, len(body)+21*len(odds))
	out = append(out, body[:at]...)
	out = append(out, byte(len(odds)))
	for _, i := range odds {
		out = append(out, byte(i.Slot))
		out = binary.LittleEndian.AppendUint32(out, i.Template)
		out = append(out, i.State[128:144]...)
	}
	out = append(out, body[at+1:]...)
	if !IsEntry565ActorDetail(out) {
		return nil, fmt.Errorf("odd actor detail: extended envelope rejected")
	}
	return out, nil
}
