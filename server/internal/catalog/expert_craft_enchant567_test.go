package catalog

import "testing"

func TestExpertCraftQuotes567(t *testing.T) {
	for _, v := range []struct {
		kind   byte
		id     uint32
		input  int
		output uint32
	}{{2, 2600149, 2, 1110}, {4, 2600083, 1, 2600029}} {
		r, err := ExpertCraftQuote567(v.id, ExpertInitial{Type: v.kind, Level: 1}, 115)
		if err != nil || len(r.Input) != v.input || len(r.Output) != 1 || r.Output[0].Item != v.output {
			t.Fatal(r, err)
		}
		if _, err = ExpertCraftQuote567(v.id, ExpertInitial{Type: 3, Level: 1}, 115); err == nil {
			t.Fatal("wrong profession")
		}
	}
}
func TestExpertEnchantNativeRules567(t *testing.T) {
	s := ExpertInitial{Type: 1, Level: 1, Endurance: 300}
	r, err := RollExpertEnchant567(s, 115, 10015129, 3619, 0, func(n int) int { return 0 })
	if err != nil || !r.Success || r.State.Experience != 3 || len(r.Materials) != 2 || r.Materials[0].Item != 3227 || r.Materials[0].Count != 5 {
		t.Fatal(r, err)
	}
	if _, err = RollExpertEnchant567(s, 115, 10015130, 3619, 0, func(int) int { return 0 }); err == nil {
		t.Fatal("wrong rarity")
	}
	if _, err = RollExpertEnchant567(s, 115, 10015129, 99999999, 0, func(int) int { return 0 }); err == nil {
		t.Fatal("unlisted card")
	}
}
