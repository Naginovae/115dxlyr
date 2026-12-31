package gamewire

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"strings"
	"testing"
)

const raidCreate214 = "0f03000000323134000000070000000000000000000000000000000000000000"

func TestRaidCreate214(t *testing.T) {
	p, err := hex.DecodeString(raidCreate214)
	if err != nil {
		t.Fatal(err)
	}
	req, err := DecodeRaidCreate(p)
	if err != nil || req.Raid != 15 || string(req.Title) != "214" || req.Options != [6]byte{0, 0, 0, 7, 0, 0} || req.Filter != 0 || req.Tail != 0 {
		t.Fatalf("captured C656 decoded as %+v, err %v", req, err)
	}
	p[5] = 'x'
	if string(req.Title) != "214" {
		t.Fatal("retained title changed when the receive buffer was reused")
	}

	// Exactly 16 title bytes require no extra padding.
	copy(p[5:], "abcdefghijklmnop")
	p[1] = 16
	copy(p[21:], []byte{1, 0, 0, 7, 2, 0, 0xaa, 0xbb, 0xcc, 0xdd, 9})
	req, err = DecodeRaidCreate(p)
	if err != nil || req.Options != [6]byte{1, 0, 0, 7, 2, 0} || req.Filter != 0xddccbbaa || req.Tail != 9 {
		t.Fatalf("single mode request decoded as %+v, err %v", req, err)
	}
	for _, bad := range [][]byte{nil, p[:15], p[:31], append(bytes.Clone(p), make([]byte, 16)...), make([]byte, 16)} {
		if _, err := DecodeRaidCreate(bad); err == nil {
			t.Errorf("accepted bad create extent %x", bad)
		}
	}
	p[5] = 0
	if _, err := DecodeRaidCreate(p); err == nil {
		t.Error("accepted NUL in title")
	}
	for _, n := range []uint32{17, 256, 0xffffffff} {
		binary.LittleEndian.PutUint32(p[1:], n)
		if _, err := DecodeRaidCreate(p); err == nil {
			t.Errorf("accepted impossible title length %d", n)
		}
	}
}

func raidRoster214() RaidRoster {
	return RaidRoster{
		Key:     RaidKey(0x4532, 2, 121),
		Request: RaidCreateRequest{Raid: 15, Title: []byte("214"), Options: [6]byte{0, 0, 0, 7, 0, 0}},
		Actor:   214, Name: "米尔", Profession: 3, PackedGrowth: 0x35, Level: 115,
		Phase: -1, Area: 1, Fame: 0x76543210,
	}
}

func TestRaidRosterNotifications(t *testing.T) {
	r := raidRoster214()
	if r.Key != 0x02794532 || RaidKey(0, 2, 121) != 0 || RaidKey(65535, 2, 121) != 0 {
		t.Fatal("invalid raid key packing")
	}
	// Independent field sequence from RaidRosterCn115.WriteMember. Name length
	// is the GBK byte length. No recovery time, extra name or retry records.
	member := "d60000" + "04000000c3d7b6fb" + "033500" + "0000000000ff00" + "73" +
		strings.Repeat("00", 10) + "00" + "00000000" + "00" + "0100" + "0000000000000000" +
		strings.Repeat("00", 27) + "10325476008038010000ffffffff00000000"
	record := "32457902" + "03000000323134" + "0f00ff" + "00000000" +
		"0000000000000007000000000000000000000000000000000000" + member
	for _, tc := range []struct {
		name  string
		build func() ([]byte, error)
		want  string
	}{
		{"full", r.Full, "3245790200000000" + record + "01" + member},
		{"record", r.Record, "3245790202000000" + record},
		{"members", r.Members, "324579020300000001" + member + "0000000000"},
	} {
		got, err := tc.build()
		if err != nil || hex.EncodeToString(got) != tc.want {
			t.Errorf("%s: got %x err %v, want %s", tc.name, got, err, tc.want)
		}
	}
	r.Request.Filter = 0x98765432
	r.Request.Options = [6]byte{1, 0, 0, 7, 2, 0}
	r.Party, r.State, r.Phase = 1, 1, 0
	b, err := r.Record()
	if err != nil || !bytes.Equal(b[19:22], []byte{15, 1, 0}) || b[26] != 1 || b[33] != 7 || b[37] != 2 ||
		binary.LittleEndian.Uint32(b[47:]) != r.Request.Filter || b[65] != 1 {
		t.Fatalf("preparation projection %x, err %v", b, err)
	}
	r.State = 2
	b, err = r.Members()
	if err != nil || hex.EncodeToString(b[len(b)-13:]) != "00000000000000003254769800" {
		t.Fatalf("single-player home or filter missing in %x, err %v", b, err)
	}
	r.Request.Options = [6]byte{0, 0, 0, 7, 0, 0}
	b, err = r.Members()
	if err != nil || hex.EncodeToString(b[len(b)-13:]) != "01000000000000003254769800" {
		t.Fatalf("normal home or filter missing in %x, err %v", b, err)
	}
}

