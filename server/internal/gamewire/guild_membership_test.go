package gamewire

import (
	"encoding/binary"
	"testing"
)

func TestGuildMembershipParserRejectsMalformed(t *testing.T) {
	for _, x := range []struct {
		op   uint16
		body []byte
	}{
		{68, []byte{1}}, {303, []byte{1}}, {156, []byte{8, 0, 0, 0, 1}}, {156, []byte{1, 0, 0, 0, 0}}, {348, nil}, {350, []byte{0, 0, 0, 0, 0}}, {153, nil}, {1445, nil}, {737, []byte{0, 0, 0, 0}},
	} {
		if _, e := ParseGuildMembershipRequest(x.op, x.body); e == nil {
			t.Fatalf("accepted malformed C%d %x", x.op, x.body)
		}
	}
	b := binary.LittleEndian.AppendUint32(nil, 4)
	b = append(b, []byte("Name")...)
	r, e := ParseGuildMembershipRequest(156, b)
	if e != nil || r.Name != "Name" {
		t.Fatal(r, e)
	}
	if len(GuildNameCheckCN(true)) != 16 || GuildNameCheckCN(false)[1] != 1 || len(GuildApproveReplyCN(38, 1, 2)) != 8 || len(GuildApproveReplyCN(0, 1, 2)) != 6 {
		t.Fatal("source response shape")
	}
}
