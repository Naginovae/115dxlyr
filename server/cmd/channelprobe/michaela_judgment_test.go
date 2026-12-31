package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
)

func judgmentHome() catalog.Dungeon {
	return catalog.Dungeon{ID: 100005122, MinimumFame: 98455, MinimumLevel: 115, NoFatigue: true, Rooms: []catalog.Room{{ID: 100016969}}}
}

func TestMichaelaJudgmentCatalog(t *testing.T) {
	home := judgmentHome()
	if got, err := loadJudgmentCatalog(filepath.Join(t.TempDir(), "absent.db"), home); err != nil || got != nil {
		t.Fatal("missing optional data should leave other modes intact", err)
	}
	file := os.Getenv("DNF_TEST_JUDGMENT_CACHE")
	if file == "" {
		t.Skip("set DNF_TEST_JUDGMENT_CACHE for the 56.5.15 raid catalog")
	}
	j, err := loadJudgmentCatalog(file, home)
	if err != nil || j == nil || j.MaxParties != 3 || len(j.Dungeons) != 22 || len(j.BossHP) != 18 {
		t.Fatal("judgment catalog not loaded", err)
	}
	home.Rooms[0].ID++
	if got, err := loadJudgmentCatalog(file, home); err == nil || got != nil {
		t.Fatal("mixed incompatible lobbies")
	}
}

func TestMichaelaJudgmentRecruitment(t *testing.T) {
	now := time.Unix(1800000000, 0)
	r := characters.Role{ID: 2, Name: "214", Profession: 11, Level: 115, Fame: 157332}
	c := channel.Config{Type: 121, ServerID: 2, ChannelID: 80}
	home := judgmentHome()
	j := &catalog.MichaelaJudgment{Channel: 121, Home: home.ID, MinimumFame: 98455, MaxParties: 3, Dungeons: map[uint32]catalog.Dungeon{home.ID: home}}
	town := world.Session{Role: r, Transient: true, Position: characters.Position{Town: 244, Area: 1}}
	routes := map[string][]catalog.Dungeon{"normal": {{ID: 100005126}}, "hard": {{ID: 100005137}}}
	m := raidSession{rule: catalog.RaidRecruitment{Raid: 15, Parties: 3, HardParties: 1, Hard: []catalog.RaidTicket{{Item: 1, Count: 1}}}, course: routes["normal"], routes: routes}
	// The six options are from the live 2/80 judgment request. The title
	// is synthetic so the test needs neither a capture nor a player database.
	req := make([]byte, 32)
	copy(req, []byte{15, 3, 0, 0, 0, '2', '1', '4', 0, 0, 0, 7, 4, 0})
	binary.LittleEndian.PutUint32(req[14:], 150)
	call := func(id uint16, p []byte) ([]gamewire.RaidPacket, error) {
		return m.handle(now, c, home, r, &town, id, p)
	}
	reject := func() {
		t.Helper()
		if p, e := call(656, req); e == nil || p != nil || m.roster.Key != 0 {
			t.Fatal("unexpected admission")
		}
	}
	reject()
	m.judgment = j
	c.Type, c.ChannelID = 126, 79
	reject()
	c.Type, c.ChannelID = 121, 80
	r.Fame = 98454
	reject()
	r.Fame = 98455
	for range 2 {
		for range 2 {
			p, e := call(656, req)
			if e != nil || len(p) != 2 || p[0].ID != 578 || p[1].ID != 656 || len(p[0].Body) < 52 || p[0].Body[37] != 4 || binary.LittleEndian.Uint32(p[0].Body[47:]) != 150 ||
				!m.roster.Request.MichaelaJudgment() || !bytes.Equal(p[1].Body, gamewire.RaidCreateResponse(gamewire.RaidKey(2, 2, 80))) || m.course != nil {
				t.Fatal("incorrect C656 roster, difficulty or multiplier", e)
			}
		}
		if p, e := call(650, make([]byte, 8)); e != nil || len(p) != 1 || p[0].ID != 585 || !bytes.Equal(p[0].Body, gamewire.RaidEntryCost(2)) {
			t.Fatal("charged another mode's ticket", e)
		}
		for _, party := range []byte{1, 2, 3, 4} {
			body := make([]byte, 16)
			body[4], body[8] = 2, party
			_, e := call(661, body)
			if (e != nil) != (party == 4) || m.roster.Party != min(party, 3) {
				t.Fatal("wrong judgment party", party, e)
			}
		}
		for _, id := range []uint16{2089, 658} {
			body := make([]byte, 16)
			body[2] = 1
			p, e := call(id, body)
			if e == nil || p != nil || !m.readyAt.IsZero() || m.roster.State != 0 || m.roster.Key == 0 {
				t.Fatal("started with no board or payment rules", e)
			}
		}
		if costs, e := m.checkEntry(&town, 0); e != nil || len(costs) != 0 {
			t.Fatal("unexpected entry cost", e)
		}
		if _, e := m.checkEntry(&town, 1); e == nil {
			t.Fatal("allowed a different mode's fatigue cost")
		}
		if p, e := call(657, []byte{2, 0, 0, 0, 0, 0, 0, 0}); e != nil || len(p) != 3 || m.roster.Key != 0 || m.judgment != j || len(m.course) != 1 || m.course[0].ID != 100005126 {
			t.Fatal("stale roster after leave", e)
		}
	}
	req[9], req[12] = 1, 1
	if _, e := call(656, req); e != nil || m.roster.Request.Difficulty() != "hard" || len(m.course) != 1 || m.course[0].ID != 100005137 {
		t.Fatal("broken hard route after leave", e)
	}
}