func TestRaidRosterRejectsInvalidMember(t *testing.T) {
	for _, change := range []func(*RaidRoster){
		func(r *RaidRoster) { r.Actor = 0 },
		func(r *RaidRoster) { r.Actor = 65535 },
		func(r *RaidRoster) { r.Name = strings.Repeat("a", 31) },
		func(r *RaidRoster) { r.Name = "a\x00b" },
		func(r *RaidRoster) { r.Key = 0 },
		func(r *RaidRoster) { r.Request.Raid = 10 },
		func(r *RaidRoster) { r.Party = 4 },
	} {
		r := raidRoster214()
		change(&r)
		if _, err := r.Full(); err == nil {
			t.Errorf("accepted invalid roster %+v", r)
		}
	}
}

func TestRaidCommands(t *testing.T) {
	r := raidRoster214()
	q := make([]byte, 8)
	for _, mode := range []byte{0, 1, 2} {
		q[0] = mode
		got, err := DecodeRaidQuery(q)
		if mode <= 1 && (err != nil || got != mode) || mode == 2 && err == nil {
			t.Errorf("cost mode %d: %d %v", mode, got, err)
		}
	}
	q[0] = 214
	if actor, err := DecodeRaidLeave(q); err != nil || actor != 214 {
		t.Fatal(actor, err)
	}
	if _, err := DecodeRaidLeave(q[:2]); err == nil {
		t.Fatal("accepted short leave")
	}
	formation := make([]byte, 16)
	formation[4], formation[8] = 214, 3
	if f, err := DecodeRaidFormation(formation); err != nil || f != (RaidFormationRequest{Actor: 214, Party: 3}) {
		t.Fatal(f, err)
	}
	if _, err := DecodeRaidFormation(formation[:12]); err == nil {
		t.Fatal("accepted short formation")
	}
	for want, got := range map[string][]byte{
		"0132457902":               RaidCreateResponse(r.Key),
		"01000000d600010000":       RaidEntryCost(r.Actor),
		"00000000":                 RaidEntryCost(0),
		"01":                       RaidFormationResponse(true),
		"00":                       RaidFormationResponse(false),
		"01000f273245027900030000": RaidDisband(r.Key),
		"3245790201000000":         RaidRemove(r.Key),
		"0100":                     RaidLeaveResponse(0),
	} {
		if hex.EncodeToString(got) != want {
			t.Errorf("reply %x, want %s", got, want)
		}
	}
}

