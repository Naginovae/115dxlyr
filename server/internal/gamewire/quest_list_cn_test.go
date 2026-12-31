package gamewire

import (
	"bytes"
	"compress/zlib"
	"dnflocal/internal/characters"
	"encoding/binary"
	"io"
	"testing"
)

func TestMainStoryQuestListCN(t *testing.T) {
	var states []characters.QuestState
	for i := 1; i <= 895; i++ {
		states = append(states, characters.QuestState{ID: uint16(i), Status: "completed"})
	}
	body := CompletedQuests(states)
	for _, tc := range []struct {
		kind byte
		id   uint16
		body []byte
	}{
		{0, 342, body[:24]}, {1, 342, body}, {0, 291, body}, {0, 21, body},
	} {
		raw, packed, err := PackQuestListCN(tc.kind, tc.id, tc.body)
		if err != nil || packed || !bytes.Equal(raw, tc.body) {
			t.Fatal("altered unrelated notification")
		}
	}
	raw, packed, err := PackQuestListCN(0, 342, body)
	if err != nil || !packed || len(raw) >= len(body) {
		t.Fatal("large 342 not compressed", err)
	}
	frame := QuestListFrameCN(raw)
	if frame[0] != 0 || binary.LittleEndian.Uint16(frame[1:]) != 342 || frame[15] != 1 || int(binary.LittleEndian.Uint32(frame[3:])) != len(frame) {
		t.Fatal("incorrect notification header")
	}
	r, err := zlib.NewReader(bytes.NewReader(frame[16:]))
	if err != nil {
		t.Fatal(err)
	}
	restored, err := io.ReadAll(r)
	if err != nil || r.Close() != nil || !bytes.Equal(restored, body) {
		t.Fatal("corrupt quest list")
	}
}
