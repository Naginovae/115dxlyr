package gamewire

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"maps"
	"testing"
)

func TestDisplaySnapshotCN(t *testing.T) {
	want := make([]byte, 8193)
	copy(want, []byte{0, 1, 0, 1, 2, 0, 0})
	copy(want[7:], bytes.Repeat([]byte{0xff}, 596))
	empty, err := DisplaySnapshotCN(nil)
	if err != nil || !bytes.Equal(empty, want) {
		t.Fatalf("incorrect empty account display group: %v", err)
	}

	body, err := DisplaySnapshotCN(map[uint16]uint16{0: 0, 17: 0xffff, 297: 0x1234})
	want[5] = 1
	want[7], want[8], want[601], want[602] = 0, 0, 0x34, 0x12
	want[603], want[620], want[900] = 1, 1, 1
	if err != nil || !bytes.Equal(body, want) {
		t.Fatalf("incorrect display data, presence flags or tail: %v", err)
	}
	if _, err := DisplaySnapshotCN(map[uint16]uint16{298: 1}); err == nil {
		t.Fatal("snapshot accepted out-of-range key")
	}

	raw, packed, err := PackNotificationCN(0, 2820, body)
	if err != nil || !packed {
		t.Fatalf("uncompressed N2820: %v", err)
	}
	frame := PackedNotificationFrameCN(2820, raw)
	if frame[15] != 1 || binary.LittleEndian.Uint16(frame[1:]) != 2820 {
		t.Fatal("incorrect N2820 frame")
	}
	zr, err := zlib.NewReader(bytes.NewReader(frame[16:]))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	if restored, err := io.ReadAll(zr); err != nil || !bytes.Equal(restored, want) {
		t.Fatal("N2820 did not decompress to the original snapshot")
	}
	if _, packed, _ := PackNotificationCN(1, 2820, body); packed {
		t.Fatal("compressed an unrelated response")
	}
	if _, packed, _ := PackNotificationCN(0, 2820, body[:8192]); packed {
		t.Fatal("compressed a partial display snapshot")
	}
}

func TestDisplaySettingsCN(t *testing.T) {
	body := []byte{
		0xab, 1, 1, 0xfe, 3, 0, 0, 0,
		0x29, 1, 0x34, 0x12, 0, 0, 0xff, 0xff,
		17, 0, 0, 0, 0, 0, 0, 0,
	}
	original := bytes.Clone(body)
	values, err := ParseDisplaySettingsCN(body)
	if err != nil || !maps.Equal(values, map[uint16]uint16{297: 0x1234, 0: 0xffff, 17: 0}) {
		t.Fatalf("incorrect settings %v: %v", values, err)
	}
	want := []byte{
		1, 1, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 3, 0, 0, 0,
		0x29, 1, 0x34, 0x12, 0, 3,
		0, 0, 0xff, 0xff, 0, 3,
		17, 0, 0, 0, 0, 3,
		0, 0, 0, 0, 0,
	}
	ack, err := DisplaySettingsAckCN(body)
	if err != nil || !bytes.Equal(ack, want) || !bytes.Equal(body, original) {
		t.Fatalf("incorrect C2377 reply %x: %v", ack, err)
	}
	// With two rows the five-byte extension crosses the 32-byte boundary.
	body[4], want[13] = 2, 2
	clear(want[29:])
	if ack, err := DisplaySettingsAckCN(body[:16]); err != nil || !bytes.Equal(ack, want) {
		t.Fatalf("incorrect padded C2377 reply %x: %v", ack, err)
	}
}

func TestDisplaySettingsCNRejectsMalformedRequests(t *testing.T) {
	for name, body := range map[string][]byte{
		"short":         nil,
		"unaligned":     {0, 1, 1, 0, 1, 0, 0, 0, 0, 0, 0, 0},
		"character":     {0, 0, 1, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		"favorites":     {0, 1, 11, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
		"zero count":    {0, 1, 1, 0, 0, 0, 0, 0},
		"missing row":   {0, 1, 1, 0, 1, 0, 0, 0},
		"large count":   {0, 1, 1, 0, 0xff, 0xff, 0xff, 0xff},
		"key overflow":  {0, 1, 1, 0, 1, 0, 0, 0, 0x2a, 1, 0, 0, 0, 0, 0, 0},
		"duplicate key": {0, 1, 1, 0, 2, 0, 0, 0, 1, 0, 0, 0, 1, 0, 2, 0},
		"bad padding":   {0, 1, 1, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1},
	} {
		if values, err := ParseDisplaySettingsCN(body); err == nil || values != nil {
			t.Errorf("parsed %s", name)
		}
		if ack, err := DisplaySettingsAckCN(body); err == nil || ack != nil {
			t.Errorf("acknowledged %s", name)
		}
	}
}
