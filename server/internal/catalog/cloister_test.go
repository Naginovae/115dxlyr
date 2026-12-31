package catalog

import (
	"os"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

// A quest can appear with a valid NPC index even if its field animation is
// missing. Check the actual animation resolved relative to both book scripts.
func TestCloisterBookFieldAssets(t *testing.T) {
	path := os.Getenv("DNF_TEST_CLOISTER_CACHE")
	if path == "" {
		t.Skip("requires staged nightmare cloister catalog")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	const dir = cloisterRoot + "npc/the_book_of_nightmares/"
	for _, where := range []string{"seria", "town"} {
		npc, err := ReadScript(a, dir+"the_book_of_nightmares_"+where+".npc")
		if err != nil {
			t.Fatal(err)
		}
		if roadInts(section(npc.Cells, "[default npc visible]"), 0) || !roadInts(section(npc.Cells, "[open visible event]"), CloisterBookEvent) {
			t.Fatalf("%s book is hidden or disconnected from the event", where)
		}
		asset := section(npc.Cells, "[field animation]")
		if len(asset) != 1 || asset[0].Text == "" {
			t.Fatalf("no field animation for %s", where)
		}
		anim, err := ReadScript(a, dir+strings.ToLower(asset[0].Text))
		if err != nil {
			t.Fatalf("missing field animation for %s: %v", where, err)
		}
		img := section(anim.Cells, "[IMAGE PATH]")
		if !roadInts(section(anim.Cells, "[FRAME MAX]"), 14) || len(img) != 1 || !strings.EqualFold(img[0].Text, cloisterRoot+"npc/thebookofnightmares.img") {
			t.Fatalf("invalid book animation for %s", where)
		}
	}
}

func TestCloisterProjection(t *testing.T) {
	path := os.Getenv("DNF_TEST_CLOISTER_CACHE")
	if path == "" {
		t.Skip("requires staged nightmare cloister catalog")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	w := WorldCatalog{}
	w.Source.Checksum = strings.Repeat("c", 64)
	w.Areas = map[string]WorldArea{AreaKey(38, 1): {Town: 38, Area: 1, SeriaReturnWarp: true}}
	q := QuestCatalog{Quests: map[uint32]QuestDefinition{}}
	q.Source.Checksum = w.Source.Checksum
	c, err := InstallCloister(a, &w, &q)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Weeks) != 6 || len(q.Quests) != 2 || len(w.Areas) != 2 || c.Current(c.Weeks[0].Start.Add(-time.Second)) != nil || c.Current(c.Weeks[5].End) != nil {
		t.Fatal("invalid schedule or world")
	}
	main, err := ReadScript(a, cloisterRoot+"etc/nightmarecloister.cos")
	if err != nil {
		t.Fatal(err)
	}
	library := w.Areas[AreaKey(CloisterTown, 0)]
	if !c.DirectFromSeria || !roadInts(section(main.Cells, "[contents area]"), 38, 1, 651, 280) ||
		!roadInts(section(library.Map.Cells, "[move map start position]"), 780, 300, 0) {
		t.Fatal("room challenge or library placement is missing")
	}
	book, err := ReadScript(a, cloisterRoot+"npc/the_book_of_nightmares/the_book_of_nightmares_seria.npc")
	if err != nil {
		t.Fatal(err)
	}
	if !roadAction(section(book.Cells, "[role]"), "[open link event popup]", 0) ||
		!roadInts(section(book.Cells, "[int data]"), CloisterMainEvent, 145) ||
		!roadAction(section(book.Cells, "[role]"), "[item shop]", 100000904) {
		t.Fatal("room book must open the challenge panel and retain its own shop")
	}
	for i, v := range c.Weeks {
		if c.Current(v.Start) != &c.Weeks[i] || c.Current(v.End.Add(-time.Second)) != &c.Weeks[i] || len(v.Dungeon.Rooms) != 17 || v.Dungeon.ID != []uint32{400002170, 400002171, 400002172, 400002173, 400002175, 400002176}[i] {
			t.Fatal(i)
		}
	}
	if _, err := InstallCloister(a, &w, &q); err == nil {
		t.Fatal("duplicate install")
	}
}
