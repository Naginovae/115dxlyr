package gamewire

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDisguiseAppearance567Actual(t *testing.T) {
	d := os.Getenv("DNF_EXPERT_CAPTURE_DIR")
	if d == "" {
		t.Skip("actual capture")
	}
	f, e := os.Open(filepath.Join(d, "events.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 32768), 8<<20)
	for sc.Scan() {
		var v struct {
			Kind                string
			Role, Command, Type int
			Fixture             string
		}
		if e = json.Unmarshal(sc.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		if v.Kind != "server_packet_sent" || v.Role != 1 || v.Command != 2 || v.Type != 0 {
			continue
		}
		b, e := os.ReadFile(filepath.Join(d, filepath.Base(v.Fixture)))
		if e != nil {
			t.Fatal(e)
		}
		if len(b) < 400 || b[0] != 0 {
			continue
		}
		common := append(append([]byte(nil), b[:183]...), b[187:]...)
		at, e := ActorEmblemOffset567(common)
		if e != nil {
			continue
		}
		at -= 69
		changed, e := WithDisguiseAppearance567(common, 1, 2, 109018200)
		if e != nil {
			t.Fatal(e)
		}
		if changed[at] != 2 || binary.LittleEndian.Uint32(changed[at+1:]) != 109018200 || !bytes.Equal(changed[:at], common[:at]) || !bytes.Equal(changed[at+5:], common[at+5:]) {
			t.Fatal("unrelated actor bytes changed")
		}
		if _, e = WithDisguiseAppearance567(common, 2, 2, 109018200); e == nil {
			t.Fatal("other role accepted")
		}
		clear, e := WithDisguiseAppearance567(changed, 1, 0, 0)
		if e != nil || !bytes.Equal(clear[at:at+5], make([]byte, 5)) {
			t.Fatal("clear", e)
		}
		wire, e := ActorBasic567(changed)
		if e != nil || wire[at+4] != 2 || binary.LittleEndian.Uint32(wire[at+5:]) != 109018200 {
			t.Fatal("expanded body invalid", e)
		}
		t.Logf("native disguise offset %d, unrelated appearance unaffected", at)
		return
	}
	t.Fatal("actual role1 actor not found")
}
func TestDisguiseRequests567(t *testing.T) {
	b := make([]byte, 16)
	b[0] = 2
	binary.LittleEndian.PutUint32(b[1:], 109018200)
	binary.LittleEndian.PutUint32(b[5:], 10403107)
	if r, e := ParseDisguiseRequest567(b); e != nil || r.Kind != 2 || r.Form != 109018200 || r.Item != 10403107 {
		t.Fatal(r, e)
	}
	b[15] = 1
	if _, e := ParseDisguiseRequest567(b); e == nil {
		t.Fatal("trailer accepted")
	}
	if ParseDisguiseClear567(b) || !ParseDisguiseClear567(make([]byte, 16)) || !ParseDisguiseClear567(nil) {
		t.Fatal("invalid clear")
	}
	reg := make([]byte, 80)
	binary.LittleEndian.PutUint16(reg, 65)
	binary.LittleEndian.PutUint32(reg[7:], 375)
	reg[63] = 1
	if slot, e := ParseDisguiseRegister567(reg); e != nil || slot != 65 {
		t.Fatal(slot, e)
	}
	ack := DisguiseRegisterReply567(65, 0)
	if len(ack) != 16 || ack[0] != 1 || binary.LittleEndian.Uint16(ack[1:]) != 65 || binary.LittleEndian.Uint32(ack[4:]) != 375 || binary.LittleEndian.Uint32(ack[8:]) != 1 {
		t.Fatal(ack)
	}
}
