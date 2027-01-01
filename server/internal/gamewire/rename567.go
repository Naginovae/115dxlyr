package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"time"
)

func ParseRename567(b []byte) (byte, byte, characters.RenameRequest567, error) {
	var r characters.RenameRequest567
	if len(b) < 16 || len(b) > 96 || len(b)%16 != 0 {
		return 0, 0, r, fmt.Errorf("invalid C135 size")
	}
	old := int(binary.LittleEndian.Uint32(b[1:]))
	if old <= 0 || old > 64 || 9+old > len(b) {
		return 0, 0, r, fmt.Errorf("invalid old name")
	}
	next := 5 + old
	n := int(binary.LittleEndian.Uint32(b[next:]))
	if n <= 0 || n > 12 || next+7+n > len(b) {
		return 0, 0, r, fmt.Errorf("invalid new name")
	}
	r.OldName = append([]byte(nil), b[5:5+old]...)
	r.NewName = append([]byte(nil), b[next+4:next+4+n]...)
	tail := next + 4 + n
	if bytes.Contains(r.NewName, []byte{0}) || len(bytes.Trim(b[tail+3:], "\x00")) != 0 {
		return 0, 0, r, fmt.Errorf("malformed rename padding")
	}
	r.Slot = binary.LittleEndian.Uint16(b[tail+1:])
	return b[0], b[tail], r, nil
}
func RenameReply567(code uint16) []byte {
	if code == 0 {
		return []byte{1}
	}
	return []byte{0, byte(code), byte(code >> 8)}
}
func RenameCooldownNotice567(until int64) ([]byte, error) {
	date := time.Unix(until, 0).In(time.FixedZone("CST", 8*3600)).Format("2006-01-02 15:04")
	msg, e := simplifiedchinese.GBK.NewEncoder().Bytes([]byte("更改角色名称后90天内无法再次更名，" + date + "后可再次使用。"))
	if e != nil {
		return nil, e
	}
	b := []byte{0}
	b = binary.LittleEndian.AppendUint32(b, uint32(len(msg)))
	return append(b, msg...), nil
}