func TestRaidDirectory(t *testing.T) {
	r := raidRoster214()
	status := []byte{121, 214, 0, 2, 0, 0, 0, 0}
	if b, err := r.Status(status); err != nil || hex.EncodeToString(b) != "0132457902d60001000000" {
		t.Fatalf("status %x, err %v", b, err)
	}
	for _, i := range []int{0, 1, 3} {
		foreign := bytes.Clone(status)
		foreign[i]++
		if b, err := r.Status(foreign); err != nil || hex.EncodeToString(b) != "0100000000000000000000" {
			t.Fatalf("cross-channel or foreign status %x, err %v", b, err)
		}
	}
	inspect := make([]byte, 16)
	binary.LittleEndian.PutUint32(inspect[1:], r.Key)
	for mode, want := range []int{143, 101, 238} {
		inspect[0] = byte(mode)
		if b, err := r.Inspection(inspect); err != nil || len(b) != want || b[0] != 1 || b[1] != byte(mode) {
			t.Errorf("mode %d inspection size %d, want %d, err %v", mode, len(b), want, err)
		}
	}
	inspect[1]++
	if _, err := r.Inspection(inspect); err == nil {
		t.Fatal("accepted foreign inspection key")
	}
	query := make([]byte, 24)
	query[17], query[21] = 1, '1'
	b, err := r.Search(query)
	if err != nil || len(b) != 158 || hex.EncodeToString(b[:16]) != "01000000000000000100000032457902" {
		t.Fatalf("search %x, err %v", b, err)
	}
	query[1] = 9
	if b, err = r.Search(query); err != nil || hex.EncodeToString(b) != "010000000100000000000000" {
		t.Errorf("unclamped offset %x, err %v", b, err)
	}
	query[1], query[21] = 0, 'x'
	if b, err = r.Search(query); err != nil || !bytes.Equal(b, make([]byte, 12)) {
		t.Errorf("unmatched title %x, err %v", b, err)
	}
	binary.LittleEndian.PutUint32(query[17:], 0xffffffff)
	if _, err = r.Search(query); err == nil {
		t.Fatal("accepted impossible search length")
	}
	if b, err = r.Search([]byte{1, 0, 0, 0, 0, 0, 0, 0}); err != nil || b != nil {
		t.Errorf("short mode-1 request returned %x, err %v", b, err)
	}
}

func TestRaidRecruitmentMetadata(t *testing.T) {
	// Cn115RaidProjection.Record and RaidRosterCn115.WriteRecord. Distinct
	// option, filter and tail bytes expose fields copied to the wrong offset.
	for _, tc := range []struct {
		name             string
		raid, mode, tail byte
	}{
		{"FiendWar", 2, 0, 0},
		{"Prey", 3, 0, 0},
		{"Sirocco", 6, 0, 0},
		{"Ozma", 7, 4, 0},
		{"Bakal", 8, 0, 0},
		{"Asrahan", 11, 4, 0x56},
		{"Nabel", 12, 1, 0},
		{"Inae", 13, 0, 0},
		{"Diregie", 14, 4, 0},
		{"Michaela", 15, 4, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := raidRoster214()
			r.Request.Raid = tc.raid
			r.Request.Options = [6]byte{1, 2, 3, 7, 4, 5}
			r.Request.Filter, r.Request.Tail = 0x1234abcd, 0x56
			want := [26]byte{1, 2, 3, 7: 7, 11: tc.mode, 25: tc.tail}
			if tc.raid == 15 {
				copy(want[21:], []byte{0xcd, 0xab, 0x34, 0x12})
			} else {
				copy(want[12:], []byte{0xcd, 0xab, 0x34, 0x12})
			}

			// Three title bytes and a four-byte encoded name in raidRoster214.
			full, err := r.Full()
			if err != nil || len(full) != 239 || !bytes.Equal(full[19:22], []byte{tc.raid, 0, 0xff}) ||
				!bytes.Equal(full[26:52], want[:]) || full[145] != 1 || !bytes.Equal(full[52:145], full[146:]) {
				t.Fatalf("N578/0 roster %x, err %v", full, err)
			}
			// N743 inserts the three directory bytes after metadata byte 20.
			// N578 and S1353 do not include them.
			page, err := r.Search(make([]byte, 24))
			if err != nil || len(page) != 158 || page[23] != tc.raid ||
				!bytes.Equal(page[30:51], want[:21]) || !bytes.Equal(page[51:54], []byte{0, 0, 0}) ||
				!bytes.Equal(page[54:59], want[21:]) || !bytes.Equal(page[59:152], full[52:145]) {
				t.Fatalf("N743 listing %x, err %v", page, err)
			}
			query := make([]byte, 16)
			query[0] = 2
			binary.LittleEndian.PutUint32(query[1:], r.Key)
			inspect, err := r.Inspection(query)
			if err != nil || len(inspect) != 238 || !bytes.Equal(inspect[6:237], full[8:]) || inspect[237] != 0 {
				t.Fatalf("S1353 inspection %x, err %v", inspect, err)
			}
		})
	}
}

