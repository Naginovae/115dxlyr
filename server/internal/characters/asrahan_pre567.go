package characters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"encoding/json"
	"fmt"
	mrand "math/rand"
	"time"
)

type AsrahanPreState567 struct {
	Plan                      catalog.AsrahanPrePlan567
	Current                   catalog.AsrahanPrePos567
	Status                    string
	Ready, Admitted, Deadline int64
	Beast                     uint32
	Loaded                    bool
	Defeated                  uint8
	Awarded                   bool
	Awards                    []MailAttachment
}

const asrahanPreRuns567 = "CREATE TABLE IF NOT EXISTS asrahan_pre_runs_567(character_id INTEGER NOT NULL,run TEXT NOT NULL,period TEXT NOT NULL,source TEXT NOT NULL,payload TEXT NOT NULL,admitted INTEGER NOT NULL DEFAULT 0,rewarded INTEGER NOT NULL DEFAULT 0,closed INTEGER NOT NULL DEFAULT 0,PRIMARY KEY(character_id,run))"

func (s *Store) asrahanPreOpen567(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, asrahanPreRuns567)
	return e
}
func preStateRead567(ctx context.Context, tx *sql.Tx, account string, role int64, run string, r catalog.AsrahanPreRule567) (AsrahanPreState567, error) {
	var state AsrahanPreState567
	var raw, source string
	e := tx.QueryRowContext(ctx, "SELECT a.payload,a.source FROM asrahan_pre_runs_567 a JOIN characters c ON c.id=a.character_id WHERE a.character_id=? AND a.run=? AND c.account=?", role, run, account).Scan(&raw, &source)
	if e != nil {
		return state, e
	}
	if source != r.Source {
		return state, fmt.Errorf("asrahan pre source changed")
	}
	if e = json.Unmarshal([]byte(raw), &state); e != nil {
		return state, e
	}
	// Regenerate every plan, rejecting stale or injected persisted actor data.
	plan, e := r.Plan(state.Plan.Mode, state.Plan.Week, state.Plan.Seed)
	if e != nil {
		return state, e
	}
	expected, _ := json.Marshal(plan)
	actual, _ := json.Marshal(state.Plan)
	if string(expected) != string(actual) {
		return state, fmt.Errorf("asrahan pre plan mismatch")
	}
	return state, nil
}
func preStateWrite567(ctx context.Context, tx *sql.Tx, role int64, run string, v AsrahanPreState567) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "UPDATE asrahan_pre_runs_567 SET payload=?,admitted=?,rewarded=?,closed=? WHERE character_id=? AND run=?", string(b), v.Admitted, v.Awarded, v.Status == "succeeded" || v.Status == "failed", role, run)
	return e
}
func preCounts567(ctx context.Context, tx *sql.Tx, role int64, week string) (int, int, error) {
	var entries, rewards int
	e := tx.QueryRowContext(ctx, "SELECT count(CASE WHEN admitted>0 THEN 1 END),count(CASE WHEN rewarded=1 THEN 1 END) FROM asrahan_pre_runs_567 WHERE character_id=? AND period=?", role, week).Scan(&entries, &rewards)
	if e != nil {
		return 0, 0, e
	}
	var exists int
	e = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_special_dungeon_usage'").Scan(&exists)
	if e != nil {
		return 0, 0, e
	}
	if exists > 0 {
		var oldEntry, oldReward int
		e = tx.QueryRowContext(ctx, "SELECT coalesce(sum(CASE WHEN counter='entry' THEN count ELSE 0 END),0),coalesce(sum(CASE WHEN counter='reward' THEN count ELSE 0 END),0) FROM legacy_special_dungeon_usage WHERE character_id=? AND period=? AND content='asrahan-pre'", role, week).Scan(&oldEntry, &oldReward)
		if e != nil {
			return 0, 0, e
		}
		entries += oldEntry
		rewards += oldReward
	}
	return entries, rewards, nil
}

