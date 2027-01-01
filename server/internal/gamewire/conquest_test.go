package gamewire

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"math"
	"testing"
)

func TestConquestRoutes(t *testing.T) {
	key := RaidKey(324, 2, 62)
	for _, tt := range []struct {
		mode, route     byte
		content, notice uint16
		size            int
	}{
		{27, 45, 24, 2622, 126}, {31, 41, 25, 2621, 116}, {30, 40, 26, 2612, 60},
		{35, 78, 31, 2695, 32}, {36, 79, 32, 2699, 44}, {41, 87, 35, 2837, 77},
		{42, 88, 36, 2838, 195}, {43, 92, 37, 2867, 56},
	} {
		p := make([]byte, 48)
		p[2] = 3
		copy(p[6:], "214")
		p[9], p[18], p[33], p[37] = 4, tt.mode, 11, 2
		for _, match := range []int{0, 14, 19} {
			p[14], p[19] = 0, 0
			p[match] = 7
			got, err := DecodeConquestParty(p)
			if err != nil || got.Content != tt.content || got.Route != tt.route || got.Mode != tt.mode ||
				got.Selection != 11 || got.Variant != 2 || got.Matching != (match != 0) || string(got.Title) != "214" {
				t.Fatalf("mode %d: %+v, %v", tt.mode, got, err)
			}
		}
		p[6] = 'X'
		out, err := ConquestPartyPackets(key, 214, p, 7, 3)
		if err != nil || len(out) != 2 || out[0].ID != 9 || out[0].Kind != 0 || out[1].ID != 12 || out[1].Kind != 1 || !bytes.Equal(out[1].Body, []byte{1}) {
			t.Fatalf("C12 mode %d sequence: %v, %v", tt.mode, out, err)
		}
		b := out[0].Body
		if len(b) != 140 || !bytes.Equal(b[4:8], []byte{68, 1, 2, 62}) || b[31] != tt.mode ||
			b[64] != 11 || b[68] != 2 || b[79] != 214 || b[119] != tt.mode || !bytes.Equal(b[133:], []byte{tt.route, 1, 0, 0, 0, 7, 3}) {
			t.Fatalf("N9 mode %d: %x", tt.mode, b)
		}
		if _, err := DecodeLegionParty(p); err == nil {
			t.Fatalf("legion stole mode %d", tt.mode)
		}
		for _, n := range []int{8, 16} {
			body := make([]byte, n)
			binary.LittleEndian.PutUint64(body, uint64(tt.content))
			got, err := DecodeConquestCommand(2285, body)
			if err != nil || got.Content != tt.content {
				t.Fatalf("C2285 %d: %v, %v", tt.content, got, err)
			}
		}
		state := ConquestState{Content: tt.content, Phase: 2, RemainingSeconds: 601, RemainingCoins: 3, CoinsUsed: 2}
		packets, err := state.Packets()
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, packet := range packets {
			if packet.ID != tt.notice {
				continue
			}
			count++
			if packet.Kind != 0 || len(packet.Body) != tt.size || binary.LittleEndian.Uint32(packet.Body) != 2 {
				t.Fatalf("N%d: %d bytes", tt.notice, len(packet.Body))
			}
		}
		if count != 1 {
			t.Fatalf("got %d N%d", count, tt.notice)
		}
	}
	if out := ConquestLeavePackets(key); len(out) != 2 || out[0].ID != 13 || out[1].ID != 9 || !bytes.Equal(out[1].Body, RaidDisband(key)) {
		t.Fatal(out)
	}
}

