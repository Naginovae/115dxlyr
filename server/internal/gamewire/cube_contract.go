package gamewire

import (
	"encoding/binary"
	"fmt"
)

func DecodeCubeContractSelection(b []byte) (byte, byte, error) {
	if len(b) != 16 {
		return 0, 0, fmt.Errorf("invalid cube selection extent")
	}
	// The 14 remaining bytes are reserved/opaque in the old native C527 reader.
	return b[0], b[1], nil
}
func CubeContractSelectionReply(opaque, choice byte, ok bool) []byte {
	b := make([]byte, 16)
	if ok {
		b[0], b[1], b[2] = 1, opaque, choice
	} else {
		binary.LittleEndian.PutUint16(b[1:], 19)
	}
	return b
}
func CubeContractSnapshot(choice byte) []byte { return []byte{0, choice, 0, 0, 0, 0, 0, 0} }
