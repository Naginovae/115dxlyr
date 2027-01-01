package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWorldBossActualChannelAndSession(t *testing.T) {
	cache, dir := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if cache == "" || dir == "" {
		t.Skip("requires exact 56.7.15 local resource cache")
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	rule, wb, err := catalog.ImportWorldBossRoute(a)
	if err != nil {
		t.Fatal(err)
	}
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
	course := &conquestCourse{rule: rule, worldBoss: wb}
	courses := conquestDirectory{113: course}
	base := localRaidSeed(t)
	_, channels, err := withLocalRaids(base, table, &wc, &qc, courses)
	if err != nil {
		t.Fatal(err)
	}
	if !channels.enabled(113) {
		t.Fatalf("real channel 113 unavailable row=%d room=%+v admission=%+v", base.LocalChannelRows()[113], table.Rooms[113], table.Admissions[113])
	}
	for _, mode := range []string{"normal", "challenge", "practice", "no-score", "timeout", "revive", "wipe", "practice-revive", "wipe-score", "retreat-score", "practice-wipe", "wipe-stage61", "wipe-stage64", "wipe-stage65", "retreat-stage65", "retreat-stage65-second", "cross-midnight-stage63", "rotation3"} {
		t.Run(mode, func(t *testing.T) {
			ctx := t.Context()
			store, role := soloStore(t)
			if err := store.OpenWorld(ctx); err != nil {
				t.Fatal(err)
			}
			if err := store.MarkTutorialComplete(ctx, role.ID, wc.Source.Checksum); err != nil {
				t.Fatal(err)
			}
			if _, _, err := store.AddExperience(ctx, role.ID, "worldboss-max", 500, func(uint64) byte { return 115 }); err != nil {
				t.Fatal(err)
			}
			roles, err := store.List(ctx)
			if err != nil || len(roles) != 1 {
				t.Fatal(roles, err)
			}
			role = roles[0]
			role.Fame = 44929
			pos, err := channels.landing(ctx, store, role, true, 113)
			if err != nil || pos.Town != 230 {
				t.Fatal(pos, err)
			}
			town := &world.Session{Store: store, Role: role, Transient: true, Catalog: &wc, Position: characters.Position{Town: 230, Area: rule.Recruiting.Area, X: rule.Recruiting.X, Y: rule.Recruiting.Y}}
			client := conquestClient{course: course, role: &role, town: town, key: gamewire.RaidKey(uint16(role.ID), 2, 55), connection: "actual-fixture"}
			now := time.Date(2026, 12, 31, 5, 0, 0, 0, time.UTC)
			if mode == "cross-midnight-stage63" {
				now = time.Date(2026, 12, 31, 16, 1, 6, 0, time.UTC)
			}
			if mode == "wipe-stage64" || mode == "wipe-stage65" {
				now = time.Date(2026, 12, 31, 16, 22, 46, 0, time.UTC)
			}
			if mode == "wipe-stage65" {
				now = time.Date(2026, 12, 31, 16, 38, 40, 0, time.UTC)
			}
			if mode == "retreat-stage65" || mode == "retreat-stage65-second" {
				now = time.Date(2026, 12, 31, 16, 49, 50, 0, time.UTC)
			}
			if mode == "rotation3" {
				for wb.ActiveRotation(now).Rotation != 3 {
					now = now.Add(24 * time.Hour)
				}
			}
			rot := wb.ActiveRotation(now)
			var s conquestSession
			var priorGauge []byte
			if mode == "cross-midnight-stage63" {
				old := now.Add(-2 * time.Minute)
				prev := wb.ActiveRotation(old)
				if prev.Rotation != 1 || rot.Rotation != 2 || rot.Normal != 100000751 {
					t.Fatal("stage63 rotation fixture changed")
				}
				priorDamage := uint64(0x6d00936f09a2)
				if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE63_CAPTURE"); cap != "" {
					var err error
					priorGauge, err = os.ReadFile(filepath.Join(cap, "game-1798732753900080900-send-000087-kind-0-id-2763.bin"))
					if err != nil || len(priorGauge) != 24 || binary.LittleEndian.Uint32(priorGauge) != 1 || binary.LittleEndian.Uint64(priorGauge[4:]) != priorDamage {
						t.Fatal("stage63 captured old gauge", err, priorGauge)
					}
				}
				run, e := store.BeginWorldBoss(ctx, wb, "stage63-prior", prev.Normal, []characters.WorldBossAdmissionMember{{Role: role.ID, Connection: client.connection, Fame: role.Fame}}, old.Add(-time.Minute))
				if e != nil {
					t.Fatal(e)
				}
				if _, e = store.ObserveWorldBossDamage(ctx, run.ID, role.ID, client.connection, prev.Normal, prev.ClearMap, priorDamage, 0, old); e != nil {
					t.Fatal(e)
				}
				if _, e = store.EndWorldBossContribution(ctx, wb, run.ID, role.ID, client.connection, prev.ClearMap, old); e != nil {
					t.Fatal(e)
				}
				before, e := s.worldBossView(old, client, true)
				if e != nil || !bytes.Equal(before[1].Body, gamewire.WorldBossGauge(1, priorDamage, 1, 0)) {
					t.Fatal("old login gauge", before, e)
				}
				fresh, e := s.worldBossView(now, client, true)
				if e != nil || !bytes.Equal(fresh[1].Body, gamewire.WorldBossGauge(2, 0, 2, 0)) {
					t.Fatal("fresh login gauge", fresh, e)
				}
			}
			req := make([]byte, 48)
			req[2] = 3
			copy(req[6:], "214")
			req[9] = 1
			req[18] = 39
			dungeon := rot.Normal
			if mode == "challenge" {
				dungeon = rot.Challenge
			} else if mode == "practice" || mode == "practice-revive" || mode == "practice-wipe" {
				dungeon = rot.PracticeNormal
			}
			binary.LittleEndian.PutUint32(req[33:], dungeon)
			startReq := binary.LittleEndian.AppendUint64(nil, 33)
			if mode == "cross-midnight-stage63" {
				// Actual stage63 C12 Selection=0 instructs server to use active rotation.
				binary.LittleEndian.PutUint32(req[33:], 0)
				if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE63_CAPTURE"); cap != "" {
					var e error
					req, e = os.ReadFile(filepath.Join(cap, "game-1798732753900080900-request-83-id-12.bin.decrypted"))
					if e != nil {
						t.Fatal(e)
					}
					startReq, e = os.ReadFile(filepath.Join(cap, "game-1798732753900080900-request-92-id-2285.bin.decrypted"))
					if e != nil {
						t.Fatal(e)
					}
				}
			}
			createReqBeforeBattle := append([]byte(nil), req...)
			created, e := s.handle(now, client, 12, req)
			if e != nil {
				t.Fatal("create", e)
			}
			if len(created) < 3 || created[0].ID != 11 || created[0].Body[26] != 100 || binary.LittleEndian.Uint16(created[0].Body[1:]) != uint16(role.ID) || created[1].ID != 9 || created[2].ID != 12 {
				t.Fatal("native town HUD endpoint must precede actual roster", created)
			}
			assertWorldBossEntryGauge567(t, created, uint32(rot.Rotation), uint32(s.worldBossMode), false)
			if started, e := s.handle(now, client, 2285, startReq); e != nil {
				t.Fatal("start", e)
			} else {
				assertWorldBossEntryGauge567(t, started, uint32(rot.Rotation), uint32(s.worldBossMode), true)
			}
			now = s.timer()
			if entered, e := s.onTime(now, client); e != nil {
				t.Fatal("entry", e)
			} else {
				assertWorldBossEntryGauge567(t, entered, uint32(rot.Rotation), uint32(s.worldBossMode), true)
				assertWorldBossNativeEntry567(t, entered, dungeon)
			}
			if s.scene == nil || s.scene.Dungeon.ID != dungeon || role.FatigueUsed != 0 {
				t.Fatal("wrong actual route or cost")
			}
			if _, err = s.scene.Handle(37, make([]byte, 16)); err != nil {
				t.Fatal(err)
			}
			if _, err = s.loaded(now, client); err != nil {
				t.Fatal(err)
			}
			// Native warp to the exact source boss room, only when authored route allows.
			if !s.allowMove(s.scene.Dungeon.Start, s.scene.Dungeon.Boss, false) {
				t.Fatal("missing actual authored warp")
			}
			if _, err = s.scene.WarpRaidRoom(s.scene.Dungeon.Boss); err != nil {
				t.Fatal(err)
			}
			if _, err = s.scene.Handle(37, make([]byte, 16)); err != nil {
				t.Fatal(err)
			}
			if ps, e := s.loaded(now, client); e != nil {
				t.Fatal(e)
			} else if len(ps) < 2 || ps[len(ps)-2].ID != 2764 || ps[len(ps)-1].ID != 2763 || !bytes.Equal(ps[len(ps)-1].Body, gamewire.WorldBossGauge(uint32(rot.Rotation), 0, uint32(rot.Rotation), 0)) {
				t.Fatal("native boss-loaded gauge must follow battle state", ps)
			}
			now = now.Add(time.Second)
			if mode == "cross-midnight-stage63" || mode == "rotation3" {
				if s.worldBossRun.Rotation != rot.Rotation || s.worldBossRun.Damage != 0 {
					t.Fatal("new run reused old damage", s.worldBossRun)
				}
				return
			}
			if mode == "retreat-stage65" || mode == "retreat-stage65-second" {
				poll := make([]byte, 32)
				binary.LittleEndian.PutUint32(poll[1:], 47)
				binary.LittleEndian.PutUint64(poll[5:], 0x04349e696bb5)
				binary.LittleEndian.PutUint64(poll[13:], 0x0115386e619b)
				late := bytes.Clone(poll)
				binary.LittleEndian.PutUint32(late[1:], 49)
				binary.LittleEndian.PutUint64(late[5:], 0x060e54caf891)
				binary.LittleEndian.PutUint64(late[13:], 0x019440a31763)
				retreat := []byte{}
				if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE65_CAPTURE"); cap != "" {
					load := func(n string) []byte {
						b, e := os.ReadFile(filepath.Join(cap, "game-1798735756496110500-request-"+n+".bin.decrypted"))
						if e != nil {
							t.Fatal(e)
						}
						return b
					}
					poll = load("99-id-2351")
					late = load("104-id-2351")
					retreat = load("103-id-1736")
					if mode == "retreat-stage65-second" {
						poll = load("169-id-2351")
						retreat = load("173-id-1736")
					}
				}
				value, e := gamewire.DecodeWorldBossDamage(poll)
				if e != nil {
					t.Fatal(e)
				}
				want := max(value.Current, value.Total)
				if _, e = s.handle(now, client, 2351, poll); e != nil || s.worldBossRun.Damage != want || s.scene.PlayerDead() {
					t.Fatal("authentic live retreat", s.worldBossRun, e)
				}
				at := now.Add(4 * time.Second)
				ps, e := s.handle(at, client, 1736, retreat)
				if e != nil || s.phase != conquestIdle || s.worldBossExit == nil || s.worldBossExit.retreatUntil.IsZero() {
					t.Fatal("actual F12 retreat", e, s.phase, s.worldBossExit)
				}
				acked := false
				for _, p := range ps {
					if p.Kind == 1 && p.ID == 1736 && len(p.Body) == 1 && p.Body[0] == 1 {
						acked = true
					}
				}
				if !acked {
					t.Fatal("native F12 ACK missing", ps)
				}
				before, e := store.WorldBossView(ctx, wb, role.ID, catalog.WorldBossWeek(now), rot.Rotation, 0)
				if e != nil || before.Best != want {
					t.Fatal(before, e)
				}
				if mode == "retreat-stage65-second" {
					return
				}
				mails, e := store.Mails(ctx, role.ID)
				if e != nil {
					t.Fatal(e)
				}
				for _, v := range []struct {
					off   int
					value uint64
				}{{5, ^uint64(0)}, {5, 1}, {13, 1}, {13, ^uint64(0)}} {
					bad := bytes.Clone(late)
					binary.LittleEndian.PutUint64(bad[v.off:], v.value)
					if _, e = s.handle(at.Add(100*time.Millisecond), client, 2351, bad); e == nil {
						t.Fatal("invalid retreat poll accepted", v)
					}
				}
				bad := bytes.Clone(late)
				bad[0] ^= 1
				if _, e = s.handle(at.Add(100*time.Millisecond), client, 2351, bad); e == nil {
					t.Fatal("wrong native flag accepted")
				}
				bad = bytes.Clone(late)
				bad[31] = 1
				if _, e = s.handle(at.Add(100*time.Millisecond), client, 2351, bad); e == nil {
					t.Fatal("wrong native trailer accepted")
				}
				foreign := client
				foreign.connection = "other"
				if _, e = s.handle(at.Add(100*time.Millisecond), foreign, 2351, late); e == nil {
					t.Fatal("foreign late poll accepted")
				}
				foreign = client
				other := role
				other.ID++
				foreign.role = &other
				if _, e = s.handle(at.Add(100*time.Millisecond), foreign, 2351, late); e == nil {
					t.Fatal("foreign role accepted")
				}
				if _, e = s.handle(at.Add(500*time.Millisecond), client, 2351, late); e == nil {
					t.Fatal("expired new telemetry accepted")
				}
				for j := 0; j < 2; j++ {
					ps, e = s.handle(at.Add(218*time.Millisecond), client, 2351, late)
					if e != nil || len(ps) != 1 || ps[0].ID != 2763 || !bytes.Equal(ps[0].Body, s.worldBossExit.gauge) {
						t.Fatal("actual frozen late telemetry", ps, e)
					}
				}
				bad = bytes.Clone(late)
				binary.LittleEndian.PutUint64(bad[5:], binary.LittleEndian.Uint64(late[5:])+1)
				if _, e = s.handle(at.Add(250*time.Millisecond), client, 2351, bad); e == nil {
					t.Fatal("new variant after binding accepted")
				}
				after, e := store.WorldBossView(ctx, wb, role.ID, catalog.WorldBossWeek(now), rot.Rotation, 0)
				if e != nil || after != before {
					t.Fatal("late damage altered settlement", before, after, e)
				}
				afterMails, e := store.Mails(ctx, role.ID)
				if e != nil || len(afterMails) != len(mails) {
					t.Fatal("replay changed rewards", e)
				}
				if _, e = s.handle(at.Add(2*time.Second), client, 12, createReqBeforeBattle); e != nil || s.worldBossExit != nil {
					t.Fatal("new party failed to clear prior run", e)
				}
				if _, e = s.handle(at.Add(3*time.Second), client, 2351, late); e == nil {
					t.Fatal("stale poll leaked to new party")
				}
				return
			}
			if mode == "wipe-stage64" || mode == "wipe-stage65" {
				// Stage64 native failure projection sends delayed C2351 then C2350.
				// Score differs from server-observed damage, so must remain notification only.
				poll := make([]byte, 32)
				binary.LittleEndian.PutUint32(poll[1:], 47)
				binary.LittleEndian.PutUint64(poll[5:], 0x04349e696bb5)
				binary.LittleEndian.PutUint64(poll[13:], 0x0327f73ede)
				death := make([]byte, 16)
				copy(death, []byte{0x71, 0x05, 0x23, 0x01})
				late := bytes.Clone(poll)
				score := make([]byte, 64)
				binary.LittleEndian.PutUint64(score, 0x0d82028f0ef4)
				binary.LittleEndian.PutUint64(score[8:], ^uint64(5))
				binary.LittleEndian.PutUint64(score[32:], 0x03812ead2f16)
				binary.LittleEndian.PutUint64(score[40:], 10)
				if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE64_CAPTURE"); cap != "" {
					load := func(n string) []byte {
						b, e := os.ReadFile(filepath.Join(cap, "game-1798734150413130300-request-"+n+".bin.decrypted"))
						if e != nil {
							t.Fatal(e)
						}
						return b
					}
					poll = load("105-id-2351")
					death = load("107-id-40")
					late = load("115-id-2351")
					score = load("116-id-2350")
				}
				wantDamage := uint64(0x04349e696bb5)
				if mode == "wipe-stage65" {
					wantDamage = 0x0a76f9037dcb
					binary.LittleEndian.PutUint32(poll[1:], 52)
					binary.LittleEndian.PutUint64(poll[5:], wantDamage)
					binary.LittleEndian.PutUint64(poll[13:], 0x062501c03156)
					late = bytes.Clone(poll)
					binary.LittleEndian.PutUint64(late[13:], 0x085f4f883156)
					binary.LittleEndian.PutUint64(score, 0x26f3042a9586)
					if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE65_CAPTURE"); cap != "" {
						load := func(n string) []byte {
							b, e := os.ReadFile(filepath.Join(cap, "game-1798735118004195600-request-"+n+".bin.decrypted"))
							if e != nil {
								t.Fatal(e)
							}
							return b
						}
						poll = load("128-id-2351")
						death = load("126-id-40")
						late = load("134-id-2351")
						score = load("135-id-2350")
					}
				}
				if _, e := s.handle(now, client, 2351, poll); e != nil || s.worldBossRun.Damage != wantDamage {
					t.Fatal("actual poll", s.worldBossRun, e)
				}
				if _, e := s.scene.HandleLifeAt(40, 204, death, now); e != nil || !s.scene.PlayerDead() {
					t.Fatal("actual death", e)
				}
				at := now.Add(10 * time.Second)
				if _, e := s.onTime(at, client); e != nil || s.worldBossExit == nil {
					t.Fatal("native exit", e)
				}
				before, e := store.WorldBossView(ctx, wb, role.ID, catalog.WorldBossWeek(now), rot.Rotation, 0)
				if e != nil || before.Best != wantDamage {
					t.Fatal(before, e)
				}
				mails, e := store.Mails(ctx, role.ID)
				if e != nil {
					t.Fatal(e)
				}
				if _, e = s.handle(at.Add(10*time.Millisecond), client, 2350, score); e == nil {
					t.Fatal("score before exact in-flight poll accepted")
				}
				if mode == "wipe-stage65" {
					for _, v := range []struct {
						off   int
						value uint64
					}{{5, wantDamage + 1}, {13, wantDamage + 1}, {13, 1}} {
						bad := bytes.Clone(late)
						binary.LittleEndian.PutUint64(bad[v.off:], v.value)
						if _, e = s.handle(at.Add(12*time.Millisecond), client, 2351, bad); e == nil {
							t.Fatal("invalid terminal telemetry accepted", v)
						}
					}
					bad := bytes.Clone(late)
					bad[1] ^= 1
					if _, e = s.handle(at.Add(12*time.Millisecond), client, 2351, bad); e == nil {
						t.Fatal("changed opaque prefix accepted")
					}
					foreign := client
					foreign.connection = "other"
					if _, e = s.handle(at.Add(12*time.Millisecond), foreign, 2351, late); e == nil {
						t.Fatal("foreign terminal poll accepted")
					}
					foreign = client
					other := role
					other.ID++
					foreign.role = &other
					if _, e = s.handle(at.Add(12*time.Millisecond), foreign, 2351, late); e == nil {
						t.Fatal("other role poll accepted")
					}
				}
				if ps, e := s.handle(at.Add(18*time.Millisecond), client, 2351, late); e != nil || len(ps) != 1 || ps[0].ID != 2763 {
					t.Fatal(ps, e)
				}
				foreign := client
				foreign.connection = "other"
				if _, e = s.handle(at.Add(20*time.Millisecond), foreign, 2350, score); e == nil {
					t.Fatal("foreign score accepted")
				}
				for i := 0; i < 2; i++ {
					if ps, e := s.handle(at.Add(23*time.Millisecond), client, 2350, score); e != nil || len(ps) != 0 {
						t.Fatal("terminal notification must not spawn result", ps, e)
					}
				}
				bad := bytes.Clone(score)
				bad[0] ^= 1
				if _, e = s.handle(at.Add(time.Second), client, 2350, bad); e == nil {
					t.Fatal("changed replay accepted")
				}
				if _, e = s.handle(at.Add(5*time.Second), client, 2350, score); e == nil {
					t.Fatal("stale replay accepted")
				}
				after, e := store.WorldBossView(ctx, wb, role.ID, catalog.WorldBossWeek(now), rot.Rotation, 0)
				if e != nil || after != before {
					t.Fatal("replay changed history", before, after, e)
				}
				afterMails, e := store.Mails(ctx, role.ID)
				if e != nil || len(afterMails) != len(mails) {
					t.Fatal("replay changed reward", e)
				}
				if _, e = s.handle(at.Add(2*time.Second), client, 12, createReqBeforeBattle); e != nil || s.worldBossExit != nil {
					t.Fatal("new party must clear receipt", e)
				}
				if _, e = s.handle(at.Add(3*time.Second), client, 2350, score); e == nil {
					t.Fatal("old score leaked to new party")
				}
				return
			}
			if mode == "wipe-stage61" {
				// Stage61 on-the-wire C2351 before/while dead and exactly
				// 434ms after the automatic final exit. There was no C72.
				poll := make([]byte, 32)
				binary.LittleEndian.PutUint64(poll[5:], 0x345575aa)
				death := make([]byte, 16)
				late := append([]byte(nil), poll...)
				deadPoll := append([]byte(nil), poll...)
				if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE61_CAPTURE"); cap != "" {
					load := func(pattern string) []byte {
						paths, e := filepath.Glob(filepath.Join(cap, pattern))
						if e != nil || len(paths) != 1 {
							t.Fatal(paths, e)
						}
						b, e := os.ReadFile(paths[0])
						if e != nil {
							t.Fatal(e)
						}
						return b
					}
					poll = load("*request-73-id-2351.bin.decrypted")
					death = load("*request-77-id-40.bin.decrypted")
					deadPoll = load("*request-79-id-2351.bin.decrypted")
					late = load("*request-85-id-2351.bin.decrypted")
				}
				if _, e = s.handle(now, client, 2351, poll); e != nil || s.worldBossRun.Damage != 0x345575aa {
					t.Fatal("live poll", e, s.worldBossRun)
				}
				if _, e = s.scene.HandleLifeAt(40, 204, death, now); e != nil || !s.scene.PlayerDead() || !s.timer().Equal(now.Add(10*time.Second)) {
					t.Fatal("death countdown", e)
				}
				if _, e = s.handle(now.Add(5*time.Second), client, 2351, deadPoll); e != nil {
					t.Fatal("dead poll", e)
				}
				terminal := now.Add(10 * time.Second)
				ps, e := s.onTime(terminal, client)
				if e != nil || s.phase != conquestIdle || s.worldBossExit == nil {
					t.Fatal("wipe/receipt", e, s.phase, s.worldBossExit)
				}
				assertWorldBossWipeProjection567(t, ps, true)
				var gauge []byte
				for _, p := range ps {
					if p.ID == 2763 {
						gauge = p.Body
					}
				}
				if len(gauge) != 24 {
					t.Fatal("missing terminal gauge", ps)
				}
				before, e := store.WorldBossView(ctx, wb, role.ID, catalog.WorldBossWeek(now), rot.Rotation, 0)
				if e != nil || !before.HasRecord || before.Best != 0x345575aa {
					t.Fatal(before, e)
				}
				mails, e := store.Mails(ctx, role.ID)
				if e != nil {
					t.Fatal(e)
				}
				for j := 0; j < 2; j++ {
					p, e := s.handle(terminal.Add(434*time.Millisecond), client, 2351, late)
					if e != nil || len(p) != 1 || p[0].ID != 2763 || !bytes.Equal(p[0].Body, gauge) {
						t.Fatal("frozen replay", p, e)
					}
				}
				fake := append([]byte(nil), late...)
				binary.LittleEndian.PutUint64(fake[5:], ^uint64(0))
				if _, e = s.handle(terminal.Add(time.Second), client, 2351, fake); e == nil {
					t.Fatal("unobserved idle telemetry accepted")
				}
				foreign := client
				foreign.connection = "other"
				if _, e = s.handle(terminal.Add(time.Second), foreign, 2351, late); e == nil {
					t.Fatal("foreign late poll accepted")
				}
				if _, e = s.handle(terminal.Add(5*time.Second), client, 2351, late); e == nil {
					t.Fatal("expired replay accepted")
				}
				if _, e = s.handle(terminal.Add(time.Second), client, 2350, make([]byte, 8)); e == nil {
					t.Fatal("postexit score submit accepted")
				}
				after, e := store.WorldBossView(ctx, wb, role.ID, catalog.WorldBossWeek(now), rot.Rotation, 0)
				if e != nil || after != before {
					t.Fatal("replay changed persisted history", before, after, e)
				}
				afterMail, e := store.Mails(ctx, role.ID)
				if e != nil || len(afterMail) != len(mails) {
					t.Fatal("duplicate reward", mails, afterMail, e)
				}
				if _, e = s.handle(terminal.Add(2*time.Second), client, 12, createReqBeforeBattle); e != nil || s.worldBossExit != nil {
					t.Fatal("new run must invalidate exit replay", e)
				}
				if _, e = s.handle(terminal.Add(3*time.Second), client, 2351, late); e == nil {
					t.Fatal("stale poll leaked to new party")
				}
				return
			}
			scoredEnd := mode == "wipe-score" || mode == "retreat-score" || mode == "practice-wipe"
			if scoredEnd || mode == "revive" || mode == "wipe" || mode == "practice-revive" {
				if rule.CoinLimit != 64 || wb.CoinPenaltySeconds != 20 {
					t.Fatal("incorrect actual worldboss life rules")
				}
				if _, e := store.GrantBagItem(ctx, role.ID, "worldboss-coins", 1, 4, 999, "[etc]"); e != nil {
					t.Fatal(e)
				}
				death := make([]byte, 16)
				if fixtureDir := os.Getenv("DNF_TEST_WORLDBOSS_FIXTURES"); fixtureDir != "" {
					paths, e := filepath.Glob(filepath.Join(fixtureDir, "*request-217-id-40.bin.decrypted"))
					if e != nil || len(paths) != 1 {
						t.Fatal("missing actual stage51 C40", paths, e)
					}
					death, e = os.ReadFile(paths[0])
					if e != nil {
						t.Fatal(e)
					}
				}
				if scoredEnd {
					// Exact stage58 last live 32B C2351 and post-death
					// automatic telemetry. Their small +1 field isn't a map.
					before := make([]byte, 32)
					before[0] = 0
					binary.LittleEndian.PutUint32(before[1:], 58)
					binary.LittleEndian.PutUint64(before[5:], 34357037123261)
					binary.LittleEndian.PutUint64(before[13:], 7066169432450)
					if fixtureDir := os.Getenv("DNF_TEST_WORLDBOSS_STAGE58_CAPTURE"); fixtureDir != "" {
						paths, e := filepath.Glob(filepath.Join(fixtureDir, "*request-292-id-2351.bin.decrypted"))
						if e != nil || len(paths) != 1 {
							t.Fatal(paths, e)
						}
						before, e = os.ReadFile(paths[0])
						if e != nil {
							t.Fatal(e)
						}
					}
					if _, e := s.handle(now, client, 2351, before); e != nil || s.worldBossRun.Damage != 34357037123261 {
						t.Fatal(s.worldBossRun, e)
					}
				}
				deadline := s.deadline
				if _, e := s.scene.HandleLifeAt(40, 204, death, now); e != nil || !s.scene.PlayerDead() || !s.timer().Equal(now.Add(10*time.Second)) {
					t.Fatal("worldboss death must grant 10s", e, s.timer())
				}
				if _, e := s.onTime(now.Add(time.Second), client); e != nil || s.phase != conquestPlaying {
					t.Fatal("premature town return", e)
				}
				req := make([]byte, 8)
				binary.LittleEndian.PutUint16(req, uint16(role.ID))
				if scoredEnd {
					observed := s.worldBossRun.Damage
					post := make([]byte, 32)
					post[0] = 0
					binary.LittleEndian.PutUint32(post[1:], 58)
					binary.LittleEndian.PutUint64(post[5:], observed)
					binary.LittleEndian.PutUint64(post[13:], 7978199334392)
					if fixtureDir := os.Getenv("DNF_TEST_WORLDBOSS_STAGE58_CAPTURE"); fixtureDir != "" {
						paths, e := filepath.Glob(filepath.Join(fixtureDir, "*request-301-id-2351.bin.decrypted"))
						if e != nil || len(paths) != 1 {
							t.Fatal(paths, e)
						}
						post, e = os.ReadFile(paths[0])
						if e != nil {
							t.Fatal(e)
						}
					}
					ps, e := s.handle(now.Add(time.Second), client, 2351, post)
					if e != nil || len(ps) != 1 || ps[0].ID != 2763 || s.worldBossRun.Damage != observed {
						t.Fatal(ps, e)
					}
					binary.LittleEndian.PutUint64(post[5:], ^uint64(0))
					ps, e = s.handle(now.Add(2*time.Second), client, 2351, post)
					if e != nil || len(ps) != 1 || s.worldBossRun.Damage != observed {
						t.Fatal("dead damage grew", ps, e)
					}
					bad := client
					bad.connection = "other"
					if _, e = s.handle(now.Add(2*time.Second), bad, 2351, post); e == nil {
						t.Fatal("foreign dead telemetry accepted")
					}
					if mode == "retreat-score" {
						ps, e = s.handle(now.Add(3*time.Second), client, 72, []byte{1, 2, 1})
					} else {
						ps, e = s.onTime(now.Add(10*time.Second), client)
					}
					if e != nil || s.phase != conquestIdle {
						t.Fatal(ps, e, s.phase)
					}
					if mode != "retreat-score" {
						assertWorldBossWipeProjection567(t, ps, true)
					}
					result := false
					for _, p := range ps {
						if p.ID == 2766 {
							result = true
							if binary.LittleEndian.Uint64(p.Body[8:]) != observed {
								t.Fatal("result used unverified damage")
							}
						}
					}
					if !result {
						t.Fatal("terminal result missing")
					}
					view, e := store.WorldBossView(ctx, wb, role.ID, catalog.WorldBossWeek(now), rot.Rotation, 0)
					if e != nil {
						t.Fatal(e)
					}
					mail, e := store.Mails(ctx, role.ID)
					if e != nil {
						t.Fatal(e)
					}
					if mode == "practice-wipe" {
						if len(mail) != 0 || view.HasRecord {
							t.Fatal("practice rewarded", mail, view)
						}
					} else {
						if !view.HasRecord || view.Best != observed || len(mail) != 1 || len(mail[0].Assets.Items) != 1 || mail[0].Assets.Items[0].Template != 10413563 || mail[0].Assets.Items[0].Count != 28 {
							t.Fatal("contribution only", mail, view)
						}
						// Stage59 native N2768 offset36 was 1 despite a
						// delivered record; offset492 of N2767 must resolve
						// the no-eligible-kill gauge for mode0. Preserve score.
						if view.PendingRecord || view.PendingRankAward || !view.NormalHealthResolved || view.ChallengeHealthResolved {
							t.Fatal("stage59 false claim state", view)
						}
						var fresh conquestSession
						packets, e := fresh.worldBossView(now, client, true)
						if e != nil || len(packets) != 4 || packets[2].ID != 2767 || packets[2].Body[492] != 1 || packets[2].Body[493] != 0 || packets[3].ID != 2768 || packets[3].Body[36] != 0 || packets[3].Body[37] != 0 || binary.LittleEndian.Uint64(packets[3].Body[4:]) != observed {
							t.Fatal("re-login claim snapshot", packets, e)
						}
						claims := [][]byte{make([]byte, 8), binary.LittleEndian.AppendUint32(nil, 1)}
						if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE59_CAPTURE"); cap != "" {
							paths, e := filepath.Glob(filepath.Join(cap, "*request-58-id-2353.bin.decrypted"))
							if e != nil || len(paths) != 1 {
								t.Fatal(paths, e)
							}
							claims[0], e = os.ReadFile(paths[0])
							if e != nil {
								t.Fatal(e)
							}
						}
						for _, claim := range claims {
							p, e := fresh.handle(now, client, 2353, claim)
							if e != nil || len(p) != 5 || p[3].ID != 2768 || p[3].Body[36] != 0 || p[4].ID != 2353 || p[4].Body[0] != 1 || fresh.worldBossMode != 0 {
								t.Fatal("native claim ACK ordering", p, e)
							}
						}
						mail, e = store.Mails(ctx, role.ID)
						if e != nil || len(mail) != 1 {
							t.Fatal("duplicate claim reward", mail, e)
						}
						// NPC and entrance both use the same native C12.
						createReq := append([]byte(nil), createReqBeforeBattle...)
						if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE58_CAPTURE"); cap != "" {
							paths, e := filepath.Glob(filepath.Join(cap, "*request-59-id-12.bin.decrypted"))
							if e != nil || len(paths) != 1 {
								t.Fatal(paths, e)
							}
							createReq, e = os.ReadFile(paths[0])
							if e != nil {
								t.Fatal(e)
							}
						}
						for _, path := range []string{"NPC", "entrance"} {
							var retried conquestSession
							town.Position = characters.Position{Town: 230, Area: rule.Recruiting.Area, X: rule.Recruiting.X, Y: rule.Recruiting.Y}
							p, e := retried.handle(now, client, 12, createReq)
							if e != nil || retried.phase != conquestParty || len(p) < 3 || p[2].ID != 12 || town.Position.Area != rule.Waiting.Area {
								t.Fatal(path, "recreate", p, e, retried.phase, town.Position)
							}
						}

					}
					return
				}
				if mode == "wipe" {
					if ps, e := s.scene.HandleLifeAt(41, 205, req, now.Add(10*time.Second)); e != nil || !s.scene.PlayerDead() || len(ps) == 0 || ps[0].Body[0] != 0 {
						t.Fatal("late revive accepted", ps, e)
					}
					if ps, e := s.onTime(now.Add(10*time.Second), client); e != nil || s.phase != conquestIdle || s.worldBossRun.Verified {
						t.Fatal("wipe must return without reward", e, s.phase)
					} else {
						assertWorldBossWipeProjection567(t, ps, false)
					}
					return
				}
				if ps, e := s.scene.HandleLifeAt(41, 205, req, now.Add(5*time.Second)); e != nil || s.scene.PlayerDead() || len(ps) != 3 || s.scene.RaidCoinsUsed() != 1 {
					t.Fatal("valid revive rejected", ps, e)
				}
				if _, e := s.worldBossRevived(now.Add(5*time.Second), client); e != nil {
					t.Fatal(e)
				}
				want := deadline
				if mode != "practice-revive" {
					want = deadline.Add(-20 * time.Second)
				}
				if !s.deadline.Equal(want) || !s.worldBossRun.Deadline.Equal(want) || !s.timer().Equal(want) || s.worldBossRun.CoinsUsed != 1 || s.worldBossRun.Verified {
					t.Fatal("invalid revival deadline", s.worldBossRun, s.timer(), want)
				}
				if ps, e := s.scene.HandleLifeAt(41, 205, req, now.Add(6*time.Second)); e != nil || len(ps) != 1 || s.scene.RaidCoinsUsed() != 1 {
					t.Fatal("duplicate revive", ps, e)
				}
				if _, e := s.worldBossRevived(now.Add(6*time.Second), client); e != nil || !s.deadline.Equal(want) {
					t.Fatal("duplicate penalty", e, s.deadline)
				}
				// No source damage means no score or reward after revival.
				if _, e := s.handle(now.Add(7*time.Second), client, 2350, binary.LittleEndian.AppendUint64(nil, 100)); e == nil {
					t.Fatal("revive fabricated score")
				}
				return
			}
			score := binary.LittleEndian.AppendUint64(nil, 9999999999999)
			if _, err = s.handle(now, client, 2350, score); err == nil {
				t.Fatal("score-only accepted")
			}
			// Replay actual stage51 13 damage observations on an isolated run.
			// Their wire field at +1 is a changing small value, not the dungeon.
			if mode == "normal" {
				if fixtureDir := os.Getenv("DNF_TEST_WORLDBOSS_FIXTURES"); fixtureDir != "" {
					files, e := filepath.Glob(filepath.Join(fixtureDir, "*request-*-id-2351.bin.decrypted"))
					if e != nil || len(files) != 13 {
						t.Fatalf("actual C2351 fixtures: %d %v", len(files), e)
					}
					var want uint64
					for i, path := range files {
						body, e := os.ReadFile(path)
						if e != nil {
							t.Fatal(e)
						}
						d, e := gamewire.DecodeWorldBossDamage(body)
						if e != nil || d.Dungeon == dungeon {
							t.Fatal("unexpected real C2351 field", d, e)
						}
						if i == 0 {
							wrong := client
							wrong.connection = "other-connection"
							if _, e = s.handle(now, wrong, 2351, body); e == nil {
								t.Fatal("incorrect owner connection accepted")
							}
							oldMap := s.scene.Room.ID
							s.scene.Room.ID = oldMap + 1
							if _, e = s.handle(now, client, 2351, body); e == nil {
								t.Fatal("incorrect real map accepted")
							}
							s.scene.Room.ID = oldMap
							oldDungeon := s.scene.Dungeon.ID
							s.scene.Dungeon.ID = oldDungeon + 1
							if _, e = s.handle(now, client, 2351, body); e == nil {
								t.Fatal("incorrect real dungeon accepted")
							}
							s.scene.Dungeon.ID = oldDungeon
						}
						// Restore authoritative context, not the captured client's
						// deliberately ignored opaque field.
						if _, e = s.handle(now, client, 2351, body); e != nil {
							t.Fatalf("actual C2351 %s: %v", filepath.Base(path), e)
						}
						want = max(want, max(d.Current, d.Total))
						if s.worldBossRun.Damage != want || s.worldBossRun.Verified {
							t.Fatal("real observation was lost or prematurely settled")
						}
					}
					// This isolated captured run is deliberately not settled,
					// since the user's original run was not completed.
					return
				}
			}
			sync := make([]byte, 29)
			binary.LittleEndian.PutUint32(sync[1:], dungeon)
			binary.LittleEndian.PutUint64(sync[5:], wb.BossHP)
			if mode == "no-score" {
				return
			}
			if _, err = s.handle(now, client, 2351, sync); err != nil {
				t.Fatal("damage", err)
			}
			if mode == "timeout" {
				now = s.deadline
				if _, err = s.onTime(now, client); err != nil {
					t.Fatal("timed settlement", err)
				}
			} else {
				if _, err = s.handle(now, client, 2350, score); err != nil {
					t.Fatal("endpoint", err)
				}
			}
			if s.phase != conquestRewarded || !s.worldBossRun.Verified || s.worldBossRun.Damage != wb.BossHP {
				t.Fatal("not verified", s.phase, s.worldBossRun)
			}
			ranks, err := store.WorldBossRankings(ctx, wb, s.worldBossRun.Week, rot.Rotation, s.worldBossRun.Mode)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "practice" && len(ranks) != 0 || mode != "practice" && len(ranks) != 1 {
				t.Fatal(ranks)
			}
			if _, err = s.handle(now, client, 2350, score); err != nil {
				t.Fatal("replay", err)
			}
			if mode == "timeout" {
				// Exact real polls after timeout and both navigation states.
				poll := append([]byte(nil), sync...)
				binary.LittleEndian.PutUint64(poll[5:], wb.BossHP+100)
				confirm := make([]byte, 16)
				confirm[0], confirm[1], confirm[2] = 2, 2, 1
				exit := append([]byte(nil), confirm...)
				exit[0] = 1
				if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE60_CAPTURE"); cap != "" {
					load := func(pattern string) []byte {
						paths, e := filepath.Glob(filepath.Join(cap, pattern))
						if e != nil || len(paths) != 1 {
							t.Fatal(paths, e)
						}
						b, e := os.ReadFile(paths[0])
						if e != nil {
							t.Fatal(e)
						}
						return b
					}
					poll = load("*request-568-id-2351.bin.decrypted")
					confirm = load("*request-569-id-72.bin.decrypted")
					exit = load("*request-570-id-72.bin.decrypted")
				}
				before := s.worldBossRun.Damage
				ps, e := s.handle(now, client, 2351, poll)
				if e != nil || len(ps) != 1 || ps[0].ID != 2763 || s.worldBossRun.Damage != before {
					t.Fatal("post-timeout poll", ps, e)
				}
				ps, e = s.handle(now, client, 72, confirm)
				if e != nil || len(ps) != 1 || ps[0].ID != 72 || ps[0].Body[1] != 2 || s.phase != conquestRewarded || s.scene == nil {
					t.Fatal("state2 ack", ps, e)
				}
				ps, e = s.handle(now, client, 72, exit)
				if e != nil || s.phase != conquestIdle || len(ps) == 0 {
					t.Fatal("state1 exit", ps, e)
				}
				return
			}
			if _, err = s.handle(now, client, 72, []byte{1, 2, 0}); err != nil {
				t.Fatal("return", err)
			}
		})
	}
}

