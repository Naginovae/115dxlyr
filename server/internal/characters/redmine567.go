package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"slices"
	"time"
)

type RedMineTeamMember567 struct {
	ID   int64
	Fame uint32
}
type RedMineTier567 struct {
	Members                         [4]int64
	Run                             string
	Started, Deadline, StageStarted time.Time
	Stage, Active, Coins            uint32
	Alive                           [4]bool
	Times                           [4]uint32
	Killed                          []uint32
	Retreated                       bool
}
type RedMinePouch567 struct {
	Tier, Stage uint32
	Bag         uint32
	Claimed     bool
}
type RedMineWeekState567 struct {
	Week               int64
	Preset             int
	Tiers              [3]RedMineTier567
	Pouches            []RedMinePouch567
	Claims, BindRemain uint32
}

func redMineAccount567(ctx context.Context, tx *sql.Tx, role int64) (string, error) {
	var a string
	e := tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=?", role).Scan(&a)
	if e != nil || a == "" {
		return "", fmt.Errorf("red mine account unavailable")
	}
	return a, nil
}
func redMineLoad567(ctx context.Context, tx *sql.Tx, a string, now time.Time) (RedMineWeekState567, error) {
	week, preset := catalog.RedMineWeek567(now)
	s := RedMineWeekState567{Week: week, Preset: preset}
	_, e := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS redmine_week567(account TEXT NOT NULL,week INTEGER NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(account,week))")
	if e != nil {
		return s, e
	}
	var b string
	e = tx.QueryRowContext(ctx, "SELECT payload FROM redmine_week567 WHERE account=? AND week=?", a, week).Scan(&b)
	if e == sql.ErrNoRows {
		return s, nil
	}
	if e != nil {
		return s, e
	}
	e = json.Unmarshal([]byte(b), &s)
	if e != nil || s.Week != week || s.Preset != preset {
		return s, fmt.Errorf("red mine week snapshot mismatch")
	}
	return s, nil
}
func redMinePersist567(ctx context.Context, tx *sql.Tx, a string, s RedMineWeekState567) error {
	b, e := json.Marshal(s)
	if e != nil {
		return e
	}
	_, e = tx.ExecContext(ctx, "INSERT INTO redmine_week567 VALUES(?,?,?) ON CONFLICT(account,week) DO UPDATE SET payload=excluded.payload", a, s.Week, string(b))
	return e
}
func (s *Store) RedMineWeek567(ctx context.Context, role int64, now time.Time) (RedMineWeekState567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return RedMineWeekState567{}, e
	}
	defer tx.Rollback()
	a, e := redMineAccount567(ctx, tx, role)
	if e != nil {
		return RedMineWeekState567{}, e
	}
	state, e := redMineLoad567(ctx, tx, a, now)
	if e != nil {
		return state, e
	}
	return state, tx.Commit()
}
func (s *Store) RedMineForm567(ctx context.Context, role int64, tier uint32, team [4]RedMineTeamMember567, rules *catalog.RedMineRules567, now time.Time) (RedMineWeekState567, error) {
	var state RedMineWeekState567
	if rules == nil || tier >= 3 {
		return state, fmt.Errorf("red mine invalid difficulty")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return state, e
	}
	defer tx.Rollback()
	a, e := redMineAccount567(ctx, tx, role)
	if e != nil {
		return state, e
	}
	state, e = redMineLoad567(ctx, tx, a, now)
	if e != nil {
		return state, e
	}
	t := &state.Tiers[tier]
	if t.Run != "" || t.Stage != 0 {
		return state, fmt.Errorf("red mine roster locked after admission")
	}
	seen := map[int64]bool{}
	var ids [4]int64
	var sum uint64
	for i, m := range team {
		var lv, aw uint32
		if seen[m.ID] || m.ID <= 0 || m.Fame < rules.Fame[0] {
			return state, fmt.Errorf("red mine individual admission")
		}
		if e = tx.QueryRowContext(ctx, "SELECT level,awakening FROM characters WHERE account=? AND id=?", a, m.ID).Scan(&lv, &aw); e != nil || lv < rules.Level || aw < 3 {
			return state, fmt.Errorf("red mine member ownership/level/awakening")
		}
		for j, x := range state.Tiers {
			if j != int(tier) && slices.Contains(x.Members[:], m.ID) {
				return state, fmt.Errorf("red mine character already assigned to another tier")
			}
		}
		seen[m.ID] = true
		ids[i] = m.ID
		sum += uint64(m.Fame)
	}
	if sum/4 < uint64(rules.Fame[tier]) {
		return state, fmt.Errorf("red mine team average fame")
	}
	t.Members = ids
	if e = redMinePersist567(ctx, tx, a, state); e != nil {
		return state, e
	}
	return state, tx.Commit()
}
func (s *Store) RedMineStart567(ctx context.Context, role int64, tier uint32, run string, rules *catalog.RedMineRules567, now time.Time) (RedMineWeekState567, error) {
	var state RedMineWeekState567
	if rules == nil || tier >= 3 || run == "" || now.IsZero() {
		return state, fmt.Errorf("red mine start arguments")
	}
	local := now.In(time.FixedZone("CN", 8*3600))
	if local.Weekday() == time.Thursday && local.Hour() == 5 && local.Minute() >= 30 {
		return state, fmt.Errorf("red mine weekly reset admission lock")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return state, e
	}
	defer tx.Rollback()
	a, e := redMineAccount567(ctx, tx, role)
	if e != nil {
		return state, e
	}
	state, e = redMineLoad567(ctx, tx, a, now)
	if e != nil {
		return state, e
	}
	t := &state.Tiers[tier]
	if t.Run == run {
		return state, nil
	}
	if t.Stage >= 4 || t.Run != "" && !t.Retreated {
		return state, fmt.Errorf("red mine active or completed tier")
	}
	for i, x := range state.Tiers {
		if i != int(tier) && x.Run != "" && !x.Retreated && x.Stage < 4 {
			return state, fmt.Errorf("red mine account already in a run")
		}
	}
	for _, id := range t.Members {
		var ok bool
		if id <= 0 || tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM characters WHERE account=? AND id=? AND level>=? AND awakening>=3)", a, id, rules.Level).Scan(&ok) != nil || !ok {
			return state, fmt.Errorf("red mine roster no longer eligible")
		}
	}
	// A retreat/reconnect never restores the original weekly timer or previously granted pouches.
	if t.Started.IsZero() {
		t.Started = now
		t.Deadline = now.Add(time.Duration(rules.Seconds) * time.Second)
		t.Coins = rules.Coins
	}
	if !now.Before(t.Deadline) {
		return state, fmt.Errorf("red mine weekly run expired")
	}
	t.Run = run
	t.Retreated = false
	t.StageStarted = now
	t.Active = 0
	t.Alive = [4]bool{true, true, true, true}
	t.Killed = nil
	if e = redMinePersist567(ctx, tx, a, state); e != nil {
		return state, e
	}
	return state, tx.Commit()
}

