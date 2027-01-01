package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"math"
)

func workshopZero567(b []byte) bool {
	for _, v := range b {
		if v != 0 {
			return false
		}
	}
	return true
}
func workshopItem567(x uint32) bool { return x > 0 && x <= math.MaxInt32 }
func DecodeEmblemDisjoint567(b []byte) ([]characters.EmblemWorkshopSource, error) {
	if len(b) < 16 || len(b)%16 != 0 || b[0] == 0 || b[0] > 56 {
		return nil, fmt.Errorf("bad C2408 frame")
	}
	n := int(b[0])
	end := 1 + 12*n
	if len(b) != (end+15)/16*16 || !workshopZero567(b[end:]) {
		return nil, fmt.Errorf("bad C2408 padding")
	}
	out := make([]characters.EmblemWorkshopSource, n)
	seen := map[uint16]bool{}
	for i := range out {
		p := b[1+i*12:]
		slot, id, n := binary.LittleEndian.Uint32(p), binary.LittleEndian.Uint32(p[4:]), binary.LittleEndian.Uint32(p[8:])
		if slot < 289 || slot > 360 || !workshopItem567(id) || n == 0 || seen[uint16(slot)] {
			return nil, fmt.Errorf("invalid emblem source")
		}
		seen[uint16(slot)] = true
		out[i] = characters.EmblemWorkshopSource{Slot: uint16(slot), Item: id, Count: n}
	}
	return out, nil
}
func DecodeEmblemUpgrade567(b []byte) (characters.EmblemWorkshopUpgrade, error) {
	var r characters.EmblemWorkshopUpgrade
	if len(b) != 32 || !workshopZero567(b[29:]) {
		return r, fmt.Errorf("bad C2409 frame")
	}
	u := func(i int) uint32 { return binary.LittleEndian.Uint32(b[i:]) }
	mode, slot, item, ms, mat, ss, si := u(1), u(5), u(9), u(13), u(17), u(21), u(25)
	if mode > 1 || slot < 289 || slot > 360 || ms > 32767 || !workshopItem567(item) || !workshopItem567(mat) || mode == 0 && (ss != 0 || si != 0) || mode == 1 && (ss < 289 || ss > 360 || !workshopItem567(si)) {
		return r, fmt.Errorf("bad C2409 fields")
	}
	r.Mode = byte(mode)
	r.First = characters.EmblemWorkshopSource{Slot: uint16(slot), Item: item, Count: 1}
	r.Material = characters.EmblemWorkshopSource{Slot: uint16(ms), Item: mat}
	if mode == 1 {
		r.Second = characters.EmblemWorkshopSource{Slot: uint16(ss), Item: si, Count: 1}
	}
	return r, nil
}
func DecodeAvatarDye567(b []byte) (uint16, uint16, error) {
	if len(b) != 8 && len(b) != 16 || !workshopZero567(b[4:]) {
		return 0, 0, fmt.Errorf("bad C490 request")
	}
	x, y := binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint16(b[2:])
	if x > 32767 || y >= 300 {
		return 0, 0, fmt.Errorf("bad dye slots")
	}
	return x, y, nil
}
func DecodeAvatarDisjoint567(b []byte) (uint16, uint32, error) {
	if len(b) != 8 || !workshopZero567(b[6:]) {
		return 0, 0, fmt.Errorf("bad C202 request")
	}
	x, id := binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint32(b[2:])
	if x >= 300 || !workshopItem567(id) {
		return 0, 0, fmt.Errorf("bad avatar disjoint identity")
	}
	return x, id, nil
}
func DecodeAvatarRecast567(b []byte) (characters.AvatarRecastRequest567, error) {
	var r characters.AvatarRecastRequest567
	if len(b) < 2 {
		return r, fmt.Errorf("bad C795 request")
	}
	m := binary.LittleEndian.Uint16(b)
	n := 6
	if m == 1 {
		n = 1
	} else if m != 0 {
		return r, fmt.Errorf("bad recast mode")
	}
	end := 4 + 6*n
	if len(b) != (end+7)/8*8 || !workshopZero567(b[end:]) {
		return r, fmt.Errorf("bad C795 padding")
	}
	r.Mode = byte(m)
	seen := map[uint16]bool{}
	for i := 0; i < n; i++ {
		p := b[2+i*6:]
		slot, id := binary.LittleEndian.Uint16(p), binary.LittleEndian.Uint32(p[2:])
		if slot >= 300 || !workshopItem567(id) || seen[slot] {
			return r, fmt.Errorf("bad recast source")
		}
		seen[slot] = true
		r.Sources = append(r.Sources, characters.EmblemWorkshopSource{Slot: slot, Item: id, Count: 1})
	}
	r.Option = binary.LittleEndian.Uint16(b[end-2:])
	if r.Option > 255 {
		return r, fmt.Errorf("bad recast option")
	}
	return r, nil
}
func IsAvatarConvert567(b []byte) bool {
	return len(b) >= 11 && binary.LittleEndian.Uint32(b[7:]) == 66
}
func DecodeAvatarConvert567(b []byte) (uint16, uint16, error) {
	if len(b) != 80 || b[2] != 0 || !workshopZero567(b[3:7]) || binary.LittleEndian.Uint32(b[7:]) != 66 || binary.LittleEndian.Uint32(b[11:]) != 1 || !workshopZero567(b[19:63]) || binary.LittleEndian.Uint32(b[63:]) != 1 || !workshopZero567(b[67:]) {
		return 0, 0, fmt.Errorf("bad C507 action66 shape")
	}
	a, v := binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint32(b[15:])
	if a > 32767 || v >= 300 {
		return 0, 0, fmt.Errorf("bad conversion slots")
	}
	return a, uint16(v), nil
}
func AvatarConvertReply567(slot uint16, code uint16) []byte {
	b := make([]byte, 16)
	at := 1
	if code == 0 {
		b[0] = 1
	} else {
		binary.LittleEndian.PutUint16(b[at:], code)
		at += 2
	}
	binary.LittleEndian.PutUint16(b[at:], slot)
	at += 3
	binary.LittleEndian.PutUint32(b[at:], 66)
	if code == 0 {
		binary.LittleEndian.PutUint32(b[at+4:], 1)
	}
	return b
}
func WorkshopFailure567(code uint16) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b[1:], code)
	return b
}
func AvatarDyeReply567(slot uint16, appearance [4]byte) []byte {
	b := make([]byte, 11)
	b[0] = 1
	binary.LittleEndian.PutUint16(b[1:], slot)
	binary.LittleEndian.PutUint32(b[3:], 4)
	copy(b[7:], appearance[:])
	return b
}
func EmblemDisjointReply567(v characters.EmblemWorkshopResult) ([]byte, error) {
	n := len(v.Rewards)
	if n == 0 || n > 2 {
		return nil, fmt.Errorf("bad disjoint result")
	}
	b := make([]byte, (5+8*n+7)/8*8)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], uint32(n))
	for i, x := range v.Rewards {
		if !workshopItem567(x.Item) || x.Count == 0 {
			return nil, fmt.Errorf("bad disjoint reward")
		}
		binary.LittleEndian.PutUint32(b[5+8*i:], x.Item)
		binary.LittleEndian.PutUint32(b[9+8*i:], x.Count)
	}
	return b, nil
}
func EmblemUpgradeReply567(v characters.EmblemWorkshopResult, input uint32) ([]byte, error) {
	item := input
	b := make([]byte, 16)
	b[0] = 1
	if len(v.Rewards) > 0 {
		if len(v.Rewards) != 1 {
			return nil, fmt.Errorf("bad upgrade reward")
		}
		b[5] = 1
		item = v.Rewards[0].Item
	}
	if !workshopItem567(item) {
		return nil, fmt.Errorf("bad result")
	}
	binary.LittleEndian.PutUint32(b[6:], item)
	return b, nil
}
func EmblemProgressReply567(m map[uint32]uint32) []byte {
	b := make([]byte, 24)
	for i, g := range []uint32{2, 3, 7} {
		binary.LittleEndian.PutUint32(b[i*8:], g)
		binary.LittleEndian.PutUint32(b[i*8+4:], m[g])
	}
	return b
}
func AvatarDisjointReply567(slot uint16, v characters.EmblemWorkshopResult) ([]byte, error) {
	n := len(v.Rewards)
	if n == 0 || n > 64 || len(v.Slots) != n {
		return nil, fmt.Errorf("bad avatar result")
	}
	b := make([]byte, (5+n*10+7)/8*8)
	b[0] = 1
	binary.LittleEndian.PutUint16(b[1:], slot)
	binary.LittleEndian.PutUint16(b[3:], uint16(n))
	for i, r := range v.Rewards {
		if !workshopItem567(r.Item) || r.Count == 0 || v.Slots[i] < 289 || v.Slots[i] > 360 {
			return nil, fmt.Errorf("bad avatar reward")
		}
		binary.LittleEndian.PutUint16(b[5+i*10:], v.Slots[i])
		binary.LittleEndian.PutUint32(b[7+i*10:], r.Item)
		binary.LittleEndian.PutUint32(b[11+i*10:], r.Count)
	}
	return b, nil
}
func AvatarRecastReply567(r characters.AvatarRecastRequest567, v characters.AvatarWorkshopResult567) ([]byte, error) {
	n := len(r.Sources)
	if n != 1 && n != 6 || v.ItemID <= 0 || v.ItemID > math.MaxUint32 || !workshopItem567(v.Template) || v.Slot >= 300 {
		return nil, fmt.Errorf("bad recast result")
	}
	at := 2 + 4*n
	b := make([]byte, (at+20+7)/8*8)
	b[0] = 1
	b[1] = byte(n)
	for i, x := range r.Sources {
		b[2+i*4] = 1
		binary.LittleEndian.PutUint16(b[3+i*4:], x.Slot)
		b[5+i*4] = 1
	}
	binary.LittleEndian.PutUint16(b[at:], v.Slot)
	binary.LittleEndian.PutUint32(b[at+2:], v.Template)
	binary.LittleEndian.PutUint32(b[at+6:], uint32(v.ItemID))
	binary.LittleEndian.PutUint16(b[at+10:], r.Option)
	return b, nil
}
func AccountCommonSnapshot567(items []characters.Item) ([]byte, error) {
	if len(items) > 50 {
		return nil, fmt.Errorf("space45 count")
	}
	rows := make([]ItemRecord, len(items))
	seen := map[uint16]bool{}
	for i, v := range items {
		if v.Space != 45 || v.Slot >= 50 || seen[v.Slot] || len(v.State) != 212 || v.Template == 0 || v.Quantity == 0 {
			return nil, fmt.Errorf("space45 row")
		}
		seen[v.Slot] = true
		copy(rows[i][:], v.State)
		binary.LittleEndian.PutUint16(rows[i][:], v.Slot)
	}
	return ItemList(45, rows, true), nil
}
