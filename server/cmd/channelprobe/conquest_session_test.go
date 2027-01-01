package main

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func conquestTestDirectory(t *testing.T) (conquestDirectory, *catalog.WorldCatalog, localRaidChannels) {
	t.Helper()
	cache, dir := os.Getenv("DNF_TEST_CONQUEST_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if cache == "" || dir == "" {
		t.Skip("requires staged CN conquest cache and world")
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	wc, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if err != nil {
		t.Fatal(err)
	}
	table, err := world.LoadChannelTownTable(a, &wc)
	if err != nil {
		t.Fatal(err)
	}
	courses, err := loadConquests(a)
	if err != nil || len(courses) != 8 {
		t.Fatal(len(courses), err)
	}
	base := localRaidSeed(t)
	cfg, raids, err := withLocalRaids(base, table, &wc, &qc, courses)
	if err != nil {
		t.Fatal(err)
	}
	_, ids, err := cfg.WithDirectoryPortBase(40629)
	if err != nil {
		t.Fatal(err)
	}
	for ch, x := range courses {
		if !raids.enabled(ch) {
			t.Errorf("unavailable conquest %d, room=%v admission=%+v recruit=%v wait=%v", ch, table.Rooms[ch], table.Admissions[ch], x.rule.Recruiting, x.rule.Waiting)
		}
		t.Logf("channel %d/%d unlock=%v, party quest=%d", ch, base.LocalChannelRows()[ch], table.Admissions[ch].UnlockQuest != nil, x.rule.RequiredQuest)
	}
	if len(ids) != 30 {
		t.Fatalf("expected 30 channels, got %d", len(ids))
	}
	return courses, &wc, raids
}

func TestConquestAllCourses(t *testing.T) {
	courses, wc, channels := conquestTestDirectory(t)
	for _, x := range courses {
		// Exercise all pairs of Temple phase mazes, and every selectable
		// Trial option against every boss rotation. Force only the draw,
		// all selection, transport and settlement checks remain active.
		combinations := 1
		for _, stage := range x.rule.Stages {
			combinations *= len(stage.Mazes)
		}
		if x.rule.Content == 37 {
			combinations = len(x.rule.Rotations) * len(x.rule.TrialOptions)
		}
		for variant := 0; variant < max(2, combinations, len(x.rule.Rotations)); variant++ {
			t.Run(fmt.Sprintf("%d_%d", x.rule.Content, variant), func(t *testing.T) {
				course := *x
				if course.rule.Content == 32 {
					course.nightmareNative = true
				}
				r := &course.rule
				r.Stages = slices.Clone(r.Stages)
				draw := variant
				for i, stage := range r.Stages {
					n := draw % len(stage.Mazes)
					draw /= len(stage.Mazes)
					r.Stages[i].Mazes = stage.Mazes[n : n+1]
				}
				var trial catalog.ConquestTrial
				if r.Content == 37 {
					pattern := variant % len(r.Rotations)
					trial = r.TrialOptions[variant/len(r.Rotations)]
					r.Rotations = r.Rotations[pattern : pattern+1]
					if trial.Special {
						r.TrialOptions = slices.DeleteFunc(slices.Clone(r.TrialOptions), func(v catalog.ConquestTrial) bool { return v.Special && v.Index != trial.Index })
					}
				}
				now := time.Date(2026, 12, 29, 6, 0, 0, 0, time.UTC)
				if r.Content == 31 || r.Content == 35 {
					now = now.AddDate(0, 0, variant*7)
				}
				if r.Content == 32 {
					now = now.AddDate(0, variant, 0)
				}
				store, role := soloStore(t)
				town := &world.Session{Store: store, Role: role, Transient: true, Catalog: wc, Position: characters.Position{Town: r.Recruiting.Town, Area: r.Recruiting.Area, X: r.Recruiting.X, Y: r.Recruiting.Y}}
				if variant == 0 {
					ctx := t.Context()
					if err := store.OpenWorld(ctx); err != nil {
						t.Fatal(err)
					}
					if err := store.MarkTutorialComplete(ctx, role.ID, wc.Source.Checksum); err != nil {
						t.Fatal(err)
					}
					if _, _, err := store.AddExperience(ctx, role.ID, "conquest-max", 500, func(uint64) byte { return 115 }); err != nil {
						t.Fatal(err)
					}
					roster, err := store.List(ctx)
					if err != nil || len(roster) != 1 {
						t.Fatal("roster", err)
					}
					typ := uint32(r.Channel)
					if typ == 116 {
						if q, required := channels.table.UnlockQuest(typ); required {
							t.Fatalf("library still requires unrelated quest %d", q)
						}
					}
					pos, err := channels.landing(ctx, store, roster[0], true, typ)
					if err != nil || pos.Town != r.Recruiting.Town || pos.Area != 0 {
						t.Fatal("landing", pos, err)
					}
					town.Position = pos
					b := make([]byte, 32)
					binary.LittleEndian.PutUint32(b, pos.Town)
					binary.LittleEndian.PutUint32(b[4:], r.Recruiting.Area)
					binary.LittleEndian.PutUint16(b[8:], r.Recruiting.X)
					binary.LittleEndian.PutUint16(b[10:], r.Recruiting.Y)
					b[12] = 5
					binary.LittleEndian.PutUint32(b[13:], pos.Town)
					if _, e := town.Handle(36, b); e != nil || town.Position.Area != r.Recruiting.Area {
						t.Fatal("recruitment portal", r.Recruiting, e)
					}
				}
				client := conquestClient{course: &course, role: &role, town: town, key: gamewire.RaidKey(uint16(role.ID), 2, 55)}
				var s conquestSession
				if !channels.allowTown(uint32(r.Channel), town.Position.Town) || channels.allowTown(22, town.Position.Town) {
					t.Fatal("wrong town boundary")
				}
				if r.Recruiting.Area != r.Waiting.Area && course.areaAllowed(&s, r.Waiting.Area) {
					t.Fatal("waiting area available before creation")
				}
				req := make([]byte, 48)
				req[2] = 3
				copy(req[6:], "214")
				req[9] = 1
				req[18] = map[uint16]byte{24: 27, 25: 31, 26: 30, 31: 35, 32: 36, 35: 41, 36: 42, 37: 43}[r.Content]
				if variant%2 == 1 {
					req[14] = 7
				}
				if r.RequiredQuest != 0 {
					if _, err := s.handle(now, client, 12, req); err == nil {
						t.Fatal("missing prerequisite ignored")
					}
					if err := store.AcceptQuest(t.Context(), role.ID, uint16(r.RequiredQuest), wc.Source.Checksum, 0); err != nil {
						t.Fatal(err)
					}
					if _, err := store.FinishQuest(t.Context(), role.ID, uint16(r.RequiredQuest), wc.Source.Checksum, catalog.QuestReward{}, func(uint64) byte { return 115 }); err != nil {
						t.Fatal(err)
					}
				}
				send := func(id uint16, b []byte) []gamewire.RaidPacket {
					t.Helper()
					out, e := s.handle(now, client, id, b)
					if e != nil {
						t.Fatalf("C%d stage %d: %v", id, s.stage, e)
					}
					return out
				}
				if s.handles(2285, nil) || s.handles(2423, nil) {
					t.Fatal("login or exit request intercepted")
				}
				if p := send(12, req); len(p) < 2 || town.Position.Area != r.Waiting.Area {
					t.Fatal("party")
				}
				if _, err := s.handle(now, client, 2285, make([]byte, 8)); err == nil {
					t.Fatal("wrong start")
				}
				start := binary.LittleEndian.AppendUint64(nil, uint64(r.Content))
				send(2285, start)
				send(2285, start)
				if s.paid || s.timer().IsZero() {
					t.Fatal("charged during preparation")
				}
				now = s.timer()
				if _, err := s.onTime(now, client); err != nil {
					t.Fatal("countdown", err)
				}
				if !s.paid || s.scene == nil || role.FatigueUsed != r.Fatigue {
					t.Fatal("entry", s.paid, role.FatigueUsed, r.Fatigue)
				}
				if _, err := s.handle(now, client, 1646, nil); err == nil {
					t.Fatal("settlement before boss death")
				}
				load := func() {
					t.Helper()
					if _, err := s.scene.Handle(37, make([]byte, 16)); err != nil {
						t.Fatal("room load", err)
					}
					if _, err := s.loaded(now, client); err != nil {
						t.Fatal("room state", err)
					}
				}
				load()
				if variant == 1 {
					var resumes conquestResumes
					key, end := s.run, s.deadline
					resumes.disconnect(now, &s)
					if s.key != 0 || s.scene != nil {
						t.Fatal("old session retained ownership")
					}
					cross := client
					cross.key += 1 << 16
					if out, e := resumes.restore(now, cross, &s); e != nil || len(out) != 0 {
						t.Fatal("wrong channel resumed", e)
					}
					town.Position = characters.Position{Town: r.Recruiting.Town, Area: 0}
					now = now.Add(time.Second)
					if out, e := resumes.restore(now, client, &s); e != nil || len(out) == 0 || s.phase != conquestRetreated {
						t.Fatal("resume", e)
					}
					if out, e := resumes.restore(now, client, &conquestSession{}); e != nil || len(out) > 0 {
						t.Fatal("checkpoint claimed twice", e)
					}
					send(2285, start)
					load()
					if s.run != key || s.deadline != end || role.FatigueUsed != r.Fatigue {
						t.Fatal("resume reset run")
					}
				}
				if variant == 0 {
					key, end := s.run, s.deadline
					send(42, nil)
					if s.scene != nil || s.phase != conquestRetreated {
						t.Fatal("retreat")
					}
					send(2285, start)
					load()
					if s.run != key || s.deadline != end || role.FatigueUsed != r.Fatigue {
						t.Fatal("re-entry consumed another attempt")
					}
					if r.Content == 32 {
						s.view.DiePenalty = r.ActionPointDiePenalty
						now = now.Add(3 * time.Second)
						send(2316, nil)
						if s.view.DiePenalty != 0 || !s.start.Equal(now) || !s.deadline.After(end) {
							t.Fatal("challenge retry did not reset the attempt")
						}
						load()
					}
				}
				for turn := 0; turn < 90 && s.phase == conquestPlaying; turn++ {
					now = now.Add(time.Second)
					if r.Content == 37 && s.trialReady() {
						g, index := byte(0), s.view.NormalTrial
						if trial.Special {
							g, index = 1, s.view.SpecialTrial
						}
						if uint32(index) != trial.Index {
							t.Fatal("wrong trial rolled", index, trial)
						}
						if _, err := s.handle(now, client, 2422, []byte{0, g, 0, 0, 0, 255, 255, 255, 127}); err == nil {
							t.Fatal("unsupported trial accepted")
						}
						send(2422, binary.LittleEndian.AppendUint32([]byte{0, g, 0, 0, 0}, uint32(index)))
						send(2423, nil)
						if _, err := s.handle(now, client, 2423, nil); err == nil {
							t.Fatal("advanced uncleared floor")
						}
						load()
					}
					current := s.scene
					room := current.Room
					xy := [2]byte{room.X, room.Y}
					if r.Content == 26 && s.stage == 0 && xy == current.Dungeon.Boss {
						group := slices.IndexFunc(r.TempleSummons[room.ID], func(g catalog.ConquestSummon) bool {
							return slices.ContainsFunc(g.Monsters, func(m catalog.ConquestSpawn) bool { return m.Template == r.TempleMajor["Camirak"] })
						})
						if group < 0 {
							t.Fatal("no Camirak group", room.ID)
						}
						b := []byte{0}
						for _, n := range []uint32{room.ID, uint32(group), uint32(room.X), uint32(room.Y)} {
							b = binary.LittleEndian.AppendUint32(b, n)
						}
						send(2269, b)
					}
					for _, m := range current.Room.Monsters {
						entity := uint16(4096 + m.Row)
						if current.Dead[entity] {
							continue
						}
						b := make([]byte, 64)
						binary.LittleEndian.PutUint16(b, entity)
						binary.LittleEndian.PutUint16(b[4:], uint16(role.ID))
						if _, err := current.Handle(39, b); err != nil {
							t.Fatal("C39", err)
						}
						if _, err := s.killed(now, client, entity); err != nil {
							t.Fatal("kill", m.Template, err)
						}
						if s.scene != current || !current.Loaded || s.phase != conquestPlaying {
							break
						}
					}
					if s.phase != conquestPlaying {
						break
					}
					if s.scene != current || !current.Loaded {
						load()
						continue
					}
					if r.Content == 24 && s.stage == 0 && xy == [2]byte{0, 4} {
						t.Fatal("gatekeeper did not warp to transition room")
					}
					if r.Content == 37 {
						continue
					}
					if r.Content == 26 && s.stage == 1 && xy == current.Dungeon.Boss {
						send(2268, nil)
						load()
						continue
					}
					to := conquestNextRoom(t, s.route[s.stage], current.Dungeon, xy)
					b := make([]byte, 128)
					b[0], b[1] = to[0], to[1]
					if _, err := current.Handle(45, b); err != nil {
						t.Fatal("move", room.ID, xy, to, err)
					}
					load()
				}
				if s.phase != conquestCleared || s.scene == nil || !s.scene.RaidRoomCleared || r.Content == 37 && s.view.ClearedFloors != 4 {
					t.Fatalf("no clear: phase %d stage %d", s.phase, s.stage)
				}
				if r.Content == 32 && (s.view.KillScore != 1000000 || s.view.TimePenalty != catalog.NightmareTimePenalty(now.Sub(s.start).Milliseconds(), r.ActionPointTimePenalty)) {
					t.Fatal("challenge score", s.view.KillScore, s.view.TimePenalty)
				}
				mail, e := store.PendingCNMail(t.Context(), role.ID, true)
				if e != nil || r.Content != 32 && len(mail) == 0 || r.Content == 32 && len(mail) != 0 {
					t.Fatal("no mail", e)
				}
				if p := send(1646, nil); len(p) < 3 || p[0].ID != 34 || p[1].ID != 35 {
					t.Fatal("wrong result packets")
				}
				replay := send(1646, nil)
				if r.Content == 32 && len(replay) != 0 {
					t.Fatal("duplicate result reopened card UI")
				}
				if again, e := store.PendingCNMail(t.Context(), role.ID, true); e != nil || len(again) != len(mail) {
					t.Fatal("result replay", e)
				}
				if r.Content == 32 {
					nav := make([]byte, 16)
					nav[0], nav[1] = 2, 2
					if p := send(72, nav); len(p) != 1 || p[0].ID != 72 || p[0].Body[1] != 2 || s.phase != conquestRewarded {
						t.Fatal("state2 confirmation exited")
					}
					if variant == 1 {
						nav[0], nav[1] = 1, 0
						bad := slices.Clone(nav)
						bad[15] = 1
						if _, e := s.handle(now, client, 72, bad); e == nil {
							t.Fatal("invalid F10 tail accepted")
						}
						oldRun := s.run
						now = now.Add(time.Second)
						p := send(72, nav)
						if len(p) == 0 || p[0].ID != 72 || p[0].Body[2] != 0 || s.run == oldRun || s.paid || s.phase != conquestCountdown {
							t.Fatal("F10 did not create fresh unpaid entry")
						}
						if _, e := s.handle(now, client, 72, nav); e == nil {
							t.Fatal("duplicate F10 accepted")
						}
						now = s.timer()
						if _, e := s.onTime(now, client); e != nil || s.scene == nil || !s.paid {
							t.Fatal("F10 fresh entry", e)
						}
						send(42, nil)
						send(13, nil)
					} else {
						send(42, nil)
						raw, e := hex.DecodeString("dd000000010000005802fa0005dd000000010000000000000000000000000000")
						if e != nil {
							t.Fatal(e)
						}
						if p, e := town.Handle(36, raw); e != nil || len(p) != 3 || town.Position.Y != 264 {
							t.Fatal("stage60 F12 confirmation", p, town.Position, e)
						}
						if _, e = town.Handle(36, raw); e == nil {
							t.Fatal("duplicate F12 confirmation")
						}
					}
				} else {
					send(42, nil)
				}
				if s.key != 0 || s.scene != nil || town.Position.Area != r.Recruiting.Area || role.FatigueUsed != r.Fatigue {
					t.Fatal("bad return", town.Position)
				}
				if r.Content != 32 {
					if _, e := s.handle(now, client, 12, req); e == nil {
						t.Fatal("second weekly entry")
					}
				}
			})
		}
	}
}

func conquestNextRoom(t *testing.T, stage catalog.ConquestStage, d catalog.Dungeon, from [2]byte) [2]byte {
	t.Helper()
	queue := [][2]byte{from}
	first := map[[2]byte][2]byte{from: from}
	for len(queue) > 0 {
		pos := queue[0]
		queue = queue[1:]
		for _, room := range d.Rooms {
			to := [2]byte{room.X, room.Y}
			if _, seen := first[to]; seen {
				continue
			}
			if !stage.AllowsMove(d.MazeIndex, pos, to) {
				continue
			}
			first[to] = first[pos]
			if pos == from {
				first[to] = to
			}
			if to == d.Boss {
				return first[to]
			}
			queue = append(queue, to)
		}
	}
	t.Fatalf("no next room from %v to %v in %d", from, d.Boss, d.ID)
	return from
}
