package gamewire

import (
	"encoding/binary"
	"fmt"
)

// Old authorized 56.2.17 implementation proved these body shapes. They are
// candidates for observing V7; do not advertise them as exact567 responses.
type Legacy83_95Command567 struct {
	Channel uint32
	ID      uint16
	Value   uint32
}

func DecodeLegacy83_95Candidate567(channel uint32, id uint16, p []byte) (Legacy83_95Command567, error) {
	out := Legacy83_95Command567{Channel: channel, ID: id}
	switch {
	case channel == 83 && id == 2065, channel == 95 && id == 2164:
		if len(p) == 0 {
			return out, nil
		}
	case channel == 95 && id == 2165:
		if len(p) == 8 && zeroLegacy567(p[4:]) {
			out.Value = binary.LittleEndian.Uint32(p)
			if out.Value >= 109117556 && out.Value <= 109117564 {
				return out, nil
			}
		}
	case channel == 95 && id == 2166:
		if len(p) == 16 && p[0] == 0 && binary.LittleEndian.Uint32(p[1:5]) == 23 && zeroLegacy567(p[9:]) {
			out.Value = binary.LittleEndian.Uint32(p[5:9])
			if out.Value <= 4 {
				return out, nil
			}
		}
	}
	return Legacy83_95Command567{}, fmt.Errorf("legacy candidate invalid channel/op/body")
}
func zeroLegacy567(p []byte) bool {
	for _, b := range p {
		if b != 0 {
			return false
		}
	}
	return true
}
func Legacy83_95PartyModeCandidate567(channel uint32, p []byte) (byte, error) {
	if channel != 83 && channel != 95 {
		return 0, fmt.Errorf("legacy candidate channel")
	}
	if e := ValidateMichaelaPartyCreate(p); e != nil {
		return 0, e
	}
	n := int(binary.LittleEndian.Uint32(p[2:6]))
	f := p[6+n:]
	if len(f) < 29 || f[0] < 1 || f[0] > 4 {
		return 0, fmt.Errorf("legacy candidate party extent")
	}
	if channel == 83 && (f[9] != 12 || f[0] != 1 && f[0] != 4) || channel == 95 && f[9] != 20 {
		return 0, fmt.Errorf("legacy candidate party mode")
	}
	return f[9], nil
}
