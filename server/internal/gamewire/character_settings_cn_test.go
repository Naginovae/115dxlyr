package gamewire

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"testing"
)

func TestCharacterSettingsCNReferenceSnapshotAndAck(t *testing.T) {
	body, e := CharacterSettingsSnapshotCN(map[byte]map[uint16]uint16{5: {2: 86, 171: 1, 172: 0, 105: 65535}, 18: {2: 0}, 19: {3: 31}, 20: {127: 7}})
	if e != nil {
		t.Fatal(e)
	}
	if len(body) != 5121 || binary.LittleEndian.Uint16(body[1:]) != 4 || !bytes.Equal(body[3:7], []byte{5, 1, 1, 0}) {
		t.Fatalf("header %x len%d", body[:7], len(body))
	}
	if binary.LittleEndian.Uint16(body[349:]) != 1 || body[530] != 1 || binary.LittleEndian.Uint16(body[351:]) != 0 || body[531] != 1 || binary.LittleEndian.Uint16(body[7:]) != 65535 || body[359] != 0 || binary.LittleEndian.Uint16(body[217:]) != 65535 || body[464] != 1 {
		t.Fatal("missing real values/presence or synthetic flags")
	}
	for _, x := range []struct {
		start    int
		group    byte
		cap, key int
		value    uint16
	}{{535, 18, 6, 2, 0}, {557, 19, 128, 3, 31}, {945, 20, 128, 127, 7}} {
		if body[x.start] != x.group || body[x.start+2] != 1 || binary.LittleEndian.Uint16(body[x.start+4+2*x.key:]) != x.value || body[x.start+4+2*x.cap+x.key] != 1 {
			t.Fatalf("group %d invalid", x.group)
		}
	}
	empty, e := CharacterSettingsSnapshotCN(nil)
	if e != nil || empty[5] != 0 || empty[530] != 0 || binary.LittleEndian.Uint16(empty[349:]) != 65535 {
		t.Fatal("new role falsely completed", e)
	}
	if _, e = CharacterSettingsSnapshotCN(map[byte]map[uint16]uint16{6: {171: 1}}); e == nil {
		t.Fatal("group6 conflated")
	}
	packed, ok, e := PackNotificationCN(0, 2821, body)
	if e != nil || !ok {
		t.Fatal("N2821 not packed", e)
	}
	z, e := zlib.NewReader(bytes.NewReader(packed))
	if e != nil {
		t.Fatal(e)
	}
	plain, e := io.ReadAll(z)
	z.Close()
	if e != nil || !bytes.Equal(plain, body) {
		t.Fatal("N2821 compressed incorrectly", e)
	}
	request := []byte{0, 0, 5, 0, 1, 0, 0, 0, 171, 0, 1, 0, 0, 0, 0, 0}
	group, rows, e := ParseCharacterSettingsCN(request)
	if e != nil || group != 5 || rows[171] != 1 || len(rows) != 1 {
		t.Fatal(group, rows, e)
	}
	ack, e := CharacterSettingsAckCN(request)
	want := make([]byte, 32)
	want[0], want[2], want[10], want[13], want[17], want[19], want[22] = 1, 5, 1, 1, 171, 1, 3
	if e != nil || !bytes.Equal(ack, want) {
		t.Fatalf("ack %x want %x %v", ack, want, e)
	}
	request[2] = 19
	request[8] = 3
	if ack, e = CharacterSettingsAckCN(request); e != nil || len(ack) != 0 {
		t.Fatal("non-guide options ack", ack, e)
	}
	request[2] = 6
	if _, _, e = ParseCharacterSettingsCN(request); e == nil {
		t.Fatal("unverified group accepted")
	}
	request[2] = 5
	request[8] = 176
	if _, _, e = ParseCharacterSettingsCN(request); e == nil {
		t.Fatal("invalid key accepted")
	}
}

// Stage43 fixture: these are the exact observed group values in N2821 for
// request 1798712633903627300, send 31. Its old packet put guide171 presence
// at 528 and the next group at 532. The native parser reads them at 530/535.
func TestCharacterSettingsCNStage43Native176Fixture(t *testing.T) {
	groups := map[byte]map[uint16]uint16{
		5:  {0: 1, 1: 1, 2: 86, 3: 114, 4: 245, 5: 113, 6: 8, 94: 3, 101: 1, 102: 65535, 103: 1, 104: 86, 106: 86, 109: 3, 125: 0, 137: 3, 138: 1, 152: 1, 167: 1, 171: 1, 172: 0},
		18: {2: 0},
		19: {0: 5, 1: 9, 2: 25, 3: 31, 4: 65, 5: 68, 6: 72, 7: 73, 8: 97, 9: 98, 10: 235, 11: 236, 12: 258},
		20: {},
	}
	corrected, err := CharacterSettingsSnapshotCN(groups)
	if err != nil {
		t.Fatal(err)
	}
	// The native group's 3-byte prefix then 0x211-byte payload is explicit.
	if corrected[3] != 5 || corrected[4] != 1 || corrected[5] != 1 || binary.LittleEndian.Uint16(corrected[349:351]) != 1 || corrected[530] != 1 || corrected[531] != 1 || corrected[535] != 18 {
		t.Fatalf("native parser would ignore guide171: %x", corrected[524:540])
	}
	// Unset new key175 must not be invented as completed.
	if binary.LittleEndian.Uint16(corrected[357:359]) != 65535 || corrected[534] != 0 {
		t.Fatal("new guide falsely completed")
	}
	if corrected[557] != 19 || corrected[945] != 20 || corrected[1333] != 0 {
		t.Fatal("shifted native option group boundaries")
	}
	// Reproduce the old stage43 byte layout from the same real values and
	// verify the failure at the exact offset used by native group5 parser.
	old := make([]byte, len(corrected))
	copy(old[:357], corrected[:357])
	copy(old[357:532], corrected[359:534])
	copy(old[532:], corrected[535:])
	if old[528] != 1 || old[530] != 0 || old[532] != 18 || old[535] != 0 {
		t.Fatalf("stage43 fixture mismatch %x", old[524:540])
	}
	groups[5][175] = 1
	last, err := CharacterSettingsSnapshotCN(groups)
	if err != nil || binary.LittleEndian.Uint16(last[357:359]) != 1 || last[534] != 1 {
		t.Fatal("native new key175 unsupported", err)
	}
	// Actual stage43 C2377 prefix is d1000544; it does not alter scope.
	req := []byte{0xd1, 0, 5, 0x44, 1, 0, 0, 0, 171, 0, 1, 0, 0, 0, 0, 0}
	group, values, err := ParseCharacterSettingsCN(req)
	if err != nil || group != 5 || values[171] != 1 {
		t.Fatal(group, values, err)
	}
	req[8] = 175
	group, values, err = ParseCharacterSettingsCN(req)
	if err != nil || group != 5 || values[175] != 1 {
		t.Fatal(group, values, err)
	}
}
