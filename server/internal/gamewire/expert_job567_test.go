package gamewire

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
)

func TestExpertJob567ActualCapture(t *testing.T) {
	d := os.Getenv("DNF_EXPERT_CAPTURE_DIR")
	if d == "" {
		t.Skip("actual 567 packet capture required")
	}
	f, e := os.Open(filepath.Join(d, "events.jsonl"))
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	var fixture string
	s := bufio.NewScanner(f)
	s.Buffer(make([]byte, 32768), 8<<20)
	for s.Scan() {
		var v struct {
			Kind                string
			Role, Command, Type int
			Fixture             string
		}
		if e = json.Unmarshal(s.Bytes(), &v); e != nil {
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
			t.Fatal(e)
		}
		at -= 74
		if !bytes.Equal(common[at:at+5], make([]byte, 5)) {
			continue
		}
		fixed, e := WithExpertJob567(common, catalog.ExpertInitial{Type: 3, Experience: 30})
		if e != nil {
			t.Fatal(e)
		}
		if fixed[at] != 3 || binary.LittleEndian.Uint32(fixed[at+1:]) != 30 || !bytes.Equal(fixed[:at], common[:at]) || !bytes.Equal(fixed[at+5:], common[at+5:]) {
			t.Fatal("changed unrelated actor bytes")
		}
		wire, e := ActorBasic567(fixed)
		if e != nil {
			t.Fatal(e)
		}
		if wire[at+4] != 3 || binary.LittleEndian.Uint32(wire[at+5:]) != 30 {
			t.Fatal("567 header offset shifted")
		}
		fixture = v.Fixture
		t.Logf("actual zero type/XP at common offset %d, restored 3/30 only", at)
		break
	}
	if e = s.Err(); e != nil {
		t.Fatal(e)
	}
	if fixture == "" {
		t.Fatal("missing captured zero expert type/XP")
	}
}
