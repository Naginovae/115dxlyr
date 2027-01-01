package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestCubeContractWireShapes(t *testing.T) {
	b := make([]byte, 16)
	b[0], b[1] = 4, 3
	op, c, e := DecodeCubeContractSelection(b)
	if e != nil || op != 4 || c != 3 {
		t.Fatal(e)
	}
	ack := CubeContractSelectionReply(op, c, true)
	if len(ack) != 16 || !bytes.Equal(ack[:3], []byte{1, 4, 3}) {
		t.Fatal(ack)
	}
	snap := CubeContractSnapshot(c)
	if len(snap) != 8 || snap[1] != 3 {
		t.Fatal(snap)
	}
	no := CubeContractSelectionReply(op, c, false)
	if binary.LittleEndian.Uint16(no[1:]) != 19 {
		t.Fatal(no)
	}
	for _, r := range []byte{3, 5} {
		b := SkillMaterialReplyReason(0, 367, 1, r, true)
		if !bytes.Contains(b, []byte{24, r}) {
			t.Fatal(r, b)
		}
	}
}
