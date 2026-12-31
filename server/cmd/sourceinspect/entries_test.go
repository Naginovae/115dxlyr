package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func cacheRow(cells ...any) []byte {
	row := binary.LittleEndian.AppendUint32(nil, uint32(len(cells)))
	for _, cell := range cells {
		switch v := cell.(type) {
		case int:
			row = binary.LittleEndian.AppendUint32(append(row, 0), uint32(v))
		case string:
			kind := byte(6)
			if strings.HasPrefix(v, "<") {
				kind = 8
			}
			row = append(row, kind, 0, 0, 0, 0)
			row = append(binary.AppendUvarint(row, uint64(len(v))), v...)
		}
	}
	return row
}

func entryFixture(t *testing.T, scripts, artifacts map[string][]byte) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "国服 #1.db")
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE scripts(path TEXT PRIMARY KEY, payload BLOB, sha256 BLOB)")
	exec("CREATE TABLE artifacts(name TEXT PRIMARY KEY, payload BLOB, sha256 BLOB)")
	for table, rows := range map[string]map[string][]byte{"scripts": scripts, "artifacts": artifacts} {
		for name, payload := range rows {
			h := sha256.Sum256(payload)
			exec("INSERT INTO "+table+" VALUES (?,?,?)", name, payload, h[:])
		}
	}
	return filename
}

func TestInspectEntriesOriginalExport(t *testing.T) {
	file := entryFixture(t, map[string][]byte{
		"list/quest.lst":               cacheRow(47, "Quest\\0001.qst", 3, "quest/0001.qst"),
		"quest/0001.qst":               cacheRow("神秘旅客的托付之物"),
		"list/dungeon.lst":             cacheRow(50, "primeval_road/level.dgn", 51, "Rift-of-Boundary/missing.dgn"),
		"primeval_road/level.dgn":      cacheRow(),
		"list/stackable.lst":           cacheRow(400000123, "123.stk"),
		"123.stk":                      cacheRow("<13::name_123>", "<13::name_123>"),
		"2026/Primeval-Road/intro.evt": cacheRow(),
		"npc/common.npc":               cacheRow("调律之摇篮"),
	}, map[string][]byte{
		"cn115-strings-v1:13":                                  []byte(`{"name_123":"\u592a\u521d\u4e4b\u8def通行证"}`),
		"cn115-catalog-v2:activities-v4":                       []byte(`{"Activities":[{"Id":608,"Path":"a.evt","Code":"Road_To_Primeval"}]}`),
		"compiled-table-raw-v1:2026/riftofboundary/reward.ctp": {0},
		"text-v1:string/event.chn.str":                         {0x2a, 0x59, 0x1d, 0x52, 0x4b, 0x4e, 0xef, 0x8d},
	})
	got, err := inspectEntries(file)
	if err != nil {
		t.Fatal(err)
	}
	if hits := got.PrimevalRoad["dungeon"]; len(hits) != 1 || hits[0].ID != 50 || !hits[0].HasScript {
		t.Fatalf("indexed hits changed: %+v", hits)
	}
	if !slices.Contains(got.MissingIndices, "npc") || got.MichaelaBoardPresent {
		t.Fatal("incomplete export mistaken for a full one")
	}
	want := []roadCandidate{
		{Source: "cn115-catalog-v2:activities-v4", Path: "a.evt", Match: "road_to_primeval", IDs: []uint32{608}},
		{Source: "cn115-strings-v1:13", Match: "太初之路", Reference: "<13::name_123>"},
		{Source: "compiled-table-raw-v1", Path: "2026/riftofboundary/reward.ctp", Match: "riftofboundary"},
		{Source: "list/dungeon.lst", Path: "Rift-of-Boundary/missing.dgn", Match: "rift-of-boundary", IDs: []uint32{51}},
		{Source: "scripts", Path: "123.stk", Match: "太初之路", Reference: "<13::name_123>", IDs: []uint32{400000123}},
		{Source: "scripts", Path: "2026/Primeval-Road/intro.evt", Match: "primeval-road"},
		{Source: "scripts", Path: "npc/common.npc", Match: "调律之摇篮"},
		{Source: "scripts", Path: "primeval_road/level.dgn", Match: "primeval_road", IDs: []uint32{50}},
		{Source: "scripts", Path: "quest/0001.qst", Match: "神秘旅客的托付之物", IDs: []uint32{3, 47}},
		{Source: "text-v1", Path: "string/event.chn.str", Match: "太初之路"},
	}
	if !reflect.DeepEqual(got.PrimevalRoadCandidates, want) {
		t.Fatalf("candidates %+v", got.PrimevalRoadCandidates)
	}
}

func TestOrdinaryBoundaryAndArtAreNotEntries(t *testing.T) {
	file := entryFixture(t, map[string][]byte{
		"list/dungeon.lst":                    cacheRow(1, "boundary/ordinary.dgn"),
		"boundary/ordinary.dgn":               cacheRow("调律之边界", "太初装备", "sprite/primeval_road.img", "sprite/太初之路.img"),
		"live/event/sd_primeval/primeval.evt": cacheRow("太初装备活动"),
		"sprite/primevalroad.npk":             cacheRow("太初之路"),
	}, map[string][]byte{
		"raw-v1:primevalroad/ui.img": {1},
		"cn115-strings-v1:13":        []byte(`{"name_123":"调律之边界","banner":"sprite/太初之路.img"}`),
	})
	got, err := inspectEntries(file)
	if err != nil || len(got.PrimevalRoadCandidates) != 0 {
		t.Fatalf("unrelated candidates: %+v %v", got, err)
	}
}
