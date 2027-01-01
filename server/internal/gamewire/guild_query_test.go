package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"math"
	"testing"
	"time"
)

func TestGuildQueryWire567(t *testing.T) {
	if !GuildReadQuery567(67, nil) || !GuildReadQuery567(1499, []byte{1, 0, 1, 0, 0, 0, 0, 0}) || GuildReadQuery567(67, []byte{0}) || GuildReadQuery567(1499, []byte{1, 0, 0, 0, 0, 0, 0, 0}) {
		t.Fatal("query fixture mismatch")
	}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	m := characters.GuildMember{CharacterID: 1, GuildID: 2, Name: "ABC", Level: 115, Profession: 2, PackedGrowth: 0x31, Rank: 1, Representative: true, WeeklyContrib: 500, TotalContrib: 600, LastLogin: now.Unix(), SignDay: "2026-12-31", ExplorerName: []byte("EXPLORER")}
	p := &characters.GuildProfile{Guild: characters.Guild{ID: 2, Name: "Guild"}, Member: m, Members: []characters.GuildMember{m}}
	body, e := GuildMembers67CN(p, 2, map[int64]byte{1: 33}, map[int64]uint32{1: 100000}, 1100, now)
	if e != nil {
		t.Fatal(e)
	}
	if len(body) != 13+len("Guild")+65+len("ABC")+len("EXPLORER") || binary.LittleEndian.Uint32(body[1:5]) != 2 {
		t.Fatal("member list shape", len(body))
	}
	if binary.LittleEndian.Uint32(body[len(body)-8:]) != 100000 {
		t.Fatal("fame not preserved")
	}
	r := characters.GuildRanking{ID: 2, Name: "Guild", Leader: "ABC", Rank: 1, MemberCount: 1, Mark: 17, Score: 1234}
	body, e = GuildRanking1499CN([]characters.GuildRanking{r})
	if e != nil || len(body) != 90 {
		t.Fatal(len(body), e)
	}
	if binary.LittleEndian.Uint32(body[6:]) != 2 || math.Float32frombits(binary.LittleEndian.Uint32(body[14:])) != 1234 || binary.LittleEndian.Uint16(body[84:]) != 1 {
		t.Fatal(body)
	}
}

func TestGuildFullRosterRanking567Native(t *testing.T) {
	req := make([]byte, 16)
	if !GuildReadQuery567(140, req) || GuildReadQuery567(140, req[:15]) {
		t.Fatal("C140 native size")
	}
	req[0] = 1
	if GuildReadQuery567(140, req) || !GuildReadQuery567(1498, req) || GuildReadQuery567(1498, req[:15]) {
		t.Fatal("C1498 native body")
	}
	req[1] = 1
	if GuildReadQuery567(1498, req) {
		t.Fatal("unknown ranking request")
	}
	now := time.Date(2027, 1, 1, 6, 26, 49, 0, time.UTC)
	a := characters.GuildMember{CharacterID: 1, GuildID: 1, Name: "Demo", Level: 115, Rank: 1, Representative: true, ExplorerName: []byte("DEMO"), LastLogin: now.Unix()}
	c := characters.GuildMember{CharacterID: 3, GuildID: 1, Name: "Other", Level: 115, Rank: 5, ExplorerName: []byte("DEMO"), LastLogin: now.Unix() - 86400}
	p := &characters.GuildProfile{Guild: characters.Guild{ID: 1, Name: "Guild"}, Member: a, Members: []characters.GuildMember{a, c}}
	online := map[int64]byte{1: 33}
	fame := map[int64]uint32{1: 100, 3: 200}
	small, e := GuildMembers67CN(p, 2, online, fame, 1100, now)
	if e != nil {
		t.Fatal(e)
	}
	full, e := GuildMembers140CN(p, 2, online, fame, 1100, now)
	if e != nil || len(full) != len(small)+8 || !bytes.Equal(full[:len(small)], small) || !bytes.Equal(full[len(small):], make([]byte, 8)) {
		t.Fatal("S140 wrong native tail", e)
	}
	no, e := GuildMembers140CN(nil, 2, online, fame, 1100, now)
	if e != nil || !bytes.Equal(no, []byte{0, 1, 0}) {
		t.Fatal("non-member C140", no, e)
	}
	r := characters.GuildRanking{ID: 1, Rank: 1, Score: 1395, MemberCountScore: 20, WeeklyActiveScore: 20, WeeklyContribScore: 1000, DungeonProgressScore: 120, ExplorerLevelScore: 5, PvpLevelScore: 230}
	b, e := GuildRanking1498CN(1, &r)
	if e != nil || len(b) != 117 || b[0] != 1 {
		t.Fatal("S1498 native shape", e)
	}
	u := func(at int) uint32 { return binary.LittleEndian.Uint32(b[1+at:]) }
	f := func(at int) float32 { return math.Float32frombits(u(at)) }
	if u(0) != 1 || u(12) != 1 || f(16) != r.Score || u(4) != 0 || u(8) != 0 || u(20) != 0 || u(24) != 0 {
		t.Fatal("ranking/historical fields", b)
	}
	for _, x := range []struct {
		a, b int
		v    float32
	}{{28, 52, 20}, {32, 56, 20}, {36, 60, 120}, {76, 96, 5}, {80, 100, 230}, {92, 112, 1000}} {
		if f(x.a) != x.v || f(x.b) != x.v {
			t.Fatal("component", x)
		}
	}
	if _, e = GuildRanking1498CN(2, &r); e == nil {
		t.Fatal("foreign guild ranking accepted")
	}
}

