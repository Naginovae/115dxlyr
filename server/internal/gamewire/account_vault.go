package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func AccountVaultBody(v characters.AccountVaultState) ([]byte, error) {
	if len(v.Items) > int(v.Capacity) || v.Capacity == 0 && (len(v.Items) > 0 || v.Gold != 0) {
		return nil, fmt.Errorf("invalid shared vault header")
	}
	out := []byte{12}
	out = binary.LittleEndian.AppendUint16(out, v.Capacity)
	out = binary.LittleEndian.AppendUint32(out, v.Gold)
	out = binary.LittleEndian.AppendUint16(out, uint16(len(v.Items)))
	seen := map[uint16]bool{}
	for _, i := range v.Items {
		if i.Space != 12 || i.Slot >= v.Capacity || seen[i.Slot] || len(i.State) != 212 || binary.LittleEndian.Uint32(i.State[2:6]) != i.Template {
			return nil, fmt.Errorf("invalid account storage instance")
		}
		seen[i.Slot] = true
		b := append([]byte(nil), i.State...)
		binary.LittleEndian.PutUint16(b, i.Slot)
		if i.Quantity > 0 {
			binary.LittleEndian.PutUint32(b[6:], i.Quantity)
		}
		out = append(out, b...)
	}
	return out, nil
}
func AccountVaultGoldAck(n uint32) []byte {
	b := make([]byte, 8)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], n)
	return b
}
func AccountVaultUpgradeAck(op uint16) []byte {
	b := make([]byte, 8)
	if op == 306 {
		b = make([]byte, 16)
	}
	b[0] = 1
	return b
}
