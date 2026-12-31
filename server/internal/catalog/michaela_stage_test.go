package catalog

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestMichaelaWeeklyEntrance(t *testing.T) {
	weekly := func(entry ...pvf.Token) Script {
		return Script{Cells: slices.Concat([]pvf.Token{
			tag("[minimum required level]"), num(110), tag("[basis level]"), num(145),
			tag("[maze info]"), tag("[map specification]"), str("map"), num(0), num(0), num(10),
			str("map"), num(1), num(0), num(11), str("boss"), num(1), num(2), num(12),
			tag("[/map specification]"), tag("[default start map]"),
		}, entry, []pvf.Token{
			tag("[start map]"), num(0), num(0), num(1), num(0), tag("[/start map]"),
			tag("[boss map]"), num(1), num(2), tag("[/boss map]"),
			tag("[dungeon type]"), str("michaela raid object"), tag("[no fatigue]"),
			tag("[no experience monster and result]"), tag("[disable drop item]"),
		})}
	}
	d, err := projectMichaelaStage(100005226, weekly(num(1), num(0)), true)
	if err != nil || len(d.Rooms) != 1 || d.Rooms[0].ID != 11 || d.Start != [2]byte{1, 0} ||
		d.Boss != [2]byte{1, 2} || d.MinimumLevel != 110 || !d.NoFatigue || !d.NoExperience || !d.ExcludeGoldDrop ||
		len(section(d.Source.Cells, "[start map]")) != 4 {
		t.Fatalf("incorrect weekly start: %v", err)
	}
	for _, invalid := range []Script{
		weekly(), weekly(num(1), num(2)), weekly(num(0), num(0), num(1), num(0)),
	} {
		if _, err := projectMichaelaStage(100005226, invalid, true); err == nil {
			t.Fatal("accepted an ambiguous or non-start room")
		}
	}
}

func TestMichaelaStagesFromCNCache(t *testing.T) {
	filename := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if dir := os.Getenv("DNF_TEST_CATALOG_DIR"); filename == "" && dir != "" {
		filename = filepath.Join(dir, "scripts.db")
	}
	if filename == "" {
		t.Skip("requires the CN Michaela script cache")
	}
	a, err := pvf.OpenScriptCache(filename)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	stages, err := ImportMichaelaStages(a)
	if err != nil {
		t.Fatal(err)
	}
	for i, expected := range [][2]uint32{
		{100016904, 109019390}, {100016909, 109019392}, {100016899, 109019389},
		{100016914, 109019393}, {100016898, 109019287}, {100016903, 109019387},
		{100016908, 109019386}, {100016913, 109019385}, {100016895, 109019646},
		{100016896, 109019648}, {100016897, 109019647},
	} {
		id := uint32(100005126 + i)
		d := stages[id]
		if d.ID != id || d.MinimumLevel != 115 || d.Basis != 145 || d.Start != [2]byte{} ||
			!d.NoFatigue || !d.NoExperience || !d.ExcludeGoldDrop || !hasSection(d.Source.Cells, "[disable drop item]") ||
			!(Gameplay{}).ClearDisabled(d) || d.ClearMap != 0 || len(d.Rooms) != 1 {
			t.Fatalf("stage %d lost its entry rules", id)
		}
		r := d.Rooms[0]
		if r.ID != expected[0] || r.Source.Path == "" || len(r.Monsters) != 1 || r.Monsters[0].Template != expected[1] ||
			r.Monsters[0].Level != 145 || r.Monsters[0].Rank != 3 || r.Monsters[0].Row != 0 {
			t.Fatalf("stage %d map %d has unexpected actors: %+v", id, r.ID, r.Monsters)
		}
		if id == 100005135 && d.Boss != [2]byte{1, 0} {
			t.Fatal("moved the boss coordinate to the opening actor")
		}
	}
	for i, room := range []uint32{100017264, 100017273, 100017282, 100017288} {
		id := uint32(100005226 + i)
		if d, ok := stages[id]; ok && (len(d.Rooms) != 1 || d.Rooms[0].ID != room || len(d.Rooms[0].Monsters) == 0) {
			t.Fatalf("weekly stage %d used a substitute entrance", id)
		}
	}
	t.Logf("imported %d normal and %d weekly stages", 11, len(stages)-11)
}