// Decode just the native member row fields and selectors used by 1454835a6.
func guildFixtureSelectors(t *testing.T, b []byte) map[uint32][2]byte {
	t.Helper()
	at := 5
	str := func() {
		if at+4 > len(b) {
			t.Fatal("short guild string")
		}
		n := int(binary.LittleEndian.Uint32(b[at:]))
		at += 4 + n
		if at > len(b) {
			t.Fatal("short guild text")
		}
	}
	str()
	count := int(binary.LittleEndian.Uint16(b[at+2:]))
	at += 4
	out := map[uint32][2]byte{}
	for i := 0; i < count; i++ {
		id := binary.LittleEndian.Uint32(b[at:])
		at += 4
		str()
		str()
		at += 2
		channel := b[at+4]
		at += 8 + 4 + 8 + 1
		str()
		out[id] = [2]byte{channel, b[at+1]}
		at += 4 + 12 + 2 + 8
	}
	return out
}
func TestGuildLocalActorBinding567Native(t *testing.T) {
	now := time.Now()
	a := characters.GuildMember{CharacterID: 1, GuildID: 1, Name: "Demo", Level: 115, Rank: 1}
	c := characters.GuildMember{CharacterID: 3, GuildID: 1, Name: "Other", Level: 115, Rank: 5}
	p := &characters.GuildProfile{Guild: characters.Guild{ID: 1, Name: "Guild"}, Member: a, Members: []characters.GuildMember{a, c}}
	for _, tc := range []struct {
		label   string
		members []characters.GuildMember
		online  map[int64]byte
		want    byte
	}{
		{"local uniquely identified", []characters.GuildMember{a, c}, map[int64]byte{1: 33}, 0},
		{"offline must retain real server", []characters.GuildMember{a, c}, nil, 2},
		{"not single local online", []characters.GuildMember{a, c}, map[int64]byte{1: 33, 3: 33}, 2},
		{"same name ambiguous", []characters.GuildMember{a, {CharacterID: 3, GuildID: 1, Name: "Demo", Rank: 5, Level: 115}}, map[int64]byte{1: 33}, 2},
	} {
		t.Run(tc.label, func(t *testing.T) {
			p.Members = tc.members
			for _, enc := range []func(*characters.GuildProfile, byte, map[int64]byte, map[int64]uint32, uint32, time.Time) ([]byte, error){GuildMembers67CN, GuildMembers140CN} {
				b, e := enc(p, 2, tc.online, nil, 1100, now)
				if e != nil {
					t.Fatal(e)
				}
				sel := guildFixtureSelectors(t, b)
				if sel[1][1] != tc.want || sel[3][1] != 2 {
					t.Fatal("local lookup selector leaked", sel)
				}
			}
		})
	}
}
