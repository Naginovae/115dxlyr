package catalog

import (
	"database/sql"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestMichaelaWindowModes(t *testing.T) {
	rows := []pvf.CompiledRecord{
		{Index: 0, Parent: -1, Name: "[RAID LIST WINDOW DIFFICULTY INFO]"},
		{Index: 1, Parent: 0, Name: "[INFO]"},
		{Index: 2, Parent: 1, Name: "[CHANNEL TYPE]", Cells: []pvf.CompiledCell{{Type: 4, Number: 121}}},
		{Index: 3, Parent: 1, Name: "[DIFFICULTY]", Cells: []pvf.CompiledCell{{Type: 1, Text: "normal"}, {Type: 1, Text: "new-mode"}}},
		{Index: 4, Parent: -1, Name: "[DIFFICULTY]", Cells: []pvf.CompiledCell{{Type: 1, Text: "unrelated"}}},
	}
	got, err := michaelaWindowModes(rows)
	if err != nil || !reflect.DeepEqual(got, map[uint32][]string{121: {"normal", "new-mode"}}) {
		t.Fatal(got, err)
	}
	rows[3].Parent = 0
	if _, err = michaelaWindowModes(rows); err == nil {
		t.Fatal("unrelated names accepted")
	}
}

func TestMichaelaNewBoardAndRewardEvidence(t *testing.T) {
	window := func(path, name string) pvf.CompiledTable {
		return pvf.CompiledTable{Path: path, Records: []pvf.CompiledRecord{
			{Index: 0, Parent: -1, Name: "[raid list window difficulty info]"},
			{Index: 1, Parent: 0, Name: "[info]"},
			{Index: 2, Parent: 1, Name: "[channel type]", Cells: []pvf.CompiledCell{{Type: 4, Number: 121}}},
			{Index: 3, Parent: 1, Name: "[difficulty]", Cells: []pvf.CompiledCell{{Type: 1, Text: name}}},
		}}
	}
	var report CNEntrySources
	for _, table := range []pvf.CompiledTable{
		window("etc/michaelaraid.normal.ctp", "normal"),
		window("etc/michaelaraid.future.ctp", "future"),
		window("etc/repeated.ctp", "NORMAL"),
		window("etc/board.ctp", "unpaired"),
		{Path: "etc/michaelaraid.unpaired.object.ctp"},
	} {
		if err := report.inspectMichaelaTable(table); err != nil {
			t.Fatal(err)
		}
	}
	tag := func(v string) pvf.Token { return pvf.Token{Type: 3, Text: "[" + v + "]"} }
	mode := func(v string) pvf.Token { return pvf.Token{Type: 6, Text: v} }
	raid := []pvf.Token{
		tag("phase difficulty"), mode("normal"), tag("clear reward item"), tag("state reward"), tag("/clear reward item"), tag("/phase difficulty"),
		tag("phase difficulty"), mode("future"), tag("/phase difficulty"),
		tag("phase difficulty"), mode("bonus"), tag("/phase difficulty"),
	}
	if err := report.inspectMichaelaRewards(map[byte][]pvf.Token{15: raid}); err != nil {
		t.Fatal(err)
	}
	check := report.MichaelaAudit
	if !report.MichaelaBoardPresent || !check.RewardFilePresent || !check.Raid15Present ||
		len(check.Tables) != 5 || len(check.WindowTables) != 4 ||
		!slices.Equal(report.MichaelaChannelModes[121], []string{"normal", "future", "unpaired"}) ||
		!slices.Equal(check.WindowWithoutRewards, []string{"unpaired"}) ||
		!slices.Equal(check.RewardsWithoutWindow, []string{"bonus"}) ||
		!slices.Equal(check.UnrecognizedModes, []string{"future", "unpaired", "bonus"}) ||
		!slices.Equal(check.NoNamedBoard, []string{"unpaired"}) ||
		!slices.Equal(check.MissingClearRewards, []string{"future", "bonus"}) {
		t.Fatalf("mode audit %+v", report)
	}
	var duplicate CNEntrySources
	if err := duplicate.inspectMichaelaRewards(map[byte][]pvf.Token{15: append(raid, raid...)}); err == nil {
		t.Fatal("duplicate reward accepted")
	}
}

func TestCNEntryPartialExport(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "partial.db")
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("CREATE TABLE scripts(path TEXT PRIMARY KEY, payload BLOB, sha256 BLOB)"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	a, err := pvf.OpenInspectionCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	report, err := InspectCNEntries(a)
	if err != nil || len(report.MissingIndices) != 8 || len(report.PrimevalRoad) != 0 ||
		report.MichaelaBoardPresent || report.MichaelaAudit.RewardFilePresent || report.MichaelaAudit.Raid15Present {
		t.Fatalf("partial cache misreported: %+v %v", report, err)
	}
	if err := report.inspectMichaelaRewards(map[byte][]pvf.Token{14: nil}); err != nil ||
		!report.MichaelaAudit.RewardFilePresent || report.MichaelaAudit.Raid15Present {
		t.Fatalf("missing raid 15: %+v %v", report, err)
	}
}

func TestCNEntrySources(t *testing.T) {
	path := os.Getenv("DNF_TEST_CTP_CACHE")
	if path == "" {
		t.Skip("requires original CN 1.1.0 and 1.0.3 offline merge")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	evidence, err := InspectCNEntries(a)
	if err != nil {
		t.Fatal(err)
	}
	want := map[uint32][]string{121: {"normal", "hard"}, 126: {"single", "match"}}
	if !evidence.MichaelaBoardPresent || !reflect.DeepEqual(evidence.MichaelaChannelModes, want) ||
		!reflect.DeepEqual(evidence.MichaelaRewardModes, []string{"hard", "match", "normal", "single"}) {
		t.Fatalf("window/rewards %+v", evidence)
	}
	check := evidence.MichaelaAudit
	if !check.RewardFilePresent || !check.Raid15Present || len(check.Tables) != 13 || len(check.WindowTables) != 1 ||
		len(check.UnrecognizedModes)+len(check.WindowWithoutRewards)+len(check.RewardsWithoutWindow)+len(check.MissingClearRewards)+len(check.NoNamedBoard)+len(evidence.MissingIndices) != 0 {
		t.Fatalf("incomplete merge %+v", evidence)
	}
	for name, rows := range evidence.PrimevalRoad {
		if len(rows) > 0 {
			t.Errorf("unexpected %s matches %v", name, rows)
		}
	}
}
