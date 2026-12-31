package main

import (
	"encoding/binary"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Check the actual N108 wire rows for both catalog configurations. The
// account's optional Destiny feature must only respond to explicit requests.
func TestPrimevalRoadLoginActiveEvents(t *testing.T) {
	script := localRaidSeed(t).Script()
	channels := channelOpenEvents565(script)
	if !slices.Contains(channels, 689) || !slices.Contains(channels, 627) {
		t.Fatal("missing Michaela or Venus in the CN channel fixture")
	}
	for _, road := range []*catalog.PrimevalRoad{nil, {}} {
		ids := roadTownEvents(road, channelOpenEvents565(script))
		body, err := gamewire.ActiveEvents565(ids)
		if err != nil {
			t.Fatal(err)
		}
		count := int(binary.LittleEndian.Uint16(body))
		if len(body) < 2+15*count+1 || len(body)%4 != 0 {
			t.Fatalf("invalid N108 length %d for %d rows", len(body), count)
		}
		var got []uint16
		for i := 0; i < count; i++ {
			id := binary.LittleEndian.Uint16(body[2+15*i:])
			if id == gamewire.DestinyEvent {
				t.Fatal("login exposed event 4171")
			}
			got = append(got, id)
		}
		want := slices.Clone(channels)
		if road != nil {
			want = append(want, catalog.PrimevalRoadEvent)
			slices.Sort(want)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("road enabled=%t, N108 %v, expected %v", road != nil, got, want)
		}
	}
}

// enterRole is a closure in main. Guard the call site as well as the
// encoder, since the former regression appended a saved profile's window
// after assembling the channel list. Ignore comments and explicit requests
// elsewhere in the session.
func TestPrimevalRoadLoginNoDestinyPopup(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var entry *ast.FuncLit
	ast.Inspect(f, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if ok && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
			if lhs, ok := assign.Lhs[0].(*ast.Ident); ok && lhs.Name == "enterRole" {
				entry, _ = assign.Rhs[0].(*ast.FuncLit)
			}
		}
		return entry == nil
	})
	if entry == nil {
		t.Fatal("character selection handler not found")
	}
	sends := 0
	ast.Inspect(entry, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.Ident:
			if v.Name == "DestinyEvent" || v.Name == "DestinyStatus" {
				t.Errorf("unexpected %s during login", v.Name)
			}
		case *ast.BasicLit:
			if v.Kind == token.INT && (v.Value == "4171" || v.Value == "2047") {
				t.Errorf("unexpected Destiny event/window %s during login", v.Value)
			}
		case *ast.CallExpr:
			fn, ok := v.Fun.(*ast.Ident)
			if !ok || fn.Name != "send" || len(v.Args) != 3 {
				return true
			}
			if id, ok := v.Args[1].(*ast.BasicLit); ok && id.Value == "108" {
				sends++
			}
		}
		return true
	})
	if sends != 1 {
		t.Fatalf("login contains %d N108 sends, expected one", sends)
	}
}

func TestPrimevalRoadLoginPreservesConquest(t *testing.T) {
	cache := os.Getenv("DNF_TEST_565_CACHE")
	if cache == "" {
		t.Skip("set DNF_TEST_565_CACHE to test the active event overlay")
	}
	courses, wc, before := conquestTestDirectory(t)
	a, err := pvf.OpenInspectionCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	qc, err := catalog.LoadQuests(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = installRoadTown(a, wc, &qc); err != nil {
		t.Fatal(err)
	}
	_, after, err := withLocalRaids(localRaidSeed(t), before.table, wc, &qc, courses)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before.types, after.types) {
		t.Fatalf("event changed available channels: %v -> %v", before.types, after.types)
	}
	for _, channels := range []localRaidChannels{before, after} {
		for _, typ := range []uint32{101, 102, 103, 108, 109, 116, 117, 122} {
			if !channels.enabled(typ) || courses[typ] == nil || !channels.allowTown(typ, courses[typ].rule.Recruiting.Town) || channels.allowTown(typ, catalog.PrimevalRoadTown) {
				t.Fatalf("unexpected conquest login route %d", typ)
			}
		}
		for _, level := range []byte{114, 115} {
			mask := channels.conquestMask([]characters.Role{{Level: level}})
			if len(mask) != 16 || (mask[0] == 1) != (level == 115) {
				t.Fatalf("level %d conquest mask %x", level, mask)
			}
		}
	}
}