// Trusted server-only boundary. The fame argument comes from current worn
// equipment calculation, never directly from wire. Observation route does not
// call these methods. Prepare reserves no entry/reward and stores random plan.
func (s *Store) PrepareAsrahanPre567(ctx context.Context, account string, role int64, run string, mode byte, fame uint32, r catalog.AsrahanPreRule567, now time.Time) (AsrahanPreState567, error) {
	var v AsrahanPreState567
	if role <= 0 || account == "" || run == "" || mode > 1 || r.Source == "" || r.WeeklyEntries != 3 || r.WeeklyRewards != 1 || r.Dungeon != 100003689 || fame < uint32(r.Fames[mode]) {
		return v, fmt.Errorf("invalid asrahan pre admission")
	}
	if e := s.asrahanPreOpen567(ctx); e != nil {
		return v, e
	}
	complete, e := s.TutorialCompleted(ctx, role, r.Source)
	if e != nil || !complete {
		return v, fmt.Errorf("asrahan pre tutorial incomplete: %v", e)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return v, e
	}
	defer tx.Rollback()
	if old, e := preStateRead567(ctx, tx, account, role, run, r); e == nil {
		if old.Plan.Mode != mode {
			return v, fmt.Errorf("run mode mismatch")
		}
		return old, nil
	} else if e != sql.ErrNoRows {
		return v, e
	}
	var level int
	if e = tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account=?", role, account).Scan(&level); e != nil || level < r.Levels[mode] {
		return v, fmt.Errorf("asrahan pre level/owner denied")
	}
	week := catalog.AsrahanPreWeek567(now)
	entries, _, e := preCounts567(ctx, tx, role, week)
	if e != nil || entries >= r.WeeklyEntries {
		return v, fmt.Errorf("asrahan pre weekly entry cap")
	}
	var active int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM asrahan_pre_runs_567 WHERE character_id=? AND closed=0", role).Scan(&active); e != nil || active != 0 {
		return v, fmt.Errorf("asrahan pre active run already exists")
	}
	var seed [8]byte
	if _, e = rand.Read(seed[:]); e != nil {
		return v, e
	}
	plan, e := r.Plan(mode, week, int64(binary.LittleEndian.Uint64(seed[:])))
	if e != nil {
		return v, e
	}
	v = AsrahanPreState567{Plan: plan, Current: plan.Start, Status: "countdown", Ready: now.Add(time.Duration(r.StartSeconds) * time.Second).UnixMilli()}
	b, e := json.Marshal(v)
	if e != nil {
		return v, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO asrahan_pre_runs_567(character_id,run,period,source,payload) VALUES(?,?,?,?,?)", role, run, week, r.Source, string(b)); e != nil {
		return v, e
	}
	return v, tx.Commit()
}
func (s *Store) AsrahanPreStep567(ctx context.Context, account string, role int64, run, action string, beast uint32, to catalog.AsrahanPrePos567, mapID, monster uint32, currentFame uint32, r catalog.AsrahanPreRule567, now time.Time) (AsrahanPreState567, error) {
	var empty AsrahanPreState567
	if role <= 0 || run == "" {
		return empty, fmt.Errorf("invalid asrahan pre action")
	}
	if e := s.asrahanPreOpen567(ctx); e != nil {
		return empty, e
	}
	if action == "kill" {
		if e := s.OpenMail(ctx); e != nil {
			return empty, e
		}
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return empty, e
	}
	defer tx.Rollback()
	v, e := preStateRead567(ctx, tx, account, role, run, r)
	if e != nil {
		return empty, e
	}
	if v.Status == "succeeded" || v.Status == "failed" {
		return v, nil
	}
	if v.Admitted > 0 && now.UnixMilli() >= v.Deadline {
		v.Status = "failed"
		if e = preStateWrite567(ctx, tx, role, run, v); e != nil {
			return empty, e
		}
		return v, tx.Commit()
	}
	switch action {
	case "admit":
		if v.Status != "countdown" {
			return v, nil
		}
		if now.UnixMilli() < v.Ready {
			return empty, fmt.Errorf("asrahan pre countdown")
		}
		var lv int
		var tutorial int
		if e = tx.QueryRowContext(ctx, "SELECT c.level,coalesce(t.complete,0) FROM characters c LEFT JOIN tutorial_progress t ON t.character_id=c.id AND t.source=? WHERE c.id=? AND c.account=?", r.Source, role, account).Scan(&lv, &tutorial); e != nil || lv < r.Levels[v.Plan.Mode] || tutorial != 1 || currentFame < uint32(r.Fames[v.Plan.Mode]) {
			return empty, fmt.Errorf("asrahan pre admission state changed")
		}

		if catalog.AsrahanPreWeek567(now) != v.Plan.Week {
			return empty, fmt.Errorf("asrahan pre week changed before admission")
		}
		n, _, e := preCounts567(ctx, tx, role, v.Plan.Week)
		if e != nil || n >= r.WeeklyEntries {
			return empty, fmt.Errorf("asrahan pre weekly cap")
		}
		v.Status = "selecting"
		v.Admitted = now.UnixMilli()
		v.Deadline = now.Add(time.Duration(r.DeadlineSeconds) * time.Second).UnixMilli()
	case "select":
		if v.Status != "selecting" {
			return empty, fmt.Errorf("asrahan pre not selecting")
		}
		found := false
		for _, b := range v.Plan.Beasts {
			if b == beast {
				found = true
			}
		}
		if !found {
			return empty, fmt.Errorf("asrahan pre beast not offered")
		}
		v.Beast = beast
		v.Status = "fighting"
		v.Loaded = false
	case "load":
		expected, ok := r.MapAt(v.Plan, v.Current)
		if v.Status != "fighting" || !ok || expected != mapID {
			return empty, fmt.Errorf("invalid asrahan pre map load")
		}
		v.Loaded = true
	case "move":
		if v.Status != "fighting" || !v.Loaded || !r.Adjacent(v.Current, to) || to == r.Final && v.Defeated&(1<<4) == 0 {
			return empty, fmt.Errorf("asrahan pre movement rejected")
		}
		// Prior old scene cannot leave a still-live named room, even when graph
		// contains a valid door. Non-boss rooms are sourced empty traversal cells.
		for _, enc := range v.Plan.Encounters {
			if enc.Pos == v.Current && v.Defeated&(1<<enc.Memory) == 0 {
				return empty, fmt.Errorf("asrahan pre uncleared room")
			}
		}
		v.Current = to
		v.Loaded = false
	case "kill":
		if v.Status != "fighting" || !v.Loaded {
			return empty, fmt.Errorf("asrahan pre not fighting/loaded")
		}
		var found *catalog.AsrahanPreEncounter567
		for i := range v.Plan.Encounters {
			if v.Plan.Encounters[i].Pos == v.Current {
				found = &v.Plan.Encounters[i]
				break
			}
		}
		if found == nil || found.Map != mapID || found.Monster != monster || found.Final && v.Defeated&(1<<4) == 0 {
			return empty, fmt.Errorf("unexpected asrahan pre actor")
		}
		bit := uint8(1 << found.Memory)
		if v.Defeated&bit != 0 {
			return v, nil
		}
		v.Defeated |= bit
		if found.Final {
			v.Status = "succeeded"
			_, n, e := preCounts567(ctx, tx, role, v.Plan.Week)
			if e != nil {
				return empty, e
			}
			if n < r.WeeklyRewards {
				rng := mrand.New(mrand.NewSource(v.Plan.Seed ^ 0x505245))
				drawn, e := catalog.RollRaidRewards(r.Rewards[v.Plan.Mode], func(n uint64) uint64 { return uint64(rng.Int63n(int64(n))) })
				if e != nil {
					return empty, e
				}
				for _, d := range drawn {
					v.Awards = append(v.Awards, MailAttachment{Equipment: !d.Stackable, Template: d.Item, Count: d.Count, StackLimit: d.StackLimit, Kind: d.Kind, Durability: d.Durability})
				}
				v.Awards, e = conquestAttachments(v.Awards)
				if e != nil {
					return empty, e
				}
				for i, item := range v.Awards {
					payload, e := json.Marshal(MailAssets{Items: []MailAttachment{item}})
					if e != nil {
						return empty, e
					}
					var mailID int64
					e = tx.QueryRowContext(ctx, "INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'Asrahan','Asrahan pre clear reward',?,1,?) RETURNING id", role, now.Unix(), fmt.Sprintf("asrahan-pre:%d:%s:%d", role, run, i)).Scan(&mailID)
					if e != nil {
						return empty, e
					}
					if _, e = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", mailID, string(payload)); e != nil {
						return empty, e
					}
				}
				v.Awarded = true
			}
		}
	case "fail":
		v.Status = "failed"
	default:
		return empty, fmt.Errorf("unsupported asrahan pre action")
	}
	if e = preStateWrite567(ctx, tx, role, run, v); e != nil {
		return empty, e
	}
	return v, tx.Commit()
}
