package characters

import (
	"encoding/hex"
	"testing"
)

func TestDecodeNativeCloneClearMove(t *testing.T) {
	for _, raw := range []string{
		"0117000000000001000000030100d9b10d0600000000ffffffff000001000000",
		"0116000000000001000000030000358a0d0600000000ffffffff000001000000",
		"0118000000000001000000030200efd70d0600000000ffffffff000001000000",
		"011a00000000000100000003030098c70c0600000000ffffffff000001000000",
		"0119000000000001000000030600ea140d0600000000ffffffff000001000000",
	} {
		b, e := hex.DecodeString(raw)
		if e != nil {
			t.Fatal(e)
		}
		m, e := DecodeBagMove(b)
		if e != nil || m.AppearanceFlag != 1 || m.FromID != 0 || m.ToSpace != 3 || m.FromSpace != 1 || m.Amount != 1 || m.ToID == 0 {
			t.Fatal(e, m)
		}
		for _, offset := range []int{26, 27, 29, 30, 31} {
			x := append([]byte(nil), b...)
			x[offset] = 1
			if _, e := DecodeBagMove(x); e == nil {
				t.Fatal("unrecognized option accepted", offset)
			}
		}
	}
}