func TestWorldBossPrizeOriginalBoxTransaction(t *testing.T) {
	rules, err := catalog.LoadWorldBoss567(catalog.WorldBoss567Source)
	if err != nil {
		t.Fatal(err)
	}
	s, role := soloStore(t)
	ctx := t.Context()
	item, err := s.GrantBagItem(ctx, role.ID, "actual-prize", 10420164, 1, 1000000, "[booster]")
	if err != nil {
		t.Fatal(err)
	}
	_, grants, err := openWorldBossPrize(rules, s, role.ID, item.Slot, 10420164, 1)
	if err != nil || len(grants) != 4 {
		t.Fatal(grants, err)
	}
	want := map[uint32]uint32{10407640: 115, 10419203: 1, 10413566: 1, 10413563: 300}
	for _, g := range grants {
		if want[g.Template] != g.Count {
			t.Fatal(g, want)
		}
		delete(want, g.Template)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
	if _, _, err = openWorldBossPrize(rules, s, role.ID, item.Slot, 10420164, 1); err == nil {
		t.Fatal("opened already consumed box")
	}
}

func assertWorldBossWipeProjection567(t *testing.T, ps []gamewire.RaidPacket, scored bool) {
	t.Helper()
	failed, result, exited := -1, -1, -1
	for i, p := range ps {
		if p.ID == 2766 {
			result = i
		}
		if p.ID != 2764 || len(p.Body) != 20 {
			continue
		}
		ph := binary.LittleEndian.Uint32(p.Body)
		outcome := binary.LittleEndian.Uint32(p.Body[4:])
		if ph == 5 && outcome == 2 {
			failed = i
		}
		if ph == 14 && outcome == 2 {
			exited = i
		}
	}
	if failed < 0 || exited <= failed || (scored && (result <= failed || result >= exited)) || (!scored && result >= 0) {
		t.Fatalf("wrong native wipe ordering: phase5=%d result=%d phase14=%d", failed, result, exited)
	}
}

func assertWorldBossEntryGauge567(t *testing.T, ps []gamewire.RaidPacket, rotation, mode uint32, beforeState bool) {
	t.Helper()
	gauge, modeAt, record, state := -1, -1, -1, -1
	for i, p := range ps {
		switch p.ID {
		case 2762:
			if len(p.Body) == 4 && binary.LittleEndian.Uint32(p.Body) == mode {
				modeAt = i
			}
		case 2763:
			if bytes.Equal(p.Body, gamewire.WorldBossGauge(rotation, 0, rotation, 0)) {
				gauge = i
			}
		case 2768:
			if len(p.Body) == 38 && binary.LittleEndian.Uint32(p.Body) == mode && binary.LittleEndian.Uint64(p.Body[4:]) == 0 {
				record = i
			}
		case 2764:
			state = i
		}
	}
	if modeAt < 0 || gauge <= modeAt || record <= gauge || (beforeState && state <= record) {
		t.Fatalf("wrong worldboss mode/gauge/record or ordering: mode %d gauge %d record %d state %d rotation %d", modeAt, gauge, record, state, rotation)
	}
}

func assertWorldBossNativeEntry567(t *testing.T, ps []gamewire.RaidPacket, dungeon uint32) {
	t.Helper()
	sel, info := -1, -1
	for i, p := range ps {
		if p.Kind != 0 {
			continue
		}
		if p.ID == 27 && len(p.Body) == 45 && p.Body[0] == 1 && p.Body[1] == 0 && p.Body[2] == 0 {
			sel = i
		}
		if p.ID == 28 && len(p.Body) == 49 && binary.LittleEndian.Uint32(p.Body) == dungeon {
			info = i
		}
	}
	if sel < 0 || info <= sel {
		t.Fatalf("world boss missing native initial selection mode: N27=%d N28=%d", sel, info)
	}
}

func TestWorldBossNativeSceneMode567(t *testing.T) {
	wb, e := catalog.LoadWorldBoss567(catalog.WorldBoss567Source)
	if e != nil {
		t.Fatal(e)
	}
	const dungeon = uint32(100000751)
	sel := make([]byte, 45)
	info := make([]byte, 49)
	binary.LittleEndian.PutUint32(info, dungeon)
	if cap := os.Getenv("DNF_TEST_WORLDBOSS_STAGE64_CAPTURE"); cap != "" {
		sel, e = os.ReadFile(filepath.Join(cap, "game-1798734150413130300-send-000192-kind-0-id-27.bin"))
		if e != nil {
			t.Fatal(e)
		}
		info, e = os.ReadFile(filepath.Join(cap, "game-1798734150413130300-send-000194-kind-0-id-28.bin"))
		if e != nil {
			t.Fatal(e)
		}
	}
	if len(sel) != 45 || sel[0] != 0 || sel[1] != 0 || sel[2] != 0 || len(info) != 49 || binary.LittleEndian.Uint32(info) != dungeon {
		t.Fatal("actual stage64 pre-fix selection differs", sel, info)
	}
	ps := []gamewire.RaidPacket{{Kind: 0, ID: 27, Body: sel}, {Kind: 0, ID: 28, Body: info}}
	if e = worldBossSceneEntry567(ps, wb, dungeon); e != nil {
		t.Fatal(e)
	}
	assertWorldBossNativeEntry567(t, ps, dungeon)
	if sel[0] != 0 || !bytes.Equal(sel[1:], ps[0].Body[1:]) || !bytes.Equal(info, ps[1].Body) {
		t.Fatal("unexpected mutation of stage64 actual scene fields")
	}
	bad := []gamewire.RaidPacket{{Kind: 0, ID: 27, Body: sel}, {Kind: 0, ID: 28, Body: info}}
	if e = worldBossSceneEntry567(bad, wb, 100004531); e == nil || bad[0].Body[0] != 0 {
		t.Fatal("foreign dungeon changed")
	}
	if e = worldBossSceneEntry567([]gamewire.RaidPacket{{Kind: 0, ID: 28, Body: info}, {Kind: 0, ID: 27, Body: sel}}, wb, dungeon); e == nil {
		t.Fatal("wrong scene ordering accepted")
	}
	if e = worldBossSceneEntry567([]gamewire.RaidPacket{{Kind: 0, ID: 27, Body: sel}, {Kind: 0, ID: 27, Body: sel}, {Kind: 0, ID: 28, Body: info}}, wb, dungeon); e == nil {
		t.Fatal("duplicate selection accepted")
	}
}
