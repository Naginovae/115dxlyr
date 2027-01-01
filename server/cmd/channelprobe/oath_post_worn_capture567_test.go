package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Replay actual 56.7.15 packet dumps, not fabricated UI interactions.
// Native N2833 reader consumes the same 15 oath bytes as mode1 state,
// but additionally calls the local-actor and oath-window refresh routines.
// A post-worn refresh must follow the full N14 containing the real slot49.
func TestOathPostWornCapture567(t *testing.T) {
	dir := os.Getenv("DNF_OATH_UI_CAPTURE_DIR")
	if dir == "" {
		t.Skip("set DNF_OATH_UI_CAPTURE_DIR to the real packet capture directory")
	}
	role, item := 1, uint32(100610079)
	if len(os.Getenv("DNF_OATH_UI_CAPTURE_ROLE")) > 0 {
		n, err := strconv.Atoi(os.Getenv("DNF_OATH_UI_CAPTURE_ROLE"))
		if err != nil || n <= 0 {
			t.Fatal("invalid capture role")
		}
		role = n
	}
	if len(os.Getenv("DNF_OATH_UI_CAPTURE_ITEM")) > 0 {
		n, err := strconv.ParseUint(os.Getenv("DNF_OATH_UI_CAPTURE_ITEM"), 10, 32)
		if err != nil || n == 0 {
			t.Fatal("invalid capture oath item")
		}
		item = uint32(n)
	}
	legacy := os.Getenv("DNF_OATH_UI_CAPTURE_EXPECT_POST_WORN") == "0"
	f, err := os.Open(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	type event struct {
		Kind     string `json:"kind"`
		Command  int    `json:"command"`
		Type     int    `json:"type"`
		Sequence int    `json:"sequence"`
		Role     int    `json:"role"`
		Fixture  string `json:"fixture"`
	}
	oathSlot := make([]byte, 6)
	binary.LittleEndian.PutUint16(oathSlot, 49)
	binary.LittleEndian.PutUint32(oathSlot[2:], item)
	var session, detailSeq, wornSeq, afterSeq int
	var activeState []byte
	count := 0
	finish := func() {
		if session == 0 || wornSeq == 0 {
			return
		}
		count++
		t.Logf("selection %d mode1 %d worn %d subsequent N2833 %d", session, detailSeq, wornSeq, afterSeq)
		if legacy && afterSeq != 0 || !legacy && afterSeq == 0 {
			t.Errorf("selection %d: expected post-worn N2833=%t, got %t", session, !legacy, afterSeq != 0)
		}
	}
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 32768), 8<<20)
	for s.Scan() {
		var e event
		if err := json.Unmarshal(s.Bytes(), &e); err != nil {
			t.Fatal(err)
		}
		if e.Kind != "server_packet_sent" || e.Role != role {
			continue
		}
		if e.Command == 4 && e.Type == 1 {
			finish()
			session, detailSeq, wornSeq, afterSeq = e.Sequence, 0, 0, 0
			activeState = nil
			continue
		}
		if session == 0 || e.Type != 0 || e.Command != 2 && e.Command != 14 && e.Command != 2833 {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, filepath.Base(e.Fixture)))
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case e.Command == 2 && len(raw) >= 257 && raw[0] == 1 && binary.LittleEndian.Uint32(raw[242:]) != 0:
			detailSeq = e.Sequence
			activeState = bytes.Clone(raw[242:257])
		case e.Command == 14 && len(raw) >= 3 && raw[0] == 3 && bytes.Contains(raw[3:], oathSlot) && detailSeq > 0:
			if wornSeq == 0 {
				wornSeq = e.Sequence
			}
		case e.Command == 2833 && wornSeq > 0:
			if len(raw) != 16 || !bytes.Equal(raw[:15], activeState) {
				t.Errorf("N2833 %d does not match actual mode1 oath state: %x != %x", e.Sequence, raw, activeState)
			} else {
				afterSeq = e.Sequence
			}
		}
	}
	if err := s.Err(); err != nil {
		t.Fatal(err)
	}
	finish()
	if count == 0 {
		t.Fatal("capture contains no complete selected role with the specified oath")
	}
}
