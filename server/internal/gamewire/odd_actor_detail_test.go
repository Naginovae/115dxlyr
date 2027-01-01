package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestOddActorDetail565PreservesEquipmentAndSkillTail(t *testing.T) {
	base, e := UserInfoAddition565(10, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if e != nil {
		t.Fatal(e)
	}
	rows := []SpaceRow{{Record: EquipmentRecord(12, 101010373, 20)}}
	trees := [2][]Skill{{{ID: 11, Level: 2}}, {{ID: 13, Level: 3}}}
	body, e := RefreshActorDetail565(base, 10, 7200, rows, trees)
	if e != nil {
		t.Fatal(e)
	}
	before := bytes.Clone(body)
	raw := make([]byte, 212)
	for i := 128; i < 144; i++ {
		raw[i] = byte(i)
	}
	other := make([]byte, 212)
	other[128] = 99
	items := []characters.Item{{Space: 47, Slot: 208, Template: 400410198, State: other}, {Space: 47, Slot: 0, Template: 400410181, State: raw}, {Space: 47, Slot: 200, Template: 400410181, State: raw}}
	got, e := ActorDetailOdds565(body, rows, items)
	if e != nil {
		t.Fatal(e)
	}
	at := 359 + 1 + 134 + 13
	if got[at] != 2 || len(got) != len(body)+42 || got[at+1] != 200 || binary.LittleEndian.Uint32(got[at+2:]) != 400410181 || !bytes.Equal(got[at+6:at+22], raw[128:144]) || got[at+22] != 208 || binary.LittleEndian.Uint32(got[at+23:]) != 400410198 || !bytes.Equal(got[at+27:at+43], other[128:144]) || !bytes.Equal(got[:at], before[:at]) || !bytes.Equal(got[at+43:], before[at+1:]) || !bytes.Equal(body, before) {
		t.Fatal("unexpected odd projection")
	}
	if e = SetActorDetailFame565(got, 123); e != nil {
		t.Fatal(e)
	}
	empty, e := ActorDetailOdds565(body, rows, items[1:2])
	if e != nil || !bytes.Equal(empty, body) {
		t.Fatal("bag-only modified actor", e)
	}
	if _, e = ActorDetailOdds565(body, rows, append(items, items[0])); e == nil {
		t.Fatal("duplicate worn slot accepted")
	}
	if _, e = ActorDetailOdds565(got, rows, items); e == nil {
		t.Fatal("double insertion accepted")
	}
	items[0].State = nil
	if _, e = ActorDetailOdds565(body, rows, items); e == nil {
		t.Fatal("missing raw state accepted")
	}
}