func TestConquestRejectsAmbiguousBodies(t *testing.T) {
	for _, content := range []uint64{30, 33, 40} {
		p, e := DecodeConquestCommand(2285, binary.LittleEndian.AppendUint64(nil, content))
		if e != nil || uint64(p.Content) != content {
			t.Fatalf("source-bound content %d failed: %v", content, e)
		}
	}

	for _, v := range []uint64{0, 27, 34, 38, 39, 107, 1<<32 | 24, 1<<16 | 37} {
		if _, err := DecodeConquestCommand(2285, binary.LittleEndian.AppendUint64(nil, v)); err == nil {
			t.Fatalf("accepted C2285 %x", v)
		}
	}
	for _, mode := range []byte{11, 24, 34, 38, 46} {
		p := make([]byte, 48)
		p[6], p[15] = 4, mode
		if _, err := DecodeConquestParty(p); err == nil {
			t.Fatalf("accepted mode %d", mode)
		}
	}
	for _, size := range []int{0, 31, 32, 47, 63, 64} {
		p := bytes.Repeat([]byte{0xff}, size)
		if _, err := DecodeConquestParty(p); err == nil {
			t.Fatal("accepted malformed C12")
		}
	}
	for id, n := range map[uint16]int{2285: 8, 2269: 17, 2270: 5, 2271: 9, 2272: 57, 2273: 2, 2275: 20, 2278: 13, 2372: 14, 2392: 5, 2422: 9, 2424: 5} {
		for _, bad := range []int{0, n - 1, n + 1, 80} {
			if _, err := DecodeConquestCommand(id, make([]byte, bad)); err == nil {
				t.Fatalf("accepted C%d length %d", id, bad)
			}
		}
	}
	for _, id := range []uint16{1646, 1736, 2268, 2277, 2315, 2316, 2423} {
		if _, err := DecodeConquestCommand(id, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeConquestCommand(id, make([]byte, 17)); err == nil {
			t.Fatalf("C%d accepted oversized body", id)
		}
	}
	for _, id := range []uint16{1646, 2278, 2315, 2372, 2392} {
		if got := ConquestCommandResponse(id, ConquestCommand{}, 0); got.ID != 0 {
			t.Fatalf("unexpected C%d ACK", id)
		}
	}
	if _, err := DecodeConquestCommand(2291, nil); err == nil {
		t.Fatal("other mode command accepted")
	}
	if _, err := (ConquestState{Content: 107}).Packets(); err == nil {
		t.Fatal("legion state accepted")
	}
}

func TestConquestFinalTrial(t *testing.T) {
	u32 := binary.LittleEndian.Uint32
	p := make([]byte, 16)
	p[0], p[1], p[5] = 0xfd, 1, 13
	req, err := DecodeConquestCommand(2422, p)
	if err != nil || req.Content != 37 || req.Group != 1 || req.Index != 13 {
		t.Fatal(req, err)
	}
	for _, id := range []uint16{2422, 2423, 2424} {
		if got := ConquestCommandResponse(id, req, 0); got.ID != id || got.Kind != 1 || !bytes.Equal(got.Body, []byte{1, 0, 0}) {
			t.Fatal(got)
		}
		if got := ConquestCommandResponse(id, req, 0x107); !bytes.Equal(got.Body, []byte{0, 7, 1}) {
			t.Fatal(got)
		}
	}
	p[1] = 2
	if _, err := DecodeConquestCommand(2422, p); err == nil {
		t.Fatal("unselected sentinel accepted")
	}
	if got, err := DecodeConquestCommand(2424, p); err != nil || got.Value != 2 {
		t.Fatal(got, err)
	}
	if ack := ConquestStartResponse(0); ack.ID != 2285 || !bytes.Equal(ack.Body, []byte{1}) {
		t.Fatal(ack)
	}
	if ack := ConquestStartResponse(0x108); !bytes.Equal(ack.Body, append([]byte{0, 8, 1}, bytes.Repeat([]byte{255}, 16)...)) {
		t.Fatal(ack)
	}
	s := ConquestState{Content: 37, Phase: 2, Deadline: 1<<34 + 53, ClearedFloors: 3, Rotation: 7, NormalTrial: 3, SpecialTrial: 13, SelectedGroup: 2, SelectedIndex: -1, RemainingCoins: 4}
	out, err := s.Packets()
	if err != nil {
		t.Fatal(err)
	}
	b := out[0].Body
	if binary.LittleEndian.Uint64(b[8:]) != uint64(s.Deadline) || u32(b[16:]) != 3 || u32(b[32:]) != 4 ||
		u32(b[36:]) != 7 || u32(b[40:]) != 3 || u32(b[44:]) != 13 || u32(b[48:]) != 2 || u32(b[52:]) != math.MaxUint32 {
		t.Fatalf("N2867: %x", b)
	}
}

func TestConquestLakeAndAzure(t *testing.T) {
	u32, u64 := binary.LittleEndian.Uint32, binary.LittleEndian.Uint64
	p := make([]byte, 24)
	p[0], p[12], p[16] = 7, 4, 8
	binary.LittleEndian.PutUint64(p[4:], math.MaxUint64-16)
	k, err := DecodeConquestCommand(2275, p)
	if err != nil || k.ID != 7 || int64(k.Value) != -17 || k.X != 4 || k.Y != 8 || k.Content != 25 {
		t.Fatal(k, err)
	}
	a := ConquestState{Content: 25, Phase: 2, RemainingSeconds: 301, KrakenValue: 1 << 55, CoinsUsed: 3, RemainingCoins: 2, Cleared: [][2]byte{{5, 2}, {1, 4}}}
	out, err := a.Packets()
	if err != nil {
		t.Fatal(err)
	}
	b := out[0].Body
	if u32(b[9:]) != 301 || u64(b[22:]) != 1<<55 || b[30] != 3 || u32(b[32:]) != 2 || u32(b[36:]) != 5 || u32(b[48:]) != 4 || u32(b[56:]) != 0 {
		t.Fatalf("N2621: %x", b)
	}
	a.Content, a.KeyGauge, a.BuffPattern, a.HiddenNamedAlive = 36, 300, -1, true
	out, err = a.Packets()
	if err != nil {
		t.Fatal(err)
	}
	b = out[0].Body
	if b[24] != 2 || b[26] != 3 || binary.LittleEndian.Uint16(b[28:]) != 300 || u32(b[30:]) != math.MaxUint32 || b[34] != 1 ||
		u32(b[35:]) != 5 || u32(b[47:]) != 4 || u32(b[55:]) != 2 || u32(b[191:]) != 2 {
		t.Fatalf("N2838: %x", b)
	}
	for _, rooms := range [][][2]byte{{{0, 0}}, {{3, 1}, {3, 1}}, make([][2]byte, 21)} {
		a.Cleared = rooms
		if _, err := a.Packets(); err == nil {
			t.Fatal("invalid cleared rooms accepted")
		}
	}
	p = make([]byte, 16)
	p[0], p[9] = 1, 12
	binary.LittleEndian.PutUint64(p[1:], 1<<43)
	z, err := DecodeConquestCommand(2278, p)
	if err != nil || z.Content != 24 || z.Mode != 1 || z.ID != 12 || z.Value != 1<<43 {
		t.Fatal(z, err)
	}
	s := ConquestState{Content: 24, Phase: 2, CoinsUsed: 2, Named: []ConquestNamed{{2, 3, true}, {1, 4, false}}, Zermio: &[2]int32{9, 7}, ZermioHP: z.Value, TroopScore: 50, FeverScore: 31}
	out, err = s.Packets()
	if err != nil {
		t.Fatal(err)
	}
	b = out[0].Body
	if b[16] != 2 || u32(b[37:]) != 4 || u32(b[41:]) != 2 || b[49] != 0 || b[58] != 255 || u32(b[59:]) != math.MaxUint32 ||
		u32(b[97:]) != 9 || u32(b[101:]) != 7 || u64(b[106:]) != 1<<43 || u32(b[114:]) != 50 || u32(b[118:]) != 31 {
		t.Fatalf("N2622: %x", b)
	}
	if ack := ConquestCommandResponse(2277, ConquestCommand{Value: 31}, 0); !bytes.Equal(ack.Body, []byte{1, 31, 0, 0, 0}) {
		t.Fatal(ack)
	}
}

func TestConquestNightmare(t *testing.T) {
	u32 := binary.LittleEndian.Uint32
	s := ConquestState{Content: 31, Phase: 2, RemainingSeconds: 601, RemainingCoins: 3, CoinsUsed: 2, Rotation: 7}
	out, err := s.Packets()
	if err != nil || len(out) != 2 || out[0].ID != 2694 || u32(out[0].Body) != 7 || out[1].ID != 2695 ||
		u32(out[1].Body[8:]) != 601000 || u32(out[1].Body[24:]) != 3 || u32(out[1].Body[28:]) != 5 {
		t.Fatal(out, err)
	}
	s.Content, s.Dungeon, s.TimeMS, s.DiePenalty, s.KillScore = 32, 1234, 2567, -50000, 420000
	out, err = s.Packets()
	if err != nil || len(out) != 3 || out[0].ID != 2698 || out[1].ID != 2701 || out[1].Body[0] != 1 ||
		out[2].ID != 2699 || u32(out[0].Body) != s.Rotation || u32(out[0].Body[4:]) != 420000 ||
		int32(u32(out[0].Body[20:])) != -50000 || int32(u32(out[2].Body[28:])) != -50000 || u32(out[2].Body[8:]) != 2567 {
		t.Fatal(out, err)
	}
	s.Phase, s.Outcome = 3, 1
	out, err = s.Packets()
	if err != nil || len(out) != 4 || out[1].Body[0] != 0 || out[3].ID != 2700 || !bytes.Equal(out[0].Body, out[3].Body) {
		t.Fatal(out, err)
	}
}

func TestConquestTemple(t *testing.T) {
	u32 := binary.LittleEndian.Uint32
	s := ConquestState{Content: 26, Phase: 1, CoinsUsed: 2, RemainingCoins: 3,
		Temple: ConquestTemple{Bosses: []ConquestTempleObject{{1, 4, 27, 1}}, Main: []ConquestTempleCard{{7, true}}}}
	out, err := s.Packets()
	if err != nil || len(out) != 2 || out[0].ID != 2615 || out[1].ID != 2612 {
		t.Fatal(out, err)
	}
	s.Phase, s.Floor = 2, 1
	out, err = s.Packets()
	if err != nil || len(out) != 3 || out[0].ID != 2612 || out[1].ID != 2614 || out[2].ID != 2615 {
		t.Fatal(out, err)
	}
	info, objects, card := out[0].Body, out[1].Body, out[2].Body
	if info[35] != 5 || info[37] != 2 || info[39] != 5 || info[40] != 4 || u32(info[48:]) != 3 || u32(info[52:]) != 1 ||
		len(objects) != 160 || u32(objects[8:]) != 27 || u32(objects[16:]) != math.MaxUint32 || u32(objects[92:]) != 1 ||
		len(card) != 44 || u32(card[4:]) != 7 || card[20] != 1 || u32(card[24:]) != math.MaxUint32 {
		t.Fatal(out)
	}
	grp, err := ConquestTempleGroupPacket(1, 2, []ConquestTempleGroup{{4, []uint32{300, 400}}})
	if err != nil || grp.ID != 2613 || len(grp.Body) != 28 || u32(grp.Body[8:]) != 1 || u32(grp.Body[12:]) != 4 ||
		u32(grp.Body[16:]) != 2 || u32(grp.Body[24:]) != 400 {
		t.Fatal(grp, err)
	}
	p := make([]byte, 24)
	p[0], p[1], p[5], p[9], p[13] = 255, 12, 4, 1, 2
	req, err := DecodeConquestCommand(2269, p)
	if err != nil || req.Content != 26 || req.ID != 12 || req.Group != 4 || req.X != 1 || req.Y != 2 {
		t.Fatal(req, err)
	}
	if ack := ConquestCommandResponse(2269, req, 0); ack.ID != 2269 || len(ack.Body) != 21 || !bytes.Equal(ack.Body[5:], p[1:17]) {
		t.Fatal(ack)
	}
	p[5], p[6], p[7] = 255, 255, 1
	req, err = DecodeConquestCommand(2271, p[:16])
	if err != nil || req.ID != 12 || req.X != -1 || req.Y != 1 {
		t.Fatal(req, err)
	}
	if ack := ConquestCommandResponse(2271, req, 0); len(ack.Body) != 13 || !bytes.Equal(ack.Body[5:], p[1:9]) {
		t.Fatal(ack)
	}
	vote := make([]byte, 64)
	vote[1], vote[5], vote[17], vote[37], vote[48] = 7, 2, 12, 4, 1
	req, err = DecodeConquestCommand(2272, vote)
	if err != nil || req.ID != 7 || req.Map != 12 || req.Group != 4 {
		t.Fatal(req, err)
	}
	out = ConquestTempleVotePackets(req, true)
	if len(out) != 4 || out[0].ID != 2272 || out[1].ID != 2618 || out[1].Body[48] != 0 || out[1].Body[45] != 1 ||
		out[2].ID != 2619 || u32(out[2].Body[8:]) != 1 || u32(out[2].Body[12:]) != math.MaxUint32 ||
		out[3].ID != 2620 || !bytes.Equal(out[3].Body, []byte{1, 7, 0, 0, 0, 2, 0}) {
		t.Fatal(out)
	}
}

func TestConquestLibraryAndSpawns(t *testing.T) {
	u32 := binary.LittleEndian.Uint32
	p := make([]byte, 16)
	p[0], p[1], p[2], p[6], p[10] = 0xdd, 1, 244, 10, 20
	req, err := DecodeConquestCommand(2372, p)
	if err != nil || req.Content != 35 || req.Mode != 1 || req.ID != 244 || req.X != 10 || req.Y != 20 {
		t.Fatal(req, err)
	}
	p[2] = 0
	if _, err := DecodeConquestCommand(2372, p); err == nil {
		t.Fatal("accepted empty summon")
	}
	if got, err := DecodeConquestCommand(2392, p); err != nil || got.Index != 1 {
		t.Fatal(got, err)
	}
	p[1] = 2
	if _, err := DecodeConquestCommand(2392, p); err == nil {
		t.Fatal("accepted slot 2")
	}
	s := ConquestState{Content: 35, Phase: 2, BossDeadline: 4521, SavePoint: 1, Buffs: [4]uint32{12, 34, 56, 78}, BuffActive: [4]bool{false, true},
		NamedMonsters: [3]uint32{11, 22, 33}, NamedKilled: [3]bool{true}, RushGauge: 46}
	out, err := s.Packets()
	if err != nil {
		t.Fatal(err)
	}
	b := out[0].Body
	if u32(b[20:]) != 4521 || b[24] != 1 || u32(b[29:]) != 34 || b[42] != 1 || u32(b[53:]) != 33 || b[57] != 1 || u32(b[69:]) != 46 {
		t.Fatal(b)
	}
	a := ConquestSpawn{Actor: 4097, Template: 244, Level: 145, Rank: 3, SpawnX: -1, SpawnY: 350, Group: 3}
	n, err := ConquestSpawnPacket(3, 2, []ConquestSpawn{a})
	if err != nil || n.ID != 2194 || len(n.Body) != 34 || n.Body[0] != 1 {
		t.Fatal(n, err)
	}
	r := n.Body[1:]
	if r[0] != 3 || r[1] != 2 || u32(r[2:]) != 4097 || u32(r[6:]) != 244 || r[10] != 145 || r[11] != 3 || u32(r[13:]) != 100 ||
		u32(r[17:]) != math.MaxUint32 || u32(r[21:]) != 350 || u32(r[25:]) != 3 || u32(r[29:]) != 0 {
		t.Fatal(r)
	}
	if _, err := ConquestSpawnPacket(3, 2, []ConquestSpawn{a, a}); err == nil {
		t.Fatal("accepted duplicate entity")
	}
}

func TestConquestRewards(t *testing.T) {
	u32 := binary.LittleEndian.Uint32
	for _, items := range [][]LegionReward{nil, {{1, 100}}, {{9, 1}, {1, 200}, {10, 3}, {1, 500}}} {
		out, err := ConquestRewardPackets(214, 3145, items)
		if err != nil || len(out) != 2 || out[0].ID != 34 || out[1].ID != 35 || out[0].Body[9] != 214 || u32(out[0].Body[11:]) != 3145 {
			t.Fatal(out, err)
		}
		b := out[1].Body
		switch len(items) {
		case 0:
			if len(b) != 281 || u32(b[265:]) != math.MaxUint32 || u32(b[277:]) != math.MaxUint32 {
				t.Fatal(b)
			}
		case 1:
			if len(b) != 373 || b[139] != 1 || u32(b[144:]) != 100 {
				t.Fatal(b)
			}
		default:
			if len(b) != 431 || b[139] != 3 || u32(b[140:]) != 0 || u32(b[144:]) != 700 || u32(b[169:]) != 9 ||
				u32(b[198:]) != 10 || u32(b[202:]) != 3 || !bytes.Equal(b[227:], OrderClearReward(0, 0)[169:]) {
				t.Fatal(b)
			}
			if _, ok, _ := PackNotificationCN(0, 35, b[:len(b)-1]); ok {
				t.Fatal("packed truncated cards")
			}
		}
		z, ok, err := PackNotificationCN(0, 35, b)
		if !ok || err != nil {
			t.Fatal(ok, err)
		}
		r, err := zlib.NewReader(bytes.NewReader(z))
		if err != nil {
			t.Fatal(err)
		}
		raw, err := io.ReadAll(r)
		r.Close()
		if err != nil || !bytes.Equal(raw, b) {
			t.Fatal(err)
		}
	}
	for _, invalid := range [][]LegionReward{{{1, math.MaxUint32}, {1, 5}}, {{8, 0}}, {{math.MaxUint32, 1}}} {
		if _, err := ConquestRewardPackets(214, 0, invalid); err == nil {
			t.Fatal("accepted invalid reward")
		}
	}
}

func TestConquestCards(t *testing.T) {
	if out := ConquestCardPackets(69); len(out) != 1 || out[0].ID != 69 || !bytes.Equal(out[0].Body, OrderCardAck(69)) {
		t.Fatal(out)
	}
	out := ConquestCardPackets(70)
	if len(out) != 3 || out[0].ID != 70 || !bytes.Equal(out[0].Body, OrderCardAck(70)) {
		t.Fatal(out)
	}
	for _, p := range out[1:] {
		if p.Kind != 0 || p.ID != 261 || len(p.Body) != 16 || p.Body[0] != 9 {
			t.Fatal(p)
		}
	}
	for _, id := range []uint16{71, 1426} {
		p := ConquestCardPackets(id)
		if len(p) != 1 || p[0].ID != 71 || p[0].Kind != 1 || !bytes.Equal(p[0].Body, TutorialEmptyCards()) {
			t.Fatal(p)
		}
	}
	if out := ConquestCardPackets(72); len(out) != 0 {
		t.Fatal(out)
	}
}
