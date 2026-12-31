package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// CN56 appends a first-vault flag. Only the account vault includes gold,
// between capacity and item count. All three use bare 212-byte item rows.
func VaultListCN(page characters.VaultPage) []byte {
	b := []byte{page.Space}
	b = binary.LittleEndian.AppendUint16(b, page.Capacity)
	if page.Space == characters.AccountVaultSpace {
		b = binary.LittleEndian.AppendUint32(b, page.Gold)
	}
	b = binary.LittleEndian.AppendUint16(b, uint16(len(page.Items)))
	for _, i := range page.Items {
		r := StoredItemRecord(i)
		b = append(b, r[:]...)
	}
	if page.Space == characters.VaultSpace {
		b = append(b, 0)
	}
	return b
}

func VaultNoticeCN(space byte, slots uint16) []byte {
	field := byte(1)
	if space == characters.SecondVaultSpace {
		field = 19
	}
	return binary.LittleEndian.AppendUint16([]byte{field, 0}, slots)
}

func VaultSortCN(p []byte) ([]uint16, error) {
	if len(p) < 8 || len(p)%8 != 0 || !characters.IsVaultSpace(p[0]) {
		return nil, fmt.Errorf("金库整理请求长度有误")
	}
	n := int(binary.LittleEndian.Uint16(p[2:]))
	if n > 264 || 4+n*2 > len(p) || len(p)-(4+n*2) > 11 {
		return nil, fmt.Errorf("金库整理数量有误")
	}
	out := make([]uint16, n)
	for i := range out {
		out[i] = binary.LittleEndian.Uint16(p[4+2*i:])
	}
	return out, nil
}

func VaultSortReplyCN(space byte, ok bool) []byte {
	b := make([]byte, 16)
	if ok {
		copy(b, []byte{1, 4, 0, 0, 0, 8, space, 16, 0})
	} else {
		copy(b, []byte{0, 19, 0, 4, 0, 0, 0, 8, space, 16, 19})
	}
	return b
}
