package catalog

import (
	"encoding/base64"
	"fmt"
)

type ParadoxCatalog567 struct{ Types []byte }

func LoadParadox567(checksum string) (ParadoxCatalog567, error) {
	var r ParadoxCatalog567
	if checksum != ParadoxSource567 {
		return r, fmt.Errorf("paradox source mismatch")
	}
	b, e := base64.StdEncoding.DecodeString(paradoxStageTypes567)
	if e != nil || len(b) != 8750 {
		return r, fmt.Errorf("invalid paradox board source")
	}
	for i, v := range b {
		if v > 15 || i%7 == 3 && v != 1 || i%7 != 3 && v == 1 {
			return r, fmt.Errorf("invalid paradox node")
		}
	}
	r.Types = b
	return r, nil
}
func (r ParadoxCatalog567) Node(region, preset, area, cell byte) (byte, error) {
	if len(r.Types) != 8750 || region >= 50 || preset >= 5 || area >= 5 || cell >= 7 {
		return 0, fmt.Errorf("invalid paradox node")
	}
	return r.Types[(int(region)*5+int(preset))*35+int(area)*7+int(cell)], nil
}
func ParadoxMercenaryLevel567(points uint64) byte {
	lv := byte(1)
	for i, v := range ParadoxThresholds567 {
		if points >= uint64(v) {
			lv = byte(i + 1)
		}
	}
	return lv
}
