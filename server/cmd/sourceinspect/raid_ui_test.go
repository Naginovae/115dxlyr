package main

import (
	"slices"
	"strings"
	"testing"

	"golang.org/x/text/encoding/unicode"
)

func TestRaidUIButtonLabels(t *testing.T) {
	cache := func(key, text string) string {
		t.Helper()
		raw, err := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewEncoder().String(text + "\x00")
		if err != nil {
			t.Fatal(err)
		}
		return entryFixture(t, nil, map[string][]byte{key: []byte(raw)})
	}
	ui := cache(raidUIArtifact, `<ROOT><CONTROL><CNBoardImage><CNUIControlImage>
	<CNBoardImage ID="STR:tab_bt2">
	  <CNButton ID="STR:basic" ButtonName="STR:&lt;20::normal&gt;"/>
	  <CNButton ID="STR:hard" ButtonName="STR:&lt;20::hard&gt;"/>
	</CNBoardImage>
	<CNBoardImage ID="STR:tab_bt11">
	  <CNButton ID="STR:heroes" ButtonName="STR:&lt;20::Delezie_Nightmare_00&gt;"/>
	</CNBoardImage>
	</CNUIControlImage></CNBoardImage></CONTROL></ROOT>`)
	labels := cache(raidStringsArtifact, "normal>普通\r\r\nhard>困难\nMichaela_Judgement_RewardTitle>审判模式\nDelezie_Nightmare_00>噩梦")
	r, err := inspectRaidUI(ui, labels)
	want := []raidButton{{"tab_bt2", "basic", "normal", "普通"}, {"tab_bt2", "hard", "hard", "困难"}, {"tab_bt11", "heroes", "Delezie_Nightmare_00", "噩梦"}}
	if err != nil || r.Templates != 2 || r.HeroesCount != 1 || r.RewardTitleBound || r.RewardTitle != "审判模式" || !slices.Equal(r.Bindings, want) {
		t.Fatalf("bindings %+v, error %v", r, err)
	}
	for _, pair := range [][2]string{{ui, ""}, {"", labels}, {ui, ui}, {labels, labels}} {
		if _, err := inspectRaidUI(pair[0], pair[1]); err == nil || !strings.Contains(err.Error(), "-cn-raid-") {
			t.Fatalf("expected specific cache error, got %v", err)
		}
	}
	incomplete := cache(raidStringsArtifact, "normal>普通\nhard>困难\nMichaela_Judgement_RewardTitle>审判模式")
	if _, err := inspectRaidUI(ui, incomplete); err == nil || !strings.Contains(err.Error(), "Delezie_Nightmare_00") {
		t.Fatalf("missing heroes label: %v", err)
	}
}
