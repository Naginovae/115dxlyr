package catalog

import (
	"dnflocal/internal/pvf"
	"os"
	"path/filepath"
	"testing"
)

func TestNPCFavorSource567(t *testing.T) {
	d := os.Getenv("DNF_TEST_567_BASE")
	if d == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(filepath.Join(d, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	r, e := ImportNPCFavor567(a)
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Leaders) != 154 || len(r.Shared) != 248 || len(r.Common) != 6 || len(r.Extra) != 109 || len(r.Colors) != 48 || r.MinimumLevel != 20 || r.DailyLimit != 5 {
		t.Fatal("current source drift")
	}
	for _, id := range []uint32{3033, 3034, 3035, 3036} {
		if r.Common[id] != (NPCFavorGift567{100, 200, 600}) {
			t.Fatal("gift mapping")
		}
	}
	if r.Common[3262] != (NPCFavorGift567{100, 400, 900}) || r.Common[3037] != (NPCFavorGift567{100, 100, 300}) {
		t.Fatal("gift mapping")
	}
}
