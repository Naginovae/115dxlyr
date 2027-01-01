package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"math"
)

// The 115-119 native routine was recovered in the previous 115 service
// source (Cn110FameR22.cs NativeUpgradeValue115). The 56.7 scripts retain
// the corresponding equipment level/type and forging equivalence, but do
// not expose the primary reinforcement formula constants. Keep this legacy
// native-compatibility algorithm isolated; do not confuse it with current
// fusion [reinforce fame value] rows which have a different meaning.
type NativeUpgradeFame567 struct{ forge map[byte]byte }

func LoadNativeUpgradeFame567(a *pvf.Archive) (*NativeUpgradeFame567, error) {
	t, e := a.Tokens("etc/famevalueinfo.etc")
	if e != nil {
		return nil, e
	}
	var f []pvf.Token
	for i, x := range t {
		if x.Type != 3 || x.Text != "[correspond list]" {
			continue
		}
		j := i + 1
		for j < len(t) && !(t[j].Type == 3 && t[j].Text == "[/correspond list]") {
			j++
		}
		if j == len(t) {
			return nil, fmt.Errorf("unterminated forging correspondence")
		}
		block := t[i+1 : j]
		typ := section(block, "[type]")
		cor := section(block, "[correspond type]")
		if len(typ) == 1 && typ[0].Text == "separate upgrade" && len(cor) == 1 && cor[0].Text == "normal upgrade" {
			if f != nil {
				return nil, fmt.Errorf("ambiguous forging correspondence")
			}
			f = section(block, "[level condition formula]")
		}
	}
	if len(f) < 4 || len(f)%2 != 0 || f[0].Type != 0 || f[1].Type != 0 || f[0].Value != 115 || f[1].Value < 119 {
		return nil, fmt.Errorf("missing authored 115 forging fame correspondence")
	}
	out := &NativeUpgradeFame567{forge: map[byte]byte{}}
	for i := 2; i < len(f); i += 2 {
		if f[i].Type != 0 || f[i+1].Type != 0 || f[i].Value < 1 || f[i].Value > 255 || f[i+1].Value < 1 || f[i+1].Value > 31 {
			return nil, fmt.Errorf("invalid forging equivalence")
		}
		key := byte(f[i].Value)
		if _, ok := out.forge[key]; ok {
			return nil, fmt.Errorf("duplicate forging equivalence")
		}
		out.forge[key] = byte(f[i+1].Value)
	}
	return out, nil
}
func ordinaryUpgradeType567(kind string) bool {
	switch kind {
	case "[weapon]", "[coat]", "[pants]", "[shoulder]", "[shoes]", "[waist]", "[amulet]", "[wrist]", "[ring]", "[support]", "[magic stone]", "[earring]":
		return true
	}
	return false
}
func upgradeNative115Reference567(level int32, kind string, step byte, amplified bool) uint32 {
	if level < 115 || level > 119 || step == 0 || step > 31 || !ordinaryUpgradeType567(kind) {
		return 0
	}
	factor := float32(1)
	switch {
	case step <= 7:
		factor = .2
	case step <= 9:
		factor = .3
	case step == 10:
		factor = .38
	case step == 11:
		factor = .68
	}
	basis, typ := float32(59.5), float32(.34)
	if kind == "[weapon]" {
		basis, typ = 74.41667, 1.06
	}
	amp := float32(.9)
	if amplified {
		amp = 1
	}
	first := float32(math.Ceil(float64(float32(step) * basis * factor * amp * typ)))
	scale := float32(math.Pow(float64(float32(1.01)), float64(level-105)))
	return uint32(math.Ceil(float64(first * scale)))
}
func (c *NativeUpgradeFame567) Value(def Item, reinforcement, amp, forge byte) uint32 {
	if c == nil || def.Stackable || !ordinaryUpgradeType567(def.Kind) || len(def.Source.Cells) == 0 {
		return 0
	}
	for _, t := range def.Source.Cells {
		if t.Type == 3 && t.Text == "[fame value exclusion]" {
			return 0
		}
	}
	normal := upgradeNative115Reference567(def.MinimumLevel, def.Kind, reinforcement, amp >= 1 && amp <= 4)
	var forged uint32
	if def.Kind == "[weapon]" {
		allowed := true
		for _, t := range section(def.Source.Cells, "[impossible contents]") {
			if t.Text == "separate upgrade" {
				allowed = false
			}
		}
		if allowed {
			forged = upgradeNative115Reference567(def.MinimumLevel, def.Kind, c.forge[forge], false)
		}
	}
	return max(normal, forged)
}
