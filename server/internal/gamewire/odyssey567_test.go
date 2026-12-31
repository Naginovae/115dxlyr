package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"dnflocal/internal/characters"
)

func TestOdyssey567AccountAndActor(t *testing.T) {
	r := characters.Role{ID: 4, Profession: 1, Growth: 3, Name: "测试", Level: 2, Fame: 1298, Mode: characters.CharacterModeOdyssey, StandSlot: 2}
	normal := r
	normal.Mode = characters.CharacterModeOrdinary
	ok := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	roster, e := characters.ListWithChannelUnlocks567([]characters.Role{r}, nil)
	ok(e)
	compare, e := characters.ListWithChannelUnlocks567([]characters.Role{normal}, nil)
	ok(e)
	i := len(roster) - 10 - 4 - 93 + 67
	if roster[i] != 5 || compare[i] != 0 || binary.LittleEndian.Uint32(roster[i+1:]) != r.Fame {
		t.Fatal("invalid 567 mode byte")
	}
	roster[i] = 0
	if !bytes.Equal(roster, compare) {
		t.Fatal("corrupt ordinary roster")
	}
	for _, items := range [][]characters.Item{nil, {{Space: 3, Slot: 12, Template: 401040095}}} {
		original, e := UserInfoBasic565WithEquipment(4, r.Name, r.Profession, r.PackedGrowth(), r.Level, items)
		ok(e)
		pos, e := ActorEmblemOffset567(original)
		ok(e)
		projected, e := WithOdyssey567(original, r)
		ok(e)
		wire, e := ActorBasic567(projected)
		ok(e)
		if wire[pos-13+4] != 5 || original[pos-13] != 0 {
			t.Fatal("actor mode or input corrupted")
		}
		projected[pos-13] = 0
		if !bytes.Equal(projected, original) {
			t.Fatal("other appearance fields changed")
		}
	}
	long := r
	long.Name = "一二三四五六七八九十一二三四五"
	b, e := OdysseyAccount567([]characters.Role{normal, r, long}, time.Now())
	ok(e)
	if b[4] != 2 || b[8+36+6+28] != 0 || b[8+36+6+27] == 0 {
		t.Fatal("account size or name truncation")
	}
	_, packed, e := PackNotificationCN(0, 2849, b)
	ok(e)
	if !packed {
		t.Fatal("account not packed")
	}
	if _, e = OdysseyProgress567([]uint32{123, 123}); e == nil {
		t.Fatal("duplicate progress")
	}
}
