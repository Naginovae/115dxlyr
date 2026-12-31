package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestConquestCountPacketsAndInlineDetail(t *testing.T) {
	rows := []ConquestCounter{{Dungeon: 100003630, Left: 1, Rewards: 1}, {Dungeon: 100005214, Used: 1, Rewards: 1}}
	packets, err := ConquestCountPackets(rows)
	if err != nil || len(packets) != 3 {
		t.Fatal(packets, err)
	}
	totals := packets[0].Body
	if packets[0].ID != 1726 || len(totals) != 24 || totals[0] != 2 || totals[5] != 1 || totals[10] != 1 || totals[11] != 1 || binary.LittleEndian.Uint32(totals[12:]) != rows[1].Dungeon || totals[16] != 1 {
		t.Fatalf("shared/exhausted %x", totals)
	}
	for i, r := range rows {
		p := packets[i+1]
		if p.ID != 537 || len(p.Body) != 8 || binary.LittleEndian.Uint32(p.Body) != r.Dungeon || p.Body[4] != 0 || p.Body[5] != r.Left {
			t.Fatalf("entries %x", p.Body)
		}
	}
	if _, err := ConquestCountPackets([]ConquestCounter{rows[0], rows[0]}); err == nil {
		t.Fatal("duplicate id")
	}
	base, err := UserInfoAddition565(10, map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if err != nil {
		t.Fatal(err)
	}
	pages := [2][]Skill{{{ID: 5, Level: 3}, {ID: 8, Level: 2}}, {{ID: 7, Level: 1}}}
	body, err := RefreshActorDetail565(base, 10, 7200, []SpaceRow{{Record: EquipmentRecord(12, 101010373, 20)}}, pages)
	if err != nil {
		t.Fatal(err)
	}
	start := len(body) - actorDetail565TailCapacity + 20 + 2*54 + 3*3 + 1
	body[start-1] = 12
	body[start+19] = 42
	before := bytes.Clone(body)
	if !SetActorConquestCounts565(body, rows) || !bytes.Equal(body[:start], before[:start]) || body[start] != 2 || body[start+35] != 42 || !IsEntry565ActorDetail(body) {
		t.Fatal("invalid actor layout")
	}
	for i, r := range rows {
		slot := body[start+1+i*8:]
		if binary.LittleEndian.Uint32(slot) != r.Dungeon || !bytes.Equal(slot[4:8], []byte{0, 0, r.Used, r.Left}) {
			t.Fatalf("row %d: %x", i, slot[:8])
		}
	}
	if SetActorConquestCounts565(body, rows) {
		t.Fatal("overwrote live rows")
	}
	copyBody := bytes.Clone(before)
	if SetActorConquestCounts565(copyBody, make([]ConquestCounter, 100)) || !bytes.Equal(copyBody, before) {
		t.Fatal("overflow changed actor")
	}
}