// RedMineBossDeath567 is a server-scene hook only. Do not invoke from C2321's untrusted elapsed report.
func (s *Store) RedMineBossDeath567(ctx context.Context, role int64, tier uint32, run string, expectedStage, dungeon, mapID, row, template uint32, rules *catalog.RedMineRules567, now time.Time) (RedMineWeekState567, error) {
	var state RedMineWeekState567
	if rules == nil || tier >= 3 || expectedStage >= 4 {
		return state, fmt.Errorf("red mine invalid death arguments")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return state, e
	}
	defer tx.Rollback()
	a, e := redMineAccount567(ctx, tx, role)
	if e != nil {
		return state, e
	}
	state, e = redMineLoad567(ctx, tx, a, now)
	if e != nil {
		return state, e
	}
	t := &state.Tiers[tier]
	if t.Run != run || run == "" || t.Retreated || !now.Before(t.Deadline) || now.Before(t.StageStarted) {
		return state, fmt.Errorf("red mine stale stage")
	}
	if expectedStage < t.Stage {
		return state, nil
	}
	if expectedStage != t.Stage {
		return state, fmt.Errorf("red mine stage sequence")
	}
	route := rules.Presets[state.Preset][tier][expectedStage]
	d := rules.Dungeons[route.Dungeon]
	if dungeon != d.ID || mapID != d.ClearMap {
		return state, fmt.Errorf("red mine non-objective map")
	}
	var bossRows []uint32
	matched := false
	for _, room := range d.Rooms {
		if room.ID != mapID {
			continue
		}
		bossRows = room.BossFocusRows
		for _, m := range room.Monsters {
			if m.Row == row && m.Template == template && slices.Contains(bossRows, row) {
				matched = true
			}
		}
	}
	if !matched || len(bossRows) == 0 {
		return state, fmt.Errorf("red mine non-objective actor")
	}
	if slices.Contains(t.Killed, row) {
		return state, nil
	}
	t.Killed = append(t.Killed, row)
	if len(t.Killed) == len(bossRows) {
		t.Times[t.Stage] = uint32(max(1, now.Sub(t.StageStarted).Milliseconds()))
		state.Pouches = append(state.Pouches, RedMinePouch567{Tier: tier, Stage: t.Stage, Bag: route.Bag})
		t.Stage++
		t.Run = ""
		t.Killed = nil
		t.StageStarted = time.Time{}
		if t.Stage == 4 {
			state.BindRemain = min(rules.MaxBind, max(state.BindRemain, rules.BindChance[tier]))
		}
	}
	if e = redMinePersist567(ctx, tx, a, state); e != nil {
		return state, e
	}
	return state, tx.Commit()
}
func (s *Store) RedMineRetreat567(ctx context.Context, role int64, tier uint32, run string, now time.Time) (RedMineWeekState567, error) {
	var state RedMineWeekState567
	if tier >= 3 {
		return state, fmt.Errorf("red mine invalid tier")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return state, e
	}
	defer tx.Rollback()
	a, e := redMineAccount567(ctx, tx, role)
	if e != nil {
		return state, e
	}
	state, e = redMineLoad567(ctx, tx, a, now)
	if e != nil {
		return state, e
	}
	t := &state.Tiers[tier]
	if run == "" || t.Run != run {
		return state, fmt.Errorf("red mine stale retreat")
	}
	t.Retreated = true
	if e = redMinePersist567(ctx, tx, a, state); e != nil {
		return state, e
	}
	return state, tx.Commit()
}

