package gamewire

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// CN115 NOTI66 sub-type 11 carries total extra slots, not the zero-based tier.
func InventoryExpansionNotice(level uint16) []byte {
	return binary.LittleEndian.AppendUint16([]byte{11, 0}, level<<3)
}

func DecodeInventoryUpgrade(body []byte, cn56 bool) (uint16, error) {
	size := 8
	if cn56 {
		size = 16
	}
	if len(body) != size || !bytes.Equal(body[2:], make([]byte, size-2)) || binary.LittleEndian.Uint16(body) > 32767 {
		return 0, fmt.Errorf("物品栏扩展请求格式错误")
	}
	return binary.LittleEndian.Uint16(body), nil
}

func InventoryUpgradeResult(code uint16) []byte {
	body := make([]byte, 16)
	if code == 0 {
		body[0] = 1
	} else {
		binary.LittleEndian.PutUint16(body[1:], code)
	}
	return body
}
