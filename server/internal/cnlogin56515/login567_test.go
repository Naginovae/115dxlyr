package cnlogin56515

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"
)

// Keep the existing synthetic CMD1 fixture and replace just its two build
// words. Fail visibly if the fixture ever stops identifying a unique pair.
func fixtureVersion567(t *testing.T, account string, words [2]uint32) []byte {
	t.Helper()
	p := buildLogin1Plain(account)
	old := appendU32(appendU32(nil, OfficialVersionMajor), OfficialVersionMinor)
	if bytes.Count(p, old) != 1 {
		t.Fatal("ambiguous synthetic CMD1 version")
	}
	at := bytes.Index(p, old)
	binary.LittleEndian.PutUint32(p[at:], words[0])
	binary.LittleEndian.PutUint32(p[at+4:], words[1])
	return p
}

func firstGateFixture567(id uint16) []byte {
	const value = "synthetic-gate"
	body := buildGate2496Plain(value)
	if id == CommandGate2497 {
		return padTo(body[:7*4+8+2+len(value)], 8)
	}
	return body
}

func TestFirstGate567FrameBoundaries(t *testing.T) {
	// Seven counted strings, a scalar and two flags occupy 38 bytes plus
	// the synthetic string data. The 56.7.15 client sends a 104-byte frame.
	const fieldBytes = 64
	body := buildGate2496Plain(string(bytes.Repeat([]byte{'a'}, fieldBytes)))
	if len(body) != 112 {
		t.Fatalf("unexpected legacy length %d", len(body))
	}
	modern := bytes.Clone(body[:104])
	if _, err := DecodeFirstGate(CommandGate2497, modern); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeGate2496(modern); !errors.Is(err, ErrDecode) {
		t.Fatal("old command accepted the wrong alignment")
	}
	dirty := bytes.Clone(modern)
	dirty[103] = 1
	for _, invalid := range [][]byte{body, modern[:103], dirty} {
		if _, err := DecodeFirstGate(CommandGate2497, invalid); !errors.Is(err, ErrDecode) {
			t.Fatal("new command accepted invalid trailing data")
		}
	}
}

func TestOfficialSession567Sequence(t *testing.T) {
	const account = "profile-check"
	if CommandGate2497 != 2497 || CommandGate2496 != 2496 || CommandGate1554 != 1554 || CommandLogin1 != 1 {
		t.Fatal("unexpected login command constants")
	}
	for _, tc := range []struct {
		name    string
		open    func([]byte, byte) (*OfficialSession, error)
		first   uint16
		version [2]uint32
	}{
		{"default", NewOfficialSession, 2496, [2]uint32{56005, 15000}},
		{"56.7.15", NewOfficialSession567, 2497, [2]uint32{56007, 15000}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keys := testSessionKeys(t)
			s, err := tc.open(keys, 22)
			if err != nil {
				t.Fatal(err)
			}
			for _, step := range []struct {
				id   uint16
				body []byte
			}{
				{tc.first, firstGateFixture567(tc.first)},
				{1554, buildGate1554Plain(account, 0, 64, 11)},
				{1, fixtureVersion567(t, account, tc.version)},
			} {
				if s.State() != fmt.Sprintf("expect-%d", step.id) {
					t.Fatalf("unexpected state before %d: %s", step.id, s.State())
				}
				reply, summary, err := s.Process(sealTestClient(t, keys, step.id, step.body))
				if err != nil || summary.Command != step.id {
					t.Fatalf("command %d: got %d, err=%v", step.id, summary.Command, err)
				}
				id, body := decryptServerReply(t, keys, reply)
				if id != step.id || len(body) == 0 || body[0] != 1 {
					t.Fatalf("unexpected reply for %d: id=%d length=%d", step.id, id, len(body))
				}
				if id == 1 {
					if summary.VersionWords != tc.version || summary.ChannelType != 22 || len(body) != 4096 || body[3] != 22 || body[4] != 0 {
						t.Fatalf("version=%v channel=%d length=%d", summary.VersionWords, summary.ChannelType, len(body))
					}
				} else {
					// The existing codec pads the one-byte success payload to
					// eight bytes for 2497 and sixteen for 2496 and 1554.
					size := 16
					if id == CommandGate2497 {
						size = 8
					}
					if len(body) != size || !bytes.Equal(body[1:], make([]byte, size-1)) {
						t.Fatalf("invalid gate reply for %d, length=%d", id, len(body))
					}
				}
			}
			if s.State() != "login-reply-sent" {
				t.Fatalf("final state=%s", s.State())
			}
		})
	}
}

func TestOfficialSession567RejectsCrossProfileAndOrder(t *testing.T) {
	const account = "profile-check"
	modern := [2]uint32{56007, 15000}
	old := [2]uint32{56005, 15000}
	for _, tc := range []struct {
		name     string
		open     func([]byte, byte) (*OfficialSession, error)
		commands []uint16
		words    [2]uint32
		want     error
	}{
		{"new gate on default", NewOfficialSession, []uint16{2497}, old, ErrUnexpected},
		{"old gate on new", NewOfficialSession567, []uint16{2496}, modern, ErrUnexpected},
		{"second first", NewOfficialSession567, []uint16{1554}, modern, ErrUnexpected},
		{"duplicate first", NewOfficialSession567, []uint16{2497, 2497}, modern, ErrUnexpected},
		{"skip second", NewOfficialSession567, []uint16{2497, 1}, modern, ErrUnexpected},
		{"old version on new", NewOfficialSession567, []uint16{2497, 1554, 1}, old, ErrPolicy},
		{"new version on default", NewOfficialSession, []uint16{2496, 1554, 1}, modern, ErrPolicy},
		{"wrong minor", NewOfficialSession567, []uint16{2497, 1554, 1}, [2]uint32{56007, 15001}, ErrPolicy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			keys := testSessionKeys(t)
			s, err := tc.open(keys, 22)
			if err != nil {
				t.Fatal(err)
			}
			for i, id := range tc.commands {
				var body []byte
				switch id {
				case 2496, 2497:
					body = firstGateFixture567(id)
				case 1554:
					body = buildGate1554Plain(account, 0, 64, 11)
				case 1:
					body = fixtureVersion567(t, account, tc.words)
				}
				reply, _, err := s.Process(sealTestClient(t, keys, id, body))
				if i < len(tc.commands)-1 {
					if err != nil || len(reply) == 0 {
						t.Fatalf("unexpected rejection of %d: %v", id, err)
					}
					continue
				}
				if !errors.Is(err, tc.want) || len(reply) != 0 || s.State() != "invalid" {
					t.Fatalf("command %d: err=%v state=%s reply bytes=%d", id, err, s.State(), len(reply))
				}
			}
		})
	}
}
