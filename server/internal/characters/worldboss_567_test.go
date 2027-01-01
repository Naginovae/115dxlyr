package characters

import (
	"dnflocal/internal/catalog"
	"encoding/json"
	"os"
	"testing"
	"time"
)

func TestWorldBoss567VerifiedLifecycleAndAwards(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if _, err := s.db.ExecContext(ctx, `UPDATE characters SET level=115 WHERE id=?`, role); err != nil {
		t.Fatal(err)
	}
	rules, err := catalog.LoadWorldBoss567(catalog.WorldBoss567Source)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 4, 0, 0, 0, time.UTC)
	rot := rules.ActiveRotation(now)
	mem := []WorldBossAdmissionMember{{Role: role, Connection: "owner", Fame: 44929}}
	run, err := s.BeginWorldBoss(ctx, rules, "normal", rot.Normal, mem, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.BeginWorldBoss(ctx, rules, "normal", rot.Normal, mem, now); err == nil {
		t.Fatal("duplicate admission")
	}
	when := run.Ready.Add(3 * time.Second)
	if _, err = s.CompleteWorldBoss(ctx, rules, "normal", role, "owner", rot.ClearMap, 999999, when); err == nil {
		t.Fatal("score without damage")
	}
	if _, err = s.ObserveWorldBossDamage(ctx, "normal", role, "outsider", rot.Normal, rot.ClearMap, 1, 2, when); err == nil {
		t.Fatal("wrong connection")
	}
	if _, err = s.ObserveWorldBossDamage(ctx, "normal", role, "owner", rot.Challenge, rot.ClearMap, 1, 2, when); err == nil {
		t.Fatal("wrong dungeon")
	}
	if _, err = s.ObserveWorldBossDamage(ctx, "normal", role, "owner", rot.Normal, rot.ClearMap+1, 1, 2, when); err == nil {
		t.Fatal("wrong map")
	}
	if _, err = s.ObserveWorldBossDamage(ctx, "normal", role, "owner", rot.Normal, rot.ClearMap, 100000000000, 50000000000, when); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ObserveWorldBossDamage(ctx, "normal", role, "owner", rot.Normal, rot.ClearMap, 1, 2, when); err != nil {
		t.Fatal(err)
	}
	done, err := s.CompleteWorldBoss(ctx, rules, "normal", role, "owner", rot.ClearMap, 999999999999999, when)
	if err != nil || done.Damage != 100000000000 || !done.Verified {
		t.Fatal(done, err)
	}
	replay, err := s.CompleteWorldBoss(ctx, rules, "normal", role, "owner", rot.ClearMap, 999999999999999, when.Add(time.Second))
	if err != nil || replay.Damage != done.Damage || !replay.Completed.Equal(done.Completed) {
		t.Fatal(replay, err)
	}
	practice, err := s.BeginWorldBoss(ctx, rules, "practice", rot.PracticeNormal, mem, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.ObserveWorldBossDamage(ctx, "practice", role, "owner", rot.PracticeNormal, rot.ClearMap, 9999999999999, 0, practice.Ready.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CompleteWorldBoss(ctx, rules, "practice", role, "owner", rot.ClearMap, 1, practice.Ready.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	rank, err := s.WorldBossRankings(ctx, rules, run.Week, rot.Rotation, 0)
	if err != nil || len(rank) != 1 || rank[0].Best.ID != "normal" || rank[0].Population != 1 {
		t.Fatal(rank, err)
	}
	account := done.Members[0].Account
	view, err := s.WorldBossView(ctx, rules, role, run.Week, rot.Rotation, 0)
	if err != nil || !view.HasRecord || !view.PendingRecord || view.NormalHealthResolved || view.ChallengeHealthResolved {
		t.Fatal("unclaimed valid record/health", view, err)
	}
	n, err := s.DeliverWorldBossMail(ctx, rules, account, when)
	if err != nil || n != 2 {
		t.Fatal(n, err)
	}
	view, err = s.WorldBossView(ctx, rules, role, run.Week, rot.Rotation, 0)
	if err != nil || !view.HasRecord || view.PendingRecord || !view.NormalHealthResolved || view.ChallengeHealthResolved {
		t.Fatal("delivered record/health", view, err)
	}
	mails, err := s.Mails(ctx, role)
	if err != nil || len(mails) != 2 {
		t.Fatal(mails, err)
	}
	total := uint32(0)
	for _, m := range mails {
		for _, a := range m.Assets.Items {
			if a.Template == 10413563 {
				total += a.Count
			}
		}
	}
	visible, err := s.PendingCNMail(ctx, role, true)
	if err != nil || len(visible) != 2 {
		t.Fatal(visible, err)
	}
	if total != 28 {
		t.Fatal(total)
	}
	if n, err = s.DeliverWorldBossMail(ctx, rules, account, when); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	award, err := catalog.WorldBossAwardAt(run.Week)
	if err != nil {
		t.Fatal(err)
	}
	if n, err = s.DeliverWorldBossMail(ctx, rules, account, award.Add(-time.Second)); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	if n, err = s.DeliverWorldBossMail(ctx, rules, account, award); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if n, err = s.DeliverWorldBossMail(ctx, rules, account, award); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
func TestWorldBoss567RankingRoster(t *testing.T) {
	rules, _ := catalog.LoadWorldBoss567(catalog.WorldBoss567Source)
	now := time.Date(2026, 12, 31, 4, 0, 0, 0, time.UTC)
	rot := rules.ActiveRotation(now)
	week := catalog.WorldBossWeek(now)
	roles := map[int64]string{1: "a", 2: "a", 3: "b", 4: "c"}
	a := WorldBossMember{Role: 1, Account: "a", Job: 1, Growth: 2}
	a2 := WorldBossMember{Role: 2, Account: "a", Job: 1, Growth: 2}
	b := WorldBossMember{Role: 3, Account: "b", Job: 1, Growth: 2}
	c := WorldBossMember{Role: 4, Account: "c", Job: 2, Growth: 2}
	makeRun := func(id string, dmg uint64, secs int, mode int, ms ...WorldBossMember) WorldBossRun {
		d := rot.Normal
		if mode == 1 {
			d = rot.Challenge
		}
		return WorldBossRun{ID: id, Week: week, Start: now, Ready: now, Deadline: now.Add(300 * time.Second), Completed: now.Add(time.Duration(secs) * time.Second), Damage: dmg, Dungeon: d, Rotation: rot.Rotation, Mode: mode, Verified: true, ClearMap: rot.ClearMap, Members: ms}
	}
	rows := []WorldBossRun{makeRun("old", 1000, 10, 0, a), makeRun("new", 100, 20, 0, a2), makeRun("new2", 200, 30, 0, a2), makeRun("b", 250, 31, 0, b), makeRun("c", 10, 32, 0, c), makeRun("team", 100, 20, 1, a, b), makeRun("team2", 150, 40, 1, b, a), makeRun("team3", 175, 41, 1, c)}
	rows = append(rows, rows[0])
	ret := WorldBossRankings(rules, rows, roles, week, rot.Rotation, 0)
	if len(ret) != 3 || ret[0].Best.ID != "b" || ret[1].Best.ID != "new2" || ret[1].TotalDamage != 300 || ret[1].Rank != 2 || ret[2].Rank != 1 {
		t.Fatal(ret)
	}
	ret = WorldBossRankings(rules, rows, roles, week, rot.Rotation, 1)
	if len(ret) != 2 || ret[0].Best.ID != "team3" || ret[1].Best.ID != "team2" || ret[1].TotalDamage != 250 {
		t.Fatal(ret)
	}
	delete(roles, 3)
	ret = WorldBossRankings(rules, rows, roles, week, rot.Rotation, 1)
	if len(ret) != 1 || ret[0].Best.ID != "team3" {
		t.Fatal(ret)
	}
}

func TestWorldBossWeeklyContributionOnly567(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if _, e := s.db.ExecContext(ctx, "UPDATE characters SET level=115 WHERE id=?", role); e != nil {
		t.Fatal(e)
	}
	other, e := s.Create(ctx, "Other", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	different, e := s.Create(ctx, "Different", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, "UPDATE characters SET level=115 WHERE id IN (?,?)", other.ID, different.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, "UPDATE characters SET account='other-account' WHERE id=?", different.ID); e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.LoadWorldBoss567(catalog.WorldBoss567Source)
	if e != nil {
		t.Fatal(e)
	}
	start := time.Date(2026, 12, 31, 4, 0, 0, 0, time.UTC)
	run := func(id string, who int64, when time.Time, damage uint64) {
		t.Helper()
		rot := rules.ActiveRotation(when)
		r, e := s.BeginWorldBoss(ctx, rules, id, rot.Normal, []WorldBossAdmissionMember{{Role: who, Connection: "owner", Fame: 44929}}, when)
		if e != nil {
			t.Fatal(e)
		}
		now := r.Ready.Add(2 * time.Second)
		if _, e = s.EndWorldBossContribution(ctx, rules, id, who, "owner", rot.ClearMap, now); e == nil {
			t.Fatal("zero damage credited")
		}
		if _, e = s.ObserveWorldBossDamage(ctx, id, who, "owner", rot.Normal, rot.ClearMap, damage, 0, now); e != nil {
			t.Fatal(e)
		}
		if _, e = s.EndWorldBossContribution(ctx, rules, id, who, "wrong connection", rot.ClearMap, now); e == nil {
			t.Fatal("foreign end accepted")
		}
		r, e = s.EndWorldBossContribution(ctx, rules, id, who, "owner", rot.ClearMap, now)
		if e != nil || !r.Verified || !r.ContributionOnly || r.Damage != damage {
			t.Fatal(r, e)
		}
		again, e := s.EndWorldBossContribution(ctx, rules, id, who, "owner", rot.ClearMap, now.Add(time.Second))
		if e != nil || !again.Completed.Equal(r.Completed) {
			t.Fatal(again, e)
		}
	}
	pending := func(account string) uint32 {
		t.Helper()
		rows, e := s.db.QueryContext(ctx, "SELECT assets FROM worldboss_rewards567 WHERE account=?", account)
		if e != nil {
			t.Fatal(e)
		}
		defer rows.Close()
		var n uint32
		for rows.Next() {
			var raw string
			var a MailAssets
			if e = rows.Scan(&raw); e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal([]byte(raw), &a); e != nil {
				t.Fatal(e)
			}
			for _, x := range a.Items {
				if x.Template != 10413563 {
					t.Fatal("extra prize", x)
				}
				n += x.Count
			}
		}
		return n
	}
	run("low", role, start, 20000000000)
	if pending("local-stage1") != 7 {
		t.Fatal("first tier")
	}
	run("same", other.ID, start.Add(24*time.Hour), 20000000000)
	if pending("local-stage1") != 7 {
		t.Fatal("same week/account repeat")
	}
	run("high", other.ID, start.Add(48*time.Hour), 100000000000)
	if pending("local-stage1") != 28 {
		t.Fatal("remaining tiers")
	}
	run("different", different.ID, start, 100000000000)
	if pending("other-account") != 28 {
		t.Fatal("distinct account")
	}
	run("next-week", role, start.AddDate(0, 0, 7), 100000000000)
	if pending("local-stage1") != 56 {
		t.Fatal("weekly reset")
	}
	award, e := catalog.WorldBossAwardAt(catalog.WorldBossWeek(start))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.DeliverWorldBossMail(ctx, rules, "local-stage1", award); e != nil {
		t.Fatal(e)
	}
	if pending("local-stage1") != 56 {
		t.Fatal("failed terminal extra prize")
	}
}

// The source DB is opened strictly read-only. Replay exactly the actual
// missed stage58 run into a separate temporary store. No historical repair
// is run against the formal save. This proves the once-only receipt amount.
func TestWorldBossStage58MissedRunReplay567(t *testing.T) {
	path := os.Getenv("DNF_TEST_WORLDBOSS_STAGE58_RECEIPT")
	if path == "" {
		t.Skip("requires actual read-only extracted stage58 receipt")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var snap struct {
		Payload            string
		Verified, Existing int
	}
	if e = json.Unmarshal(data, &snap); e != nil || snap.Verified != 0 || snap.Existing != 0 {
		t.Fatal(snap, e)
	}
	raw := snap.Payload
	const id = "conquest-1-33-1798726201209955900"
	var r WorldBossRun
	if e = json.Unmarshal([]byte(raw), &r); e != nil || r.ID != id || r.Damage != 34357037123261 || r.Week != "2026-12-31" || r.CoinsUsed != 1 || r.Practice {
		t.Fatal(r, e)
	}
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if role != 1 {
		t.Fatal(role)
	}
	if e = s.OpenWorldBoss(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, "INSERT INTO worldboss_runs567(id,payload,verified) VALUES(?,?,0)", id, raw); e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.LoadWorldBoss567(catalog.WorldBoss567Source)
	if e != nil {
		t.Fatal(e)
	}
	deathExit := time.Date(2026, 12, 31, 14, 11, 43, 672366200, time.UTC)
	out, e := s.EndWorldBossContribution(ctx, rules, id, role, r.Members[0].Connection, r.ClearMap, deathExit)
	if e != nil || !out.Verified || !out.ContributionOnly || out.Damage != r.Damage || !out.Completed.Equal(deathExit) {
		t.Fatal(out, e)
	}
	if _, e = s.EndWorldBossContribution(ctx, rules, id, role, r.Members[0].Connection, r.ClearMap, deathExit.Add(time.Second)); e != nil {
		t.Fatal(e)
	}
	n, e := s.DeliverWorldBossRoleMail(ctx, rules, role, deathExit)
	if e != nil || n != 1 {
		t.Fatal(n, e)
	}
	m, e := s.Mails(ctx, role)
	if e != nil || len(m) != 1 || len(m[0].Assets.Items) != 1 || m[0].Assets.Items[0].Template != 10413563 || m[0].Assets.Items[0].Count != 28 {
		t.Fatal(m, e)
	}
	if n, e = s.DeliverWorldBossRoleMail(ctx, rules, role, deathExit.Add(time.Second)); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	t.Logf("authentic stage58 score=%d, contribution=28, week=%s run=%s", rules.Score(r.Mode, r.Damage), r.Week, id)
}
