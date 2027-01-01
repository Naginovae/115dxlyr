package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestGuildTrainerNativeEffectEvidence567(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("native PVF cache required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	if r.TrainerMatchBuff != 1281 {
		t.Fatal("current PVF 1281 definition not accepted", r.TrainerMatchBuff)
	}
	for id := uint32(5001); id <= 5016; id++ {
		b := r.Benefits[id]
		if b.NPC != 400001064 || len(b.Params) != 3 || b.Params[0] != 1281 {
			t.Fatal(id, b)
		}
		t.Logf("trainer %d: %s tier=%d buff=%d value=%d costs=%d/%d", id, b.Type, b.MinLevel, b.Params[0], b.Params[2], b.Cost1, b.Cost2)
	}
	tokens, e := a.Tokens("etc/variousbufflist.etc")
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for i, x := range tokens {
		if n >= 26 {
			break
		}
		if x.Type == 0 && x.Value >= 1276 && x.Value <= 1281 {
			lo, hi := max(0, i-6), min(len(tokens), i+8)
			var b strings.Builder
			for _, y := range tokens[lo:hi] {
				if y.Text != "" {
					b.WriteString(y.Text + " ")
				} else {
					b.WriteString(y.Reference + " ")
				}
			}
			t.Logf("variousbuff token %d value=%d adjacent=%s", i, x.Value, b.String())
			if x.Value == 1280 || x.Value == 1281 {
				var block []string
				for _, v := range tokens[i:min(i+100, len(tokens))] {
					block = append(block, fmt.Sprintf("%d:%d:%s:%s", v.Type, v.Value, v.Text, v.Reference))
					if v.Type == 3 && v.Text == "[/index]" {
						break
					}
				}
				t.Logf("BUFF BLOCK %d %s", x.Value, strings.Join(block, " | "))
			}
			n++
		}
	}
	if n == 0 {
		t.Fatal("no matching buff ids")
	}
}
