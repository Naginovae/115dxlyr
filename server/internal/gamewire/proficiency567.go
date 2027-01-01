package gamewire

import (
	"bytes"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
)

// WithProficiencyExperience567 is the opt-in projection candidate of the
// original C# N37 +58 u32/+62 u64 fields into V7's eighty-six-byte logical
// body. The live version-specific proficiency fields still require client
// confirmation. Never append the old ninety-six-byte envelope or alter
// the level, XP/SP/TP, or non-zero unknown fields on the V7 body.
func WithProficiencyExperience567(body []byte, state catalog.ProficiencyState567, rules catalog.Proficiency567) ([]byte, error) {
	if len(body) != 86 || body[0] == 0 || !bytes.Equal(body[58:70], make([]byte, 12)) {
		return nil, fmt.Errorf("unsupported or occupied proficiency N37 fields")
	}
	if err := rules.Validate(state); err != nil {
		return nil, err
	}
	out := append([]byte(nil), body...)
	binary.LittleEndian.PutUint32(out[58:62], state.Level)
	binary.LittleEndian.PutUint64(out[62:70], state.Experience)
	return out, nil
}
