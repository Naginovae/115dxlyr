package catalog

import (
	"dnflocal/internal/pvf"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCollectBoxReal567(t *testing.T) {
	path := os.Getenv("DNF_TEST_COLLECTBOX_SCRIPTS")
	if path == "" {
		t.Skip("matching local script cache required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	c, e := LoadCollectBox567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(c.Boxes) != 21 || len(c.Buffs) != 19 || len(c.Boxes[20]) != 10 {
		t.Fatalf("box count=%d buff count=%d selected=%d", len(c.Boxes), len(c.Buffs), len(c.Boxes[20]))
	}
	items := []uint32{}
	for item := uint32(490718463); item <= 490718472; item++ {
		if !c.Contains(20, item) {
			t.Fatalf("missing orb %d", item)
		}
		items = append(items, item)
	}
	fame, effects, e := c.Project(20, items)
	if e != nil || fame != 425 || len(effects) != 40 {
		t.Fatalf("fame=%d effects=%d err=%v", fame, len(effects), e)
	}
	if _, _, e = c.Project(20, []uint32{items[0], items[0]}); e == nil {
		t.Fatal("duplicate item accepted")
	}
	if _, _, e = c.Project(21, items); e == nil {
		t.Fatal("wrong box accepted")
	}
}

// Independently read tokens exported by the installed PVF reader from the
// actual 56.7.15 package; string-table offsets differ, semantic cells must not.
func TestCollectBoxSemanticSource567(t *testing.T) {
	path := os.Getenv("DNF_TEST_COLLECTBOX_SCRIPTS")
	exports := os.Getenv("DNF_TEST_COLLECTBOX_EXPORT")
	if path == "" || exports == "" {
		t.Skip("matching local source export required")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	for _, name := range []string{CollectBoxInfoPath567, CollectBoxBuffPath567} {
		raw, e := os.ReadFile(filepath.Join(exports, filepath.Base(name)+".json"))
		if e != nil {
			t.Fatal(e)
		}
		type nativeToken struct {
			Kind byte
			Bits int32
			Text string
		}
		var current []nativeToken
		if e = json.Unmarshal(raw, &current); e != nil {
			t.Fatal(e)
		}
		old, e := a.Tokens(name)
		if e != nil || len(current) != len(old) {
			t.Fatalf("%s token count difference %d %d %v", name, len(current), len(old), e)
		}
		for i, tok := range current {
			got := old[i]
			if tok.Kind != got.Type {
				t.Fatalf("%s token %d kind mismatch", name, i)
			}
			switch tok.Kind {
			case 3, 6, 10:
				if tok.Text != got.Text {
					t.Fatalf("%s token %d value mismatch", name, i)
				}
			case 8:
				if tok.Text != got.Reference {
					t.Fatalf("%s token %d reference mismatch", name, i)
				}
			default:
				if tok.Bits != got.Value {
					t.Fatalf("%s token %d numeric mismatch", name, i)
				}
			}
		}
	}
}
