package main

import (
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func TestMichaelaJudgmentRun(t *testing.T) {
	path := os.Getenv("DNF_TEST_JUDGMENT_CACHE")
	if path == "" {
		t.Skip("requires the CN judgment board")
	}
	home := judgmentHome()
	j, err := loadJudgmentCatalog(path, home)
	if err != nil || j == nil {
		t.Fatal("missing judgment catalog", err)
	}
	for _, test := range []string{"final_boss", "show_timeout", "raid_timeout", "camp_and_retry", "timer_replacement", "mail_retry", "save_copy"} {
		t.Run(test, func(t *testing.T) {
			ctx := t.Context()
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			raw := func(s string) []byte { v, e := hex.DecodeString(s); check(e); return v }
			file := filepath.Join(t.TempDir(), "test.db")
			if test == "save_copy" {
				source := os.Getenv("DNF_TEST_JUDGMENT_SAVE")
				if source == "" {
					t.Skip("optional local save backup")
				}
				data, e := os.ReadFile(source)
				check(e)
				check(os.WriteFile(file, data, 0600))
			}
			db, e := characters.Open(file, characters.Policy{InitialFatigue: 156})
			check(e)
			defer db.Close()
			check(db.OpenGameplay(ctx))
			check(db.OpenMail(ctx))
			var role characters.Role
			if test == "save_copy" {
				roles, e := db.List(ctx)
				check(e)
				for _, r := range roles {
					if r.ID == 2 && r.Name == "214" {
						role = r
					}
				}
			} else {
				_, e = db.Create(ctx, "Earlier", 0, make([]byte, 10))
				check(e)
				role, e = db.Create(ctx, "214", 11, make([]byte, 10))
				check(e)
				role.Level, role.Growth, role.Awakening = 115, 1, 3
			}
			if role.ID != 2 || role.Level != 115 {
				t.Fatal("missing 115 test character")
			}
			role.Fame = 157332
			initialFatigue := role.FatigueUsed
			c := channel.Config{Type: 121, ServerID: 2, ChannelID: 80}
			town := &world.Session{Transient: true, Role: role, Store: db, Position: characters.Position{Town: 244, Area: 1, X: 457, Y: 297}}
			now := time.Date(2026, 12, 29, 18, 57, 27, 0, time.FixedZone("CN", 8*3600))
			receipts := func() int { t.Helper(); n, e := db.SoloRewardCount(ctx, 2, 15, soloWeek(now, 15)); check(e); return n }
			baseCount := receipts()
			mail := func() []characters.CNMail { t.Helper(); v, e := db.PendingCNMail(ctx, 2, true); check(e); return v }
			baseMail := len(mail())
			m := raidSession{rule: catalog.RaidRecruitment{Raid: 15, Parties: 3, HardParties: 3, Hard: []catalog.RaidTicket{{Item: 123, Count: 10}}}, judgment: j}
			var run soloRun
			call := func(id uint16, p []byte) ([]gamewire.RaidPacket, error) {
				_, out, err := m.handleSolo(now, c, home, role, town, id, p, &run)
				return out, err
			}
			has := func(p []gamewire.RaidPacket, kind byte, id uint16) bool {
				for _, row := range p {
					if row.ID == id && row.Kind == kind {
						return true
					}
				}
				return false
			}
			create := raw("0f03000000323134000000070400000000000000000000000000000000000000")
			start := raw("a0000100000001000000000000000000")
			repeat := raw("80000100000001000000000000000000")
			_, e = call(656, create)
			check(e)
			if _, e = call(2089, start); e == nil || m.battle != nil {
				t.Fatal("started outside waiting area")
			}
			town.Position.Area = 2
			_, e = m.syncLobby(c, role.ID, town)
			check(e)
			out, e := call(2089, start)
			check(e)
			if m.battle == nil || !has(out, 1, 2089) || !has(out, 0, 581) || m.roster.Party != 1 {
				t.Fatal("countdown missing")
			}
			first := m.battle.board
			_, e = call(2089, repeat)
			check(e)
			if first != m.battle.board {
				t.Fatal("repeated start changed layout")
			}
			if _, _, e := m.enterSolo(now, home, town, &role, &run); e == nil {
				t.Fatal("early admission")
			}
			now = m.readyAt
			scene, out, e := m.enterSolo(now, home, town, &role, &run)
			check(e)
			if scene == nil || scene.Dungeon.ID != j.Home || m.roster.State != 2 || len(m.course) != 0 || !has(out, 0, 572) || !has(out, 0, 2945) || run.key == "" {
				t.Fatal("judgment world not installed")
			}
			load := func() {
				t.Helper()
				if scene == nil {
					t.Fatal("no active scene")
				}
				scene.Store = db
				_, e := scene.Handle(37, make([]byte, 16))
				check(e)
				m.judgmentLoaded(now, &run, scene)
			}
			load()
			key := run.key
			travel := func(loc uint32) (*tutorial.Session, []gamewire.RaidPacket, error) {
				p := make([]byte, 8)
				p[0] = 0x90
				binary.LittleEndian.PutUint32(p[1:], loc)
				return m.judgmentTravel(now, &run, town, scene, 2367, p)
			}
			enter := func(loc uint32) {
				t.Helper()
				var pack []gamewire.RaidPacket
				scene, pack, e = travel(loc)
				check(e)
				if !has(pack, 1, 2367) || !has(pack, 0, 29) {
					t.Fatal("failed to install", loc)
				}
				load()
			}
			tick := func() []gamewire.RaidPacket {
				t.Helper()
				next, pack, e := m.tickJudgment(now, &run, town, scene)
				check(e)
				if next != nil || scene != nil && !scene.Active {
					scene = next
				}
				return pack
			}
			kill := func() {
				t.Helper()
				found := false
				for _, a := range scene.Room.Monsters {
					if a.Rank != 3 {
						continue
					}
					report := make([]byte, 64)
					binary.LittleEndian.PutUint32(report, 4096+a.Row)
					binary.LittleEndian.PutUint16(report[4:], 2)
					for i := 0; i < 2; i++ {
						_, e := scene.Handle(39, report)
						check(e)
					}
					found = true
				}
				if !found || !m.judgmentBossCleared(scene) {
					t.Fatal("missing authored boss", scene.Dungeon.ID)
				}
				now = now.Add(2 * time.Second)
			}
			if _, _, e = travel(100); e == nil {
				t.Fatal("entered locked inner dungeon")
			}
			if _, _, e = travel(300); e == nil {
				t.Fatal("skipped to final phase")
			}
			if test == "raid_timeout" {
				now = now.Add(gamewire.MichaelaJudgmentDuration)
				if has(tick(), 0, 588) || m.roster.Key != 0 || run.key != "" || receipts() != baseCount {
					t.Fatal("timeout paid a victory")
				}
				return
			}
			if test == "camp_and_retry" {
				var free uint32
				for _, n := range first.Nodes {
					if !n.Locked && n.Location > 2 && j.RetrySeconds[n.Dungeon] == 0 {
						free = n.Location
						break
					}
				}
				if free == 0 {
					t.Fatal("no free retry node")
				}
				enter(free)
				_, e = scene.HandleLife(40, 84, raw("d0021301000000000000000000000000"))
				check(e)
				if !m.judgmentLife(now, &run, scene) {
					t.Fatal("death not armed")
				}
				now = run.nextAt
				pack := tick()
				if scene != nil || !m.atCamp || !has(pack, 0, 32) || has(pack, 1, 72) || m.battle.board != first {
					t.Fatal("wipe lost progress")
				}
				scene, _, e = m.judgmentTravel(now, &run, town, nil, 2089, repeat)
				check(e)
				load()
				enter(free)
				kill()
				tick()
				load()
				if _, _, e = travel(free); e == nil {
					t.Fatal("reentered a cleared target")
				}
				enter(2)
				scene, out, e = m.judgmentTravel(now, &run, town, scene, 72, raw("01020100000000000000000000000000"))
				check(e)
				if scene != nil || !m.atCamp || !has(out, 1, 72) || run.key != key || receipts() != baseCount {
					t.Fatal("manual retreat")
				}
				if _, _, e = travel(2); e == nil {
					t.Fatal("ignored shared cooldown")
				}
				now = now.Add(200 * time.Second)
				tick()
				if _, _, e = travel(2); e == nil {
					t.Fatal("bypassed cooldown after boss substitution")
				}
				now = now.Add(161 * time.Second)
				if _, _, e = travel(free); e == nil {
					t.Fatal("revived a cleared target")
				}
			}
			if test == "timer_replacement" {
				now = now.Add(195 * time.Second)
				tick()
			}
			enter(2)
			want := uint32(100005144)
			if test == "timer_replacement" || test == "camp_and_retry" {
				want = 100005156
			}
			if scene.Dungeon.ID != want || len(scene.Dungeon.Rooms) < 2 {
				t.Fatal("wrong first boss", scene.Dungeon.ID)
			}
			kill()
			out = tick()
			load()
			if m.battle.board.Phase != 2 || m.location != 0 || scene.Dungeon.ID != j.Home || !has(out, 0, 2945) || has(out, 1, 2367) {
				t.Fatal("missing phase change", m.battle.board.Phase)
			}
			enter(2)
			if scene.Dungeon.ID != 100005157 {
				t.Fatal("wrong truth piercer")
			}
			kill()
			out = tick()
			if scene == nil || scene.Dungeon.ID != 100005158 || m.location != 300 || !has(out, 0, 29) || m.battle.board.Phase != 3 || receipts() != baseCount {
				t.Fatal("missing last show")
			}
			load()
			if test == "show_timeout" {
				now = now.Add(13 * time.Second)
				load()
				tick()
				if m.battle == nil || receipts() != baseCount {
					t.Fatal("settled before end of show")
				}
				now = now.Add(time.Second)
			} else {
				kill()
			}
			if test == "mail_retry" {
				closed, err := characters.Open(filepath.Join(t.TempDir(), "closed.db"), characters.Policy{InitialFatigue: 156})
				check(err)
				check(closed.Close())
				town.Store = closed
				if _, pack, err := m.tickJudgment(now, &run, town, scene); err == nil || len(pack) != 0 || len(run.result) == 0 || !scene.Active || m.battle == nil || receipts() != 0 {
					t.Fatal("mail failure lost the roll or closed a pending raid")
				}
				town.Store = db
				now = now.Add(5 * time.Second)
			}
			before := run
			out = tick()
			if scene != nil || m.battle != nil || run.key != "" || m.roster.Key != 0 || !has(out, 0, 588) || !has(out, 0, 2952) || role.FatigueUsed != initialFatigue {
				t.Fatal("missing victory")
			}
			if receipts() != 1 {
				t.Fatal("no receipt")
			}
			delivered := mail()
			if baseCount == 0 && len(delivered) <= baseMail {
				t.Fatal("missing reward mail")
			}
			if _, e = before.settleRoll(now, town, 15, 1, j.RollRewards); e != nil || len(mail()) != len(delivered) {
				t.Fatal("duplicate reward", e)
			}
			before.key += "-another"
			before.result = nil
			if paid, e := before.settleRoll(now, town, 15, 1, j.RollRewards); e != nil || paid || receipts() != 1 || len(mail()) != len(delivered) {
				t.Fatal("weekly limit", e)
			}
			if test != "save_copy" {
				for _, v := range delivered {
					check(db.ClaimCNMail(ctx, 2, []uint64{v.ID}, true))
				}
			}
			t.Logf("victory: %d new mail, fatigue %d -> %d, no duplicate", len(delivered)-baseMail, initialFatigue, role.FatigueUsed)
		})
	}
}
