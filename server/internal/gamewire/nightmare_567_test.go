package gamewire

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestNightmareFameAllActualKeys(t *testing.T) {
	b, e := NightmareRequiredFame(71179, []uint32{100004531, 100004530, 100004530})
	if e != nil || len(b) != 60 || binary.LittleEndian.Uint32(b) != 2 {
		t.Fatal(b, e)
	}
	for i, id := range []uint32{100004530, 100004531} {
		o := 4 + i*28
		if binary.LittleEndian.Uint32(b[o:]) != id {
			t.Fatal(id)
		}
		for j := 1; j <= 5; j++ {
			if binary.LittleEndian.Uint32(b[o+4*j:]) != 71179 {
				t.Fatal("fame exponent key")
			}
		}
		if binary.LittleEndian.Uint32(b[o+24:]) != 0x7fffffff {
			t.Fatal("native final sentinel")
		}
	}
}

// The actual stage58 N2399 body ending in a channel109 access violation
// contained two 24-byte rows. Native reader 1454f9f75 consumes 28 each.
func TestNightmareFameStage58NativeExtent(t *testing.T) {
	old, e := hex.DecodeString("02000000b2f2f5050b1601000b1601000b1601000b1601000b160100b3f2f5050b1601000b1601000b1601000b1601000b160100")
	if e != nil {
		t.Fatal(e)
	}
	current, e := NightmareRequiredFame(71179, []uint32{100004530, 100004531})
	if e != nil {
		t.Fatal(e)
	}
	require := func(p []byte) bool {
		if len(p) < 4 {
			return false
		}
		n := binary.LittleEndian.Uint32(p)
		return len(p) == 4+28*int(n)
	}
	if require(old) || !require(current) {
		t.Fatal("native extent accepted old or rejected new body")
	}
	if !bytes.Equal(old[4:28], current[4:28]) || !bytes.Equal(old[28:52], current[32:56]) {
		t.Fatal("authored keys/fame changed while correcting stride")
	}
}
