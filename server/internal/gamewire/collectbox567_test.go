package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestCollectBoxLegacyWire567(t *testing.T) {
	selectReq, e := DecodeCollectBox567(1015, []byte{20, 0, 0, 0, 0, 0, 0, 0})
	if e != nil || selectReq.Box != 20 {
		t.Fatal(selectReq, e)
	}
	place := binary.LittleEndian.AppendUint32([]byte{20, 0, 94, 0}, 490718472)
	req, e := DecodeCollectBox567(1016, place)
	if e != nil || req.Slot != 94 || req.Item != 490718472 {
		t.Fatal(req, e)
	}
	take := binary.LittleEndian.AppendUint32([]byte{20}, 490718472)
	take = append(take, make([]byte, 11)...)
	taken, e := DecodeCollectBox567(1017, take)
	if e != nil || taken.Item != req.Item {
		t.Fatal(taken, e)
	}
	for _, bad := range [][]byte{take[:5], append(append([]byte(nil), take[:15]...), 1)} {
		if _, e = DecodeCollectBox567(1017, bad); e == nil {
			t.Fatal("unproven body accepted")
		}
	}
	s := characters.CollectBoxSnapshot567{Box: 20, ExpiresAt: characters.CollectBoxPermanentExpiry567, Items: []uint32{490718472}}
	body, e := CollectBoxSnapshotWire567(s)
	want := binary.LittleEndian.AppendUint32([]byte{20, 1, 20}, CollectBoxWirePermanent567)
	want = binary.LittleEndian.AppendUint32(append(want, 1), 490718472)
	if e != nil || !bytes.Equal(body, want) || len(body) != 12 {
		t.Fatal(body, want, e)
	}
	ack, e := CollectBoxReply567(1016, req, s, true)
	if e != nil || len(ack) != 8 || ack[0] != 1 || ack[1] != 20 || binary.LittleEndian.Uint16(ack[2:]) != 94 || binary.LittleEndian.Uint32(ack[4:]) != req.Item {
		t.Fatal(ack, e)
	}
	ack, e = CollectBoxReply567(1017, taken, s, true)
	if e != nil || len(ack) != 16 || binary.LittleEndian.Uint32(ack[4:]) != req.Item {
		t.Fatal(ack, e)
	}
	s.Items = append(s.Items, s.Items[0])
	if _, e = CollectBoxSnapshotWire567(s); e == nil {
		t.Fatal("duplicate orb notification accepted")
	}
}
