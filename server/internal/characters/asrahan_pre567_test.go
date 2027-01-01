package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestAsrahanPreActualRunAndRewards567(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		t.Skip("actual PVF")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportAsrahanPreRule567(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx, s, role, other, _ := guildFixture(t)
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	_, e = s.db.Exec("UPDATE characters SET level=115 WHERE id=?", role.ID)
	check(e)
	_, e = s.db.Exec("INSERT OR REPLACE INTO tutorial_progress(character_id,source,room,complete) VALUES(?,?,0,1)", role.ID, r.Source)
	check(e)
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.FixedZone("CN", 8*3600))
	const account = "local-stage1"
	if _, e = s.PrepareAsrahanPre567(ctx, account, role.ID, "low", 1, 28527, r, now); e == nil {
		t.Fatal("under fame accepted")
	}
	if _, e = s.PrepareAsrahanPre567(ctx, "wrong-account", role.ID, "bad", 0, 30000, r, now); e == nil {
		t.Fatal("wrong owner accepted")
	}
	drive := func(run string, mode byte, at time.Time, wantAward bool) {
		t.Helper()
		state, e := s.PrepareAsrahanPre567(ctx, account, role.ID, run, mode, 30000, r, at)
		check(e)
		repeat, e := s.PrepareAsrahanPre567(ctx, account, role.ID, run, mode, 30000, r, at)
		check(e)
		if repeat.Plan.Seed != state.Plan.Seed {
			t.Fatal("prepare replay rerolled")
		}
		if _, e = s.AsrahanPreStep567(ctx, account, role.ID, run, "admit", 0, state.Current, 0, 0, 30000, r, at); e == nil {
			t.Fatal("early admission")
		}
		at = at.Add(3 * time.Second)
		if _, e = s.AsrahanPreStep567(ctx, account, role.ID, run, "admit", 0, state.Current, 0, 0, 0, r, at); e == nil {
			t.Fatal("fame dropped before admission")
		}

		state, e = s.AsrahanPreStep567(ctx, account, role.ID, run, "admit", 0, state.Current, 0, 0, 30000, r, at)
		check(e)
		state, e = s.AsrahanPreStep567(ctx, account, role.ID, run, "admit", 0, state.Current, 0, 0, 30000, r, at)
		check(e)
		if _, e = s.AsrahanPreStep567(ctx, account, other.ID, run, "select", state.Plan.Beasts[0], state.Current, 0, 0, 30000, r, at); e == nil {
			t.Fatal("other role moved run")
		}
		state, e = s.AsrahanPreStep567(ctx, account, role.ID, run, "select", state.Plan.Beasts[0], state.Current, 0, 0, 30000, r, at)
		check(e)
		action := func(op string, to catalog.AsrahanPrePos567, m, monster uint32) {
			t.Helper()
			at = at.Add(time.Second)
			state, e = s.AsrahanPreStep567(ctx, account, role.ID, run, op, 0, to, m, monster, 30000, r, at)
			check(e)
		}
		arrive := func() {
			id, ok := r.MapAt(state.Plan, state.Current)
			if !ok {
				t.Fatal("actual map not found")
			}
			action("load", state.Current, id, 0)
		}
		arrive()
		findPath := func(target catalog.AsrahanPrePos567, allowFinal bool) []catalog.AsrahanPrePos567 {
			start := state.Current
			q := []catalog.AsrahanPrePos567{start}
			seen := map[catalog.AsrahanPrePos567]bool{start: true}
			parent := map[catalog.AsrahanPrePos567]catalog.AsrahanPrePos567{}
			for len(q) > 0 {
				p := q[0]
				q = q[1:]
				if p == target {
					var rev []catalog.AsrahanPrePos567
					for p != start {
						rev = append(rev, p)
						p = parent[p]
					}
					var out []catalog.AsrahanPrePos567
					for j := len(rev) - 1; j >= 0; j-- {
						out = append(out, rev[j])
					}
					return out
				}
				for _, c := range r.Cells {
					if seen[c.Pos] || !allowFinal && c.Pos == r.Final || !r.Adjacent(p, c.Pos) {
						continue
					}
					seen[c.Pos] = true
					parent[c.Pos] = p
					q = append(q, c.Pos)
				}
			}
			t.Fatal("no actual path")
			return nil
		}
		killCurrent := func() {
			for _, enc := range state.Plan.Encounters {
				if enc.Pos != state.Current || state.Defeated&(1<<enc.Memory) != 0 {
					continue
				}
				if _, e = s.AsrahanPreStep567(ctx, account, role.ID, run, "kill", 0, state.Current, enc.Map, enc.Monster+999, 30000, r, at); e == nil {
					t.Fatal("spoofed actor accepted")
				}
				action("kill", state.Current, enc.Map, enc.Monster)
				action("kill", state.Current, enc.Map, enc.Monster)
				return
			}
		}
		var target catalog.AsrahanPrePos567
		for _, enc := range state.Plan.Encounters {
			if enc.Memory == 4 {
				target = enc.Pos
			}
		}
		for _, to := range findPath(target, false) {
			killCurrent()
			action("move", to, 0, 0)
			arrive()
		}
		killCurrent()
		if state.Defeated&(1<<4) == 0 {
			t.Fatal("actual memory not earned")
		}
		for _, to := range findPath(r.Final, true) {
			killCurrent()
			action("move", to, 0, 0)
			arrive()
		}
		killCurrent()
		if state.Status != "succeeded" || state.Awarded != wantAward || wantAward && len(state.Awards) == 0 {
			t.Fatalf("actual settlement %+v wantAward=%v", state, wantAward)
		}
		t.Logf("source rule %s mode %d final actor defeated, actual awards %d", run, mode, len(state.Awards))
	}
	drive("first", 0, now, true)
	var count int
	check(s.db.QueryRow("SELECT count(*) FROM mail_text_v106 WHERE recipient_id=? AND request_key LIKE 'asrahan-pre:%'", role.ID).Scan(&count))
	if count == 0 {
		t.Fatal("no atomic actual mail")
	}
	drive("second", 1, now.Add(time.Hour), false)
	var again int
	check(s.db.QueryRow("SELECT count(*) FROM mail_text_v106 WHERE recipient_id=? AND request_key LIKE 'asrahan-pre:%'", role.ID).Scan(&again))
	if again != count {
		t.Fatal("weekly duplicate mail")
	}
	later := now.Add(2 * time.Hour)
	v, e := s.PrepareAsrahanPre567(ctx, account, role.ID, "third", 0, 30000, r, later)
	check(e)
	_, e = s.AsrahanPreStep567(ctx, account, role.ID, "third", "admit", 0, v.Current, 0, 0, 30000, r, later.Add(3*time.Second))
	check(e)
	_, e = s.AsrahanPreStep567(ctx, account, role.ID, "third", "fail", 0, v.Current, 0, 0, 30000, r, later.Add(time.Minute))
	check(e)
	if _, e = s.PrepareAsrahanPre567(ctx, account, role.ID, "fourth", 0, 30000, r, later.Add(time.Hour)); e == nil {
		t.Fatal("fourth entry accepted")
	}
	if _, e = s.PrepareAsrahanPre567(ctx, account, role.ID, "nextweek", 0, 30000, r, now.AddDate(0, 0, 7)); e != nil {
		t.Fatal(e)
	}
}
