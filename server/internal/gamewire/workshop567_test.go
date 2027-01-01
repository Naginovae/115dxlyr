package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestWorkshopLegacyCodecs567(t *testing.T) {
	le := binary.LittleEndian
	d := make([]byte, 16)
	d[0] = 1
	le.PutUint32(d[1:], 292)
	le.PutUint32(d[5:], 490718832)
	le.PutUint32(d[9:], 1)
	x, e := DecodeEmblemDisjoint567(d)
	if e != nil || len(x) != 1 || x[0].Slot != 292 {
		t.Fatal(x, e)
	}
	d[15] = 1
	if _, e = DecodeEmblemDisjoint567(d); e == nil {
		t.Fatal("padding accepted")
	}
	u := make([]byte, 32)
	le.PutUint32(u[5:], 289)
	le.PutUint32(u[9:], 2500018)
	le.PutUint32(u[13:], 1)
	le.PutUint32(u[17:], 490718835)
	r, e := DecodeEmblemUpgrade567(u)
	if e != nil || r.First.Item != 2500018 || r.Material.Slot != 1 {
		t.Fatal(r, e)
	}
	u[29] = 1
	if _, e = DecodeEmblemUpgrade567(u); e == nil {
		t.Fatal("upgrade padding accepted")
	}
	b := make([]byte, 8)
	le.PutUint16(b, 68)
	le.PutUint16(b[2:], 3)
	s, a, e := DecodeAvatarDye567(b)
	if e != nil || s != 68 || a != 3 {
		t.Fatal(s, a, e)
	}
	disp := make([]byte, 8)
	le.PutUint16(disp, 3)
	le.PutUint32(disp[2:], 39000)
	if _, _, e = DecodeAvatarDisjoint567(disp); e != nil {
		t.Fatal(e)
	}
	rec := make([]byte, 16)
	le.PutUint16(rec, 1)
	le.PutUint16(rec[2:], 3)
	le.PutUint32(rec[4:], 101520697)
	le.PutUint16(rec[8:], 2)
	rr, e := DecodeAvatarRecast567(rec)
	if e != nil || rr.Option != 2 || rr.Mode != 1 {
		t.Fatal(rr, e)
	}
	c := make([]byte, 80)
	le.PutUint16(c, 233)
	le.PutUint32(c[7:], 66)
	le.PutUint32(c[11:], 1)
	le.PutUint32(c[15:], 2)
	le.PutUint32(c[63:], 1)
	s, a, e = DecodeAvatarConvert567(c)
	if e != nil || s != 233 || a != 2 {
		t.Fatal(s, a, e)
	}
	c[19] = 1
	if _, _, e = DecodeAvatarConvert567(c); e == nil {
		t.Fatal("multi-target conversion accepted")
	}
	reply, e := AvatarRecastReply567(rr, characters.AvatarWorkshopResult567{ItemID: 333, Template: 101520697, Slot: 3})
	if e != nil || len(reply) != 32 || le.Uint32(reply[8:]) != 101520697 || le.Uint32(reply[12:]) != 333 {
		t.Fatal(reply, e)
	}
	em, e := EmblemDisjointReply567(characters.EmblemWorkshopResult{Rewards: []characters.EmblemWorkshopReward{{Item: 490718835, Count: 3}}})
	if e != nil || len(em) != 16 || le.Uint32(em[5:]) != 490718835 || le.Uint32(em[9:]) != 3 {
		t.Fatal(em, e)
	}
	if v := AvatarDyeReply567(3, [4]byte{1, 0, 0, 0}); len(v) != 11 || v[7] != 1 {
		t.Fatal(v)
	}
	p := EmblemProgressReply567(map[uint32]uint32{2: 15, 3: 10, 7: 5})
	if len(p) != 24 || le.Uint32(p[4:]) != 15 || le.Uint32(p[12:]) != 10 || le.Uint32(p[20:]) != 5 {
		t.Fatal(p)
	}
}
