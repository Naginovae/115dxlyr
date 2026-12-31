package main

import (
	"encoding/binary"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
)

func TestRaidPickerEvents565(t *testing.T) {
	for _, tc := range []struct {
		channel uint32
		raid    byte
		want    bool
	}{{121, 15, true}, {126, 15, false}, {112, 14, true}, {120, 14, false}, {112, 15, false}, {121, 14, false}, {22, 0, false}, {121, 0, false}} {
		base := []uint16{627, 689, 899, 2449}
		m := raidSession{rule: catalog.RaidRecruitment{Raid: tc.raid}, judgment: &catalog.MichaelaJudgment{}, routes: map[string][]catalog.Dungeon{"heroes": {{ID: 400002242}, {ID: 400002235}}}}
		ids := m.pickerEvents565(tc.channel, base)
		ids, calendar := (&localActivities{v567: true}).loginList(tc.channel, ids)
		body, err := gamewire.CalendarEvents565(m.pickerEvents565(tc.channel, ids), calendar)
		if err != nil {
			t.Fatal(err)
		}
		var got []uint16
		for i := 0; i < int(binary.LittleEndian.Uint16(body)); i++ {
			got = append(got, binary.LittleEndian.Uint16(body[2+15*i:]))
		}
		want := []uint16{627, 689, 899, 2449}
		if tc.want {
			want = append(want, 2816)
		}
		if !slices.Equal(got, want) || len(base) != 4 {
			t.Fatalf("channel %d raid %d got %v want %v", tc.channel, tc.raid, got, want)
		}
		if slices.Contains(m.pickerEvents565(tc.channel, []uint16{627}), 2816) {
			t.Fatal("opened picker without channel event")
		}
		m.routes, m.judgment = nil, nil
		if slices.Contains(m.pickerEvents565(tc.channel, base), 2816) {
			t.Fatal("opened picker without playable route")
		}
	}
}

func TestChannelOpenEvents565FromScriptTypes(t *testing.T) {
	script := []byte("[dungeon]\n[/dungeon]\n[server] 2\n" +
		"   10 `黑鸦之境` 73 `[black_purgatory]` 0.0 ``\n" +
		"   11 `奥兹玛攻坚战` 76 `[ozma_raid]` 0.0 ``\n" +
		"   12 `奥兹玛攻坚战(单人)` 78 `[ozma_guide]` 0.0 ``\n" +
		"   14 `伊斯大陆` 81 `[ispins_legion]` 0.0 ``\n" +
		"   17 `苏醒之森` 96 `[foa_legion]` 0.0 ``\n" +
		"   22 `贝尔玛尔公国` 22 `[bel_myre_duchy]` 0.0 ``\n" +
		"   49 `美神维纳斯` 99 `[venus_legion]` 0.0 ``\n" +
		"   50 `末世录` 119 `[apocalypse]` 0.0 ``\n" +
		"   56 `雾岚黄昏战` 111 `[inae_dusk_war_raid]` 0.0 ``\n" +
		"   58 `狄瑞吉 : 终幕` 112 `[delezie_raid]` 0.0 ``\n" +
		"   63 `米歇尔 : 终焉之光` 121 `[michaela_raid]` 0.0 ``\n" +
		"[/server]\n")
	got := channelOpenEvents565(script)
	want := map[uint16]bool{482: true, 776: true, 680: true, 681: true, 627: true, 1007: true, 812: true, 899: true, 689: true}
	if len(got) != len(want) {
		t.Fatalf("events=%v want %d ids", got, len(want))
	}
	for _, id := range got {
		if !want[id] {
			t.Fatalf("unexpected event %d in %v", id, got)
		}
	}
	for i := 1; i < len(got); i++ {
		if got[i-1] >= got[i] {
			t.Fatalf("not strictly sorted: %v", got)
		}
	}
}

func TestChannelOpenEvents565PlainScriptHasNoEvents(t *testing.T) {
	script := []byte("[server] 1\n   22 `x` 22 `[bel_myre_duchy]` 0.0 ``\n   1 `trade` 3 `[trade]` 0.0 ``\n[/server]\n")
	if got := channelOpenEvents565(script); len(got) != 0 {
		t.Fatalf("ordinary channels produced events %v", got)
	}
}
