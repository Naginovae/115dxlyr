package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestSocialWire(t *testing.T) {
	b := make([]byte, 7)
	b[0] = 38
	b = socialDString(b, []byte("hello"))
	b = socialDString(b, []byte("Bob"))
	name, txt, e := DecodeSocialWhisper(b)
	if e != nil || name != "Bob" || string(txt) != "hello" {
		t.Fatal(name, string(txt), e)
	}
	out, e := SocialWhisper("Alice", "Bob", txt)
	if e != nil || len(out)%16 != 0 || !bytes.Contains(out, []byte("Alice")) || !bytes.Contains(out, []byte("Bob")) {
		t.Fatal(out, e)
	}
	req := make([]byte, 16)
	inv, e := SocialPartyInvite(10, 1234, 3, req)
	if e != nil || len(inv) != 34 || binary.LittleEndian.Uint16(inv) != 10 || binary.LittleEndian.Uint32(inv[24:]) != 1234 {
		t.Fatal(inv, e)
	}
	p, e := SocialPartyRoster(1, 1, 2, SocialPartyOptions{Capacity: 4, Title: []byte("Party")}, []SocialPartyMember{{Seat: 0, Actor: 10, Used: 1, Limit: 188}, {Seat: 1, Actor: 20, Used: 4, Limit: 188}}, 1)
	if e != nil || !bytes.Contains(p, []byte("Party")) || binary.LittleEndian.Uint16(p[4:]) != 1 {
		t.Fatal(p, e)
	}
	_, e = SocialPartyRoster(1, 1, 2, SocialPartyOptions{Capacity: 4}, []SocialPartyMember{{Seat: 0, Actor: 10, Limit: 188}}, 1)
	if e == nil {
		t.Fatal("missing leader")
	}
}