// Claim takes only earned source-backed stage bags, not caller-supplied item IDs.
// All mail attachments and the selected pouch receipts commit in the same transaction.
func (s *Store) RedMineClaim567(ctx context.Context, role int64, indices []uint32, rules *catalog.RedMineRules567, now time.Time) (RedMineWeekState567, error) {
	var state RedMineWeekState567
	if rules == nil || len(indices) == 0 || uint32(len(indices)) > rules.MaxClaims {
		return state, fmt.Errorf("red mine claim selection")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return state, e
	}
	defer tx.Rollback()
	a, e := redMineAccount567(ctx, tx, role)
	if e != nil {
		return state, e
	}
	state, e = redMineLoad567(ctx, tx, a, now)
	if e != nil {
		return state, e
	}
	seen := map[uint32]bool{}
	if state.Claims+uint32(len(indices)) > rules.MaxClaims {
		return state, fmt.Errorf("red mine weekly claim quota")
	}
	for _, i := range indices {
		if seen[i] || int(i) >= len(state.Pouches) {
			return state, fmt.Errorf("red mine invalid pouch index")
		}
		seen[i] = true
		p := state.Pouches[i]
		if p.Claimed || p.Tier >= 3 || p.Stage >= 4 || rules.Presets[state.Preset][p.Tier][p.Stage].Bag != p.Bag || rules.RewardDefinitions[p.Bag].Path == "" {
			return state, fmt.Errorf("red mine unavailable pouch")
		}
	}
	for _, i := range indices {
		p := &state.Pouches[i]
		key := fmt.Sprintf("redmine567:%s:%d:%d:%d", a, state.Week, p.Tier, p.Stage)
		payload, e := json.Marshal(MailAssets{Items: []MailAttachment{{Template: p.Bag, Count: 1, Kind: "[booster]"}}})
		if e != nil {
			return state, e
		}
		var id int64
		if e = tx.QueryRowContext(ctx, "INSERT INTO mail_text_v106(sender_id,recipient_id,sender_name,body,created,state,request_key) VALUES(0,?,'Red Mine','Red Mine stage reward',?,1,?) RETURNING id", role, now.Unix(), key).Scan(&id); e != nil {
			return state, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO mail_assets_v109(mail_id,payload) VALUES(?,?)", id, string(payload)); e != nil {
			return state, e
		}
		p.Claimed = true
		state.Claims++
	}
	if e = redMinePersist567(ctx, tx, a, state); e != nil {
		return state, e
	}
	return state, tx.Commit()
}
