package catalog

import (
	"dnflocal/internal/pvf"
	"testing"
)

func TestWorldNeedQuestCacheOnly(t *testing.T) {
	tag := func(text string) pvf.Token { return pvf.Token{Type: 3, Text: text} }
	number := func(id int32) pvf.Token { return pvf.Token{Value: id} }
	start, end := tag("[need quest]"), tag("[/need quest]")
	area := func(rule ...pvf.Token) WorldArea {
		t.Helper()
		cells := []pvf.Token{tag("[area]"), number(1), {Type: 6, Text: "town.map"}, tag("[permission]")}
		cells = append(cells, rule...)
		cells = append(cells, tag("[/permission]"), tag("[/area]"))
		areas, err := parseWorldAreas(38, cells)
		if err != nil || len(areas) != 1 {
			t.Fatalf("parse area: %d rows, %v", len(areas), err)
		}
		return areas[0]
	}
	a := area(tag("[need level]"), number(10), start, number(3145), end)
	a.Pending = append(a.Pending, "dynamic portal destination")
	if id, err := a.EntryQuest(pvf.FormatScriptCache); err != nil || id != 3145 || a.MinimumLevel != 10 {
		t.Fatalf("quest=%d, level=%d, err=%v", id, a.MinimumLevel, err)
	}
	if _, err := a.EntryQuest(pvf.FormatNKPI); err == nil {
		t.Fatal("accepted cache-only rule outside cache mode")
	}
	if id, err := area().EntryQuest(pvf.FormatScriptCache); err != nil || id != 0 {
		t.Fatalf("ordinary area: quest=%d, err=%v", id, err)
	}
	if id, err := area(start, number(1), end, tag("[need level]"), number(10)).EntryQuest(pvf.FormatScriptCache); err != nil || id != 1 {
		t.Fatalf("quest before level: quest=%d, err=%v", id, err)
	}
	for name, invalid := range map[string]WorldArea{
		"zero":          area(start, number(0), end),
		"negative":      area(start, number(-1), end),
		"overflow":      area(start, number(65536), end),
		"wrong type":    area(start, pvf.Token{Type: 6, Value: 3145}, end),
		"multiple IDs":  area(start, number(1), number(2), end),
		"extra value":   area(start, number(1), end, number(2)),
		"duplicate":     area(start, number(1), end, start, number(1), end),
		"unclosed":      area(start, number(1)),
		"empty":         area(start, end),
		"off quest":     area(tag("[off quest]"), number(1), tag("[/off quest]")),
		"in progress":   area(tag("[in progress quest]"), number(1), tag("[/in progress quest]")),
		"extra rule":    area(start, number(1), end, tag("[legend area show gate rate]"), number(1)),
		"no definition": {Pending: a.Pending},
		"no markers":    {Definition: a.Definition},
	} {
		if _, err := invalid.EntryQuest(pvf.FormatScriptCache); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}