func TestRaidNabelModePriority(t *testing.T) {
	for _, tc := range []struct {
		options [6]byte
		want    byte
	}{
		{[6]byte{0, 0, 0, 7, 2}, 0}, // normal, not a direct copy of option 4
		{[6]byte{1, 0, 0, 7, 0}, 2}, // single
		{[6]byte{1, 1, 0, 7, 2}, 1}, // hard overrides single
		{[6]byte{1, 1, 0, 7, 3}, 3}, // match overrides both
	} {
		r := raidRoster214()
		r.Request.Raid, r.Request.Options = 12, tc.options
		b, err := r.Record()
		if err != nil || len(b) != 145 || b[37] != tc.want || r.Request.NabelMode() != tc.want {
			t.Errorf("options %x: want mode %d in N578/2, got %x, err %v", tc.options, tc.want, b, err)
		}
	}
}

func TestRaidFormationSlots(t *testing.T) {
	for _, tc := range []struct {
		raid, party, slot byte
	}{
		{3, 3, 34}, {13, 1, 11}, {3, 0, 0}, {6, 8, 0}, {11, 8, 0},
	} {
		r := raidRoster214()
		r.Request.Raid, r.Party, r.PartySlot = tc.raid, tc.party, tc.slot
		r.Request.Filter, r.Area = 0xefbeadde, 0x1234
		b, err := r.Members()
		// N578/3 has a nine-byte header. The profile follows an eleven-byte
		// name block, with the seat just before the two-byte area field.
		if err != nil || len(b) != 107 || b[22] != tc.party || b[46] != tc.slot ||
			!bytes.Equal(b[47:49], []byte{0x34, 0x12}) || hex.EncodeToString(b[94:]) != "ffffffff00000000deadbeef00" {
			t.Errorf("formation %+v: N578/3 %x, err %v", tc, b, err)
		}
	}
	for _, tc := range []struct {
		raid, party, slot, state byte
	}{
		{3, 0, 11, 0}, {3, 1, 21, 0}, {3, 1, 10, 0}, {13, 1, 15, 0},
		{8, 1, 11, 0}, {6, 9, 0, 0}, {14, 0, 0, 1}, {12, 1, 0, 3},
	} {
		r := raidRoster214()
		r.Request.Raid, r.Party, r.PartySlot, r.State = tc.raid, tc.party, tc.slot, tc.state
		if _, err := r.Full(); err == nil {
			t.Errorf("accepted invalid formation or unavailable battle %+v", tc)
		}
	}
}

func TestRaidTicketStatus(t *testing.T) {
	for _, tc := range []struct {
		actor   uint16
		canPay  bool
		carried uint64
		want    string
	}{
		{0, true, 7, "00000000"},
		{0x1234, false, 3, "010000003412000300"},
		{0x1234, true, 0x4567, "010000003412016745"},
		{0x1234, true, 32767, "01000000341201ff7f"},
		{0x1234, true, 32768, "01000000341201ff7f"},
		{0x1234, true, 1 << 40, "01000000341201ff7f"},
	} {
		if b := RaidTicketStatus(tc.actor, tc.canPay, tc.carried); hex.EncodeToString(b) != tc.want {
			t.Errorf("N585 %+v: got %x", tc, b)
		}
	}
}
