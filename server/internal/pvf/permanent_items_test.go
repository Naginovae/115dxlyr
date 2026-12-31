package pvf

import (
	"bytes"
	"encoding/binary"
	"slices"
	"strings"
	"testing"
)

func TestPermanentItemTokensPreserveEffectsAndPackages(t *testing.T) {
	kept := []Token{
		{Type: 3, Text: "[minimum level]"}, {Value: 5},
		{Type: 3, Text: "[cool time]"}, {Value: 1000},
		{Type: 3, Text: "[stat change duration]"}, {Value: 3000},
		{Type: 3, Text: "[action expiration info]"}, {Type: 6, Text: "[date]"}, {Type: 6, Text: "2020-01-01"},
		{Type: 3, Text: "[package data include usable period]"}, {Value: 45}, {Value: 1}, {Value: 7},
		{Type: 3, Text: "[name]"}, {Type: 6, Text: "[expiration date]"},
	}
	source := slices.Clone(kept[:2])
	for _, name := range []string{
		"[expiration date]", "[usable period]", "[usable period after unsealing]",
		"[daily delete item]", "[weekly delete item]", "[fatiguetime monthly delete]",
		"[monthly delete]", "[title expiry date]", "[able expire by em]", "[booster result period restrict item]",
	} {
		source = append(source, Token{Type: 3, Text: name}, Token{Value: 7})
	}
	source = append(source, kept[2:]...)
	source = append(source, Token{Type: 3, Text: "[monthly delete]"})
	original := slices.Clone(source)
	if got := PermanentItemTokens(source); !slices.Equal(got, kept) || !slices.Equal(PermanentItemTokens(got), kept) {
		t.Fatalf("unexpected permanent projection: %v", got)
	}
	if !slices.Equal(original, source) {
		t.Fatal("permanent projection changed the source")
	}
}

func TestPermanentItemsArchiveIsolation(t *testing.T) {
	payload := binary.LittleEndian.AppendUint32(nil, 4)
	for _, c := range []Token{{Type: 3, Text: "[usable period]"}, {Value: 7}, {Type: 3, Text: "[cool time]"}, {Value: 250}} {
		payload = binary.LittleEndian.AppendUint32(append(payload, c.Type), uint32(c.Value))
		if c.Type == 3 {
			payload = binary.AppendUvarint(payload, uint64(len(c.Text)))
			payload = append(payload, c.Text...)
		}
	}
	hash := strings.Repeat("a", 64)
	file := makeScriptCache(t, hash, map[string][]byte{"a.STK": payload, "b.Equ": payload, "c.qst": payload, "d.etc": payload})
	open := func() *Archive {
		a, err := OpenScriptCache(file)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { a.Close() })
		return a
	}
	active, standard := open(), open()
	before, err := active.ReadRaw("a.stk")
	if err != nil {
		t.Fatal(err)
	}
	active.SetPermanentItems(true)
	if !active.Snapshot().PermanentItems || active.Snapshot().Checksum != hash || standard.PermanentItems() {
		t.Fatal("wrong catalog policy or source")
	}
	for _, name := range []string{"a.stk", "b.equ", "c.qst", "d.etc"} {
		got, err := active.Tokens(name)
		if err != nil {
			t.Fatal(err)
		}
		original, err := standard.Tokens(name)
		if err != nil || len(original) != 4 {
			t.Fatalf("standard %s: %v %v", name, original, err)
		}
		if name == "a.stk" || name == "b.equ" {
			original = original[2:]
		}
		if !slices.Equal(got, original) {
			t.Fatalf("projection for %s changed unexpected fields", name)
		}
	}
	after, err := active.ReadRaw("a.stk")
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("changed original script data")
	}
	active.SetPermanentItems(false)
	if cells, err := active.Tokens("a.stk"); err != nil || len(cells) != 4 {
		t.Fatal("original script could not be restored")
	}
}
