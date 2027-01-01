package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

// Legacy C236/C240 success envelopes are opt-in only in the 56.7 gateway.
func ExpertMachineReply567(opcode uint16, result characters.ExpertMachineResult567) ([]byte, error) {
	if opcode != 236 && opcode != 240 {
		return nil, fmt.Errorf("invalid machine command")
	}
	b := []byte{1}
	b = binary.LittleEndian.AppendUint32(b, result.Gold)
	if opcode == 240 {
		b = binary.LittleEndian.AppendUint32(b, result.State.Level)
	}
	return binary.LittleEndian.AppendUint32(b, result.State.Endurance), nil
}
func ExpertMachineFailure567(code uint16) []byte {
	return binary.LittleEndian.AppendUint16([]byte{0}, code)
}
