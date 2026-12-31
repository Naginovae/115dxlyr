package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestRaidDifficultyFame(t *testing.T) {
	m := raidDifficulty{7, "apc", 78, 3}
	row := []pvf.Token{{Type: 3, Text: "[channel kind]"}, {Value: 78}, {Type: 3, Text: "[mode]"}, {Value: 2}, {Value: 11604}, {Value: 3}, {Value: 12022}}
	if value, err := m.fame([][]pvf.Token{row}, nil); err != nil || value != 12022 {
		t.Fatalf("APC fame %d, %v", value, err)
	}
	for _, bad := range [][][]pvf.Token{nil, {row[:5]}, {row[:6]}, {row, row}} {
		if _, err := m.fame(bad, nil); err == nil {
			t.Errorf("accepted missing, partial or duplicate fame: %v", bad)
		}
	}
	hard := raidDifficulty{8, "hard", 0, 1}
	if value, err := hard.fame(nil, []pvf.Token{{Type: 3, Text: "[HARD LIMIT FAME]"}, {Value: 21817}}); err != nil || value != 21817 {
		t.Fatalf("hard fame %d, %v", value, err)
	}
}

func TestRaidDifficultyCN(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	base, err := ImportRaidRoutes(a)
	if err != nil {
		t.Fatal(err)
	}
	mic, err := ImportMichaelaStages(a)
	if err != nil {
		t.Fatal(err)
	}
	for i := uint32(100005126); i <= 100005136; i++ {
		base[15] = append(base[15], mic[i])
	}
	dir, err := ImportDiregieStages(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range DiregieStageOrder() {
		base[14] = append(base[14], dir[id])
	}
	for _, id := range []byte{14, 15} {
		tail, err := ImportSoloRaidTail(a, id, base[id][0].MinimumFame)
		if err != nil {
			t.Fatal(err)
		}
		base[id] = append(base[id], tail...)
	}
	routes, err := ImportRaidDifficultyRoutes(a, base)
	if err != nil {
		t.Error(err)
	}
	for _, m := range []struct {
		raid                     byte
		mode                     string
		count, actors            int
		level, fame, first, last uint32
	}{
		{2, "single", 9, 10, 95, 6436, 5350, 5356},
		{3, "single", 15, 15, 95, 6436, 291100382, 291100397},
		{6, "hard", 9, 9, 100, 9885, 100000348, 100000369},
		{6, "single", 9, 9, 100, 9885, 100000392, 100000413},
		{6, "apc", 9, 9, 100, 9885, 100000452, 100000473},
		{7, "single", 21, 21, 100, 11604, 400001554, 100000612},
		{7, "apc", 21, 21, 100, 12022, 400001559, 100000612},
		{8, "hard", 16, 16, 110, 21817, 100003153, 100003149},
		{11, "hard", 17, 17, 110, 30135, 100003660, 100003667},
		{12, "normal", 10, 12, 115, 47684, 100004112, 100004102},
		{12, "hard", 10, 12, 115, 47684, 100004112, 100004102},
		{12, "single", 7, 9, 115, 47684, 100004114, 100004102},
		{12, "match", 10, 12, 115, 47684, 100004112, 100004102},
		{14, "hard", 5, 5, 115, 60153, 100004601, 100004683},
		{14, "single", 8, 8, 115, 60153, 100004613, 100004609},
		{14, "match", 8, 8, 115, 60153, 100004613, 100004609},
		{14, "heroes", 2, 2, 115, 60153, 400002242, 400002235},
		{15, "hard", 15, 15, 115, 98455, 100005137, 100005158},
		{15, "match", 7, 7, 115, 98455, 100005126, 100005144},
	} {
		route := routes[m.raid][m.mode]
		if len(route) != m.count || route[0].ID != m.first || route[len(route)-1].ID != m.last {
			t.Errorf("raid %d/%s incorrect route (%d stages)", m.raid, m.mode, len(route))
			continue
		}
		n := 0
		for _, d := range route {
			if d.MinimumLevel != m.level || d.MinimumFame != m.fame || !d.NoFatigue || len(d.Rooms) != 1 || d.Rooms[0].ID == 0 || len(d.Rooms[0].Monsters) == 0 {
				t.Fatalf("raid %d/%s invalid encounter %d (level %d, fame %d)", m.raid, m.mode, d.ID, d.MinimumLevel, d.MinimumFame)
			}
			for _, actor := range d.Rooms[0].Monsters {
				if actor.Template == 0 || sirocoLiveActor[actor.Template] != 0 {
					t.Errorf("raid %d/%s invalid monster %d", m.raid, m.mode, actor.Template)
				}
				n++
			}
		}
		if n != m.actors {
			t.Errorf("raid %d/%s has %d actors, want %d", m.raid, m.mode, n, m.actors)
		}
		if m.raid == 12 {
			final := route[m.count-1].Rooms[0].Monsters[0].Template
			if m.mode == "single" || m.mode == "match" {
				if final != 109017233 || route[m.count-2].Rooms[0].Monsters[0].Template != 109017235 {
					t.Errorf("missing level-zero Eldirh or Nabel in %s", m.mode)
				}
			} else if final != 109017232 {
				t.Errorf("wrong Nabel phase in %s", m.mode)
			}
		}
	}
}
