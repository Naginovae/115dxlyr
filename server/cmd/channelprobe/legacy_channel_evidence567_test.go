package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLegacyChannelEvidence567(t *testing.T) {
	cache, dir := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if cache == "" || dir == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	wc, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	table, e := world.LoadChannelTownTable(a, &wc)
	if e != nil {
		t.Fatal(e)
	}
	ptr := func(p *int) int {
		if p == nil {
			return -1
		}
		return *p
	}
	for _, typ := range []uint32{63, 73, 92} {
		ad := table.Admissions[typ]
		t.Logf("type %d: room %+v admission level=%d grow=%d quest=%d event=%d", typ, table.Rooms[typ], ptr(ad.MinimumLevel), ptr(ad.MinimumGrowth), ptr(ad.UnlockQuest), ptr(ad.OpenEvent))
	}
	for _, town := range []uint32{81, 85, 185} {
		for _, area := range []uint32{0, 1, 2} {
			row, ok := wc.Areas[catalog.AreaKey(town, area)]
			t.Logf("town %d/%d present %v level %d portals %+v walk %+v", town, area, ok, row.MinimumLevel, row.Portals, row.Walkable)
		}
	}
	for _, target := range []struct {
		path, open, close, id string
		wanted                map[int32]bool
	}{
		{"etc/channeltownlist.cos", "[channel info]", "[/channel info]", "[channel index]", map[int32]bool{63: true, 73: true, 92: true}},
		{"etc/enterablespecialchannel.cos", "[channel]", "[/channel]", "[type]", map[int32]bool{63: true, 73: true, 92: true}},
		{"etc/dungeonetc/antievilinfo.etc", "[specific info]", "[/specific info]", "[dungeon index]", map[int32]bool{100003689: true}},
	} {
		cells, e := a.Tokens(target.path)
		if e != nil {
			t.Log(e)
			continue
		}
		begin := -1
		matched := false
		for i, c := range cells {
			if c.Text == target.open {
				begin = i
				matched = false
			}
			if begin >= 0 && c.Text == target.id && i+1 < len(cells) && target.wanted[cells[i+1].Value] {
				matched = true
			}
			if c.Text == target.close && begin >= 0 {
				if matched {
					t.Logf("%s matched %v", target.path, cells[begin:i+1])
				}
				begin = -1
			}
		}
	}
	detail, e := a.ReadText("etc/cs_channeldetails.cos")
	if e == nil {
		for _, block := range strings.Split(detail, "[Channel Info]") {
			if strings.Contains(block, "[type] 92") || strings.Contains(block, "[type]\t92") || strings.Contains(block, "[type] 63") || strings.Contains(block, "[type]\t63") || strings.Contains(block, "[type] 73") || strings.Contains(block, "[type]\t73") {
				t.Logf("details %q", strings.Split(block, "[/Channel Info]")[0])
			}
		}
	}
	for _, path := range []string{"etc/channeltownlist.cos", "etc/enterablespecialchannel.cos", "etc/cs_channeldetails.cos", "contents/2024/asrahanpre/etc/asrahanpre.cos", "contents/2024/asrahanpre/etc/clientonly.cos", "etc/semiraid/theoculus/theoculus.etc", "etc/semiraid/blackpurgatory/blackpurgatory.etc"} {
		cells, e := a.Tokens(path)
		if e != nil {
			t.Log(path, e)
			continue
		}
		t.Logf("%s tokens %d", path, len(cells))
		for i, c := range cells {
			if c.Type == 3 && (c.Text == "[recruiting area]" || c.Text == "[waiting area]" || c.Text == "[recommand level for client]" || c.Text == "[incount dungeon index]" || c.Text == "[required fame]" || c.Text == "[minimum required fame]" || c.Text == "[character fame]" || c.Text == "[recruiting town]" || c.Text == "[enterance]" || c.Text == "[entry fame]" || c.Text == "[fame]" || c.Text == "[channel fame]") {
				t.Log(c.Text, cells[i:min(i+12, len(cells))])
			}
		}
	}

	lobby, e := world.InstallAsrahanPreLobby567(a, &wc, table)
	if e != nil {
		t.Fatal(e)
	}
	if lobby.Fame != 26633 || lobby.Recruiting.Area != 1 || lobby.Waiting.Area != 2 {
		t.Fatalf("bad actual lobby %+v", lobby)
	}
	if _, ok, _ := table.Project(92, 109, 4, true, nil); ok {
		t.Fatal("underlevel admitted")
	}
	if _, ok, _ := table.Project(92, 110, 4, false, nil); ok {
		t.Fatal("unfinished tutorial admitted")
	}
	if room, ok, why := table.Project(92, 110, 4, true, nil); !ok || room != lobby.Recruiting {
		t.Fatalf("actual lobby projection %+v %v %s", room, ok, why)
	}
	t.Logf("verified source actual lobby %+v", lobby)
	base, e := channel.Load("../../configs/channel.json")
	if e != nil {
		t.Fatal(e)
	}
	fixture := os.Getenv("DNF_TEST_DIRECTORY_FIXTURE")
	if fixture != "" {
		base, e = base.WithScriptFixture(fixture)
		if e != nil {
			t.Fatal(e)
		}
		if base.LocalChannelRows()[92] == 0 {
			t.Fatal("actual msg10 missing channel92")
		}
		r := localRaidChannels{table: table, wc: &wc}
		if e = addAsrahanPreObservation567(base, &r, lobby); e != nil {
			t.Fatal(e)
		}
		if !r.enabled(92) || r.asrahanPreFame567 != 26633 || !r.allowTown(92, 185) || r.allowTown(22, 185) {
			t.Fatal("wrong observation channel boundary")
		}
	}
	for _, op := range []uint16{12, 15, 16, 2145, 2146, 2147, 2285} {
		if !asrahanPreObservationBlocks567(op) {
			t.Fatalf("unsafe fallthrough %d", op)
		}
	}
	if asrahanPreObservationBlocks567(36) {
		t.Fatal("normal town movement incorrectly blocked")
	}

}
