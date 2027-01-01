package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"time"
)

const (
	EmberPreparing567 = 1
	EmberFighting567  = 2
	EmberSucceeded567 = 3
	EmberFailed567    = 5
)

type EmberRun567 struct {
	ID, Period                                                      string
	Role                                                            int64
	Route                                                           catalog.EmberRoute567
	Phase                                                           byte
	Stage, ClearCount                                               int
	Started, Ready, Deadline, MoveDue, CardDue, DisconnectDue       time.Time
	Retreated, AwaitMove, PendingBonus, HasCards, Rerolled, Claimed bool
	Selected                                                        [6]int16
	Candidates                                                      [3]uint32
	UI                                                              int32
}

func (r EmberRun567) activeID() uint32 {
	n := r.Stage
	if r.AwaitMove {
		n--
	}
	if n < 0 || n >= len(r.Route.Dungeons) {
		return 0
	}
	return r.Route.Dungeons[n]
}
func (r EmberRun567) selectedIDs() []uint32 {
	v := []uint32{}
	for _, n := range r.Selected {
		if n >= 0 {
			v = append(v, uint32(n))
		}
	}
	return v
}
func (r *EmberRun567) autoPick() {
	if r.HasCards {
		r.Selected[r.Stage] = int16(r.Candidates[0])
		r.HasCards = false
		r.CardDue = time.Time{}
		r.UI = 0
	}
}
func (r *EmberRun567) transition(rules *catalog.EmberRules567, now time.Time) error {
	if r.Stage+1 >= len(r.Route.Dungeons) {
		return fmt.Errorf("ember no next stage")
	}
	r.Stage++
	a, e := rules.RollCards(r.selectedIDs(), nil)
	if e != nil {
		return e
	}
	r.Candidates = a
	r.HasCards = true
	r.Rerolled = false
	r.AwaitMove = true
	r.MoveDue = now.Add(10 * time.Second)
	r.UI = 3
	r.PendingBonus = false
	r.CardDue = time.Time{}
	return nil
}
func (r *EmberRun567) move(now time.Time) {
	r.AwaitMove = false
	r.MoveDue = time.Time{}
	if r.HasCards {
		r.CardDue = now.Add(35 * time.Second)
	}
}
func (r *EmberRun567) tick(rules *catalog.EmberRules567, now time.Time) error {
	if r.Phase == EmberPreparing567 && !now.Before(r.Ready) {
		r.Phase = EmberFighting567
	}
	if r.Phase != EmberFighting567 {
		return nil
	}
	if !now.Before(r.Deadline) || !r.DisconnectDue.IsZero() && !now.Before(r.DisconnectDue) {
		r.Phase = EmberFailed567
		r.HasCards = false
		r.UI = 0
		return nil
	}
	if r.AwaitMove && !now.Before(r.MoveDue) {
		r.move(now)
	}
	if r.HasCards && !r.AwaitMove && !r.CardDue.IsZero() && !now.Before(r.CardDue) {
		r.autoPick()
		if r.PendingBonus {
			return r.transition(rules, now)
		}
	}
	return nil
}
func emberSchema567(ctx context.Context, tx *sql.Tx) error {
	for _, q := range []string{`CREATE TABLE IF NOT EXISTS ember_runs567(character_id INTEGER NOT NULL,run TEXT NOT NULL,period TEXT NOT NULL,active INTEGER NOT NULL,payload TEXT NOT NULL,PRIMARY KEY(character_id,run))`, `CREATE UNIQUE INDEX IF NOT EXISTS ember_run_active567 ON ember_runs567(character_id) WHERE active=1`} {
		if _, e := tx.ExecContext(ctx, q); e != nil {
			return e
		}
	}
	return nil
}
func emberPeriod567(now time.Time) string {
	t := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	return t.AddDate(0, 0, -((int(t.Weekday()-time.Thursday) + 7) % 7)).Format("2006-01-02")
}
func (s *Store) BeginEmber567(ctx context.Context, role int64, run string, rules *catalog.EmberRules567, now time.Time) (EmberRun567, error) {
	var out EmberRun567
	if run == "" || rules == nil || rules.Weekly != 3 || now.IsZero() {
		return out, fmt.Errorf("ember invalid admission")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = emberSchema567(ctx, tx); e != nil {
		return out, e
	}
	var raw string
	e = tx.QueryRowContext(ctx, "SELECT payload FROM ember_runs567 WHERE character_id=? AND run=?", role, run).Scan(&raw)
	if e == nil {
		e = json.Unmarshal([]byte(raw), &out)
		return out, e
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	var n int
	period := emberPeriod567(now)
	e = tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM ember_runs567 WHERE character_id=c.id AND period=?) FROM characters c WHERE c.id=? AND account='local-stage1'`, period, role).Scan(&n)
	if e != nil {
		return out, e
	}
	if n >= int(rules.Weekly) {
		return out, fmt.Errorf("ember weekly entry exhausted")
	}
	out = EmberRun567{ID: run, Role: role, Period: period, Route: rules.RollRoute(), Phase: EmberPreparing567, Started: now, Ready: now.Add(3 * time.Second), Deadline: now.Add(1803 * time.Second)}
	for i := range out.Selected {
		out.Selected[i] = -1
	}
	if len(out.Route.Dungeons) < 4 {
		return out, fmt.Errorf("ember empty route")
	}
	b, e := json.Marshal(out)
	if e != nil {
		return out, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO ember_runs567 VALUES(?,?,?,1,?)", role, run, period, string(b)); e != nil {
		return out, e
	}
	return out, tx.Commit()
}
func (s *Store) EmberUpdate567(ctx context.Context, role int64, run string, rules *catalog.EmberRules567, action string, dungeon, monster uint32, slot byte, card uint32, now time.Time) (EmberRun567, error) {
	var r EmberRun567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return r, e
	}
	defer tx.Rollback()
	var raw string
	e = tx.QueryRowContext(ctx, "SELECT payload FROM ember_runs567 WHERE character_id=? AND run=?", role, run).Scan(&raw)
	if e != nil {
		return r, e
	}
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return r, e
	}
	if e = r.tick(rules, now); e != nil {
		return r, e
	}
	if action != "tick" && r.Phase != EmberFighting567 && !((action == "retreat" || action == "disconnect" || action == "fail" || action == "resume") && r.Phase == EmberPreparing567) {
		return r, fmt.Errorf("ember inactive")
	}
	switch action {
	case "tick":
	case "move":
		if !r.AwaitMove || r.Retreated || dungeon != r.Route.Dungeons[r.Stage] {
			return r, fmt.Errorf("ember unverified move")
		}
		r.move(now)
	case "kill":
		id := r.activeID()
		d, ok := rules.Stages[id]
		if r.AwaitMove || r.Retreated || r.PendingBonus || !ok || dungeon != id || len(d.Rooms) != 1 || d.Rooms[0].Monsters[0].Template != monster {
			return r, fmt.Errorf("ember unverified stage kill")
		}
		r.ClearCount++
		if r.Stage+1 == len(r.Route.Dungeons) {
			r.autoPick()
			r.Phase = EmberSucceeded567
			r.UI = 0
		} else if id == r.Route.Bonus && r.HasCards {
			r.PendingBonus = true
			if r.CardDue.IsZero() {
				r.CardDue = now.Add(35 * time.Second)
			}
		} else {
			r.autoPick()
			if e = r.transition(rules, now); e != nil {
				return r, e
			}
		}
	case "pick":
		valid := slot < 3 && r.Candidates[slot] == card || slot >= 3 && (r.Candidates[0] == card || r.Candidates[1] == card || r.Candidates[2] == card)
		if r.AwaitMove || r.Retreated || !r.HasCards || !valid {
			return r, fmt.Errorf("ember card not offered")
		}
		r.Selected[r.Stage] = int16(card)
		r.HasCards = false
		r.CardDue = time.Time{}
		r.UI = 0
		if r.PendingBonus {
			if e = r.transition(rules, now); e != nil {
				return r, e
			}
		}
	case "reroll":
		if r.AwaitMove || r.Retreated || !r.HasCards || r.Rerolled {
			return r, fmt.Errorf("ember reroll exhausted")
		}
		a, e := rules.RollCards(r.selectedIDs(), r.Candidates[:])
		if e != nil {
			return r, e
		}
		r.Candidates = a
		r.Rerolled = true
		r.UI = 2
	case "ui":
		if r.AwaitMove || r.Retreated {
			return r, fmt.Errorf("ember card UI invalid")
		}
		r.UI = 0
	case "disconnect":
		r.Retreated = true
		r.DisconnectDue = now.Add(300 * time.Second)
	case "retreat":
		r.Retreated = true
	case "resume":
		if !r.Retreated {
			return r, fmt.Errorf("ember not retreated")
		}
		r.Retreated = false
		r.DisconnectDue = time.Time{}
	case "fail":
		r.Phase = EmberFailed567
		r.UI = 0
		r.HasCards = false
	default:
		return r, fmt.Errorf("ember unsupported action")
	}
	b, e := json.Marshal(r)
	if e != nil {
		return r, e
	}
	active := r.Phase == EmberPreparing567 || r.Phase == EmberFighting567
	if _, e = tx.ExecContext(ctx, "UPDATE ember_runs567 SET payload=?,active=? WHERE character_id=? AND run=?", string(b), active, role, run); e != nil {
		return r, e
	}
	return r, tx.Commit()
}

// Reward receipt only for a completely cleared, source-matching route. The
// actual locker/booster and waste item are preserved, not flattened or invented.
func (s *Store) EmberClaim567(ctx context.Context, role int64, run string, rules *catalog.EmberRules567) ([]Item, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	var raw string
	var r EmberRun567
	e = tx.QueryRowContext(ctx, "SELECT payload FROM ember_runs567 WHERE character_id=? AND run=?", role, run).Scan(&raw)
	if e != nil {
		return nil, e
	}
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return nil, e
	}
	if r.Phase != EmberSucceeded567 || r.ClearCount != len(r.Route.Dungeons) {
		return nil, fmt.Errorf("ember unverified clear")
	}
	if r.Claimed {
		return nil, nil
	}
	used, e := usedBagSlots(ctx, tx, role)
	if e != nil {
		return nil, e
	}
	count := uint32(1)
	if r.Route.Bonus != 0 {
		count = 2
	}
	var items []Item
	for _, x := range []struct{ id, count uint32 }{{rules.Booster, count}, {rules.Currency, 1}} {
		v, e := placeStackable(ctx, tx, role, x.id, x.count, catalog.DefaultStackLimit, 65, 120, used)
		if e != nil {
			return nil, e
		}
		items = append(items, v)
	}
	r.Claimed = true
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE ember_runs567 SET payload=? WHERE character_id=? AND run=?", string(b), role, run); e != nil {
		return nil, e
	}
	return items, tx.Commit()
}

func (s *Store) EmberRemaining567(ctx context.Context, role int64, rules *catalog.EmberRules567, now time.Time) (byte, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = emberSchema567(ctx, tx); e != nil {
		return 0, e
	}
	var n int
	e = tx.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM ember_runs567 WHERE character_id=c.id AND period=?) FROM characters c WHERE c.id=? AND account='local-stage1'`, emberPeriod567(now), role).Scan(&n)
	if e != nil {
		return 0, e
	}
	return byte(max(0, int(rules.Weekly)-n)), tx.Commit()
}
func (s *Store) EmberActive567(ctx context.Context, role int64, rules *catalog.EmberRules567, now time.Time) (*EmberRun567, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = emberSchema567(ctx, tx); e != nil {
		return nil, e
	}
	var raw string
	e = tx.QueryRowContext(ctx, "SELECT payload FROM ember_runs567 WHERE character_id=? AND active=1", role).Scan(&raw)
	if e == sql.ErrNoRows {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	var r EmberRun567
	if e = json.Unmarshal([]byte(raw), &r); e != nil {
		return nil, e
	}
	if e = r.tick(rules, now); e != nil {
		return nil, e
	}
	b, e := json.Marshal(r)
	if e != nil {
		return nil, e
	}
	if _, e = tx.ExecContext(ctx, "UPDATE ember_runs567 SET payload=?,active=? WHERE character_id=? AND run=?", string(b), r.Phase == EmberPreparing567 || r.Phase == EmberFighting567, role, r.ID); e != nil {
		return nil, e
	}
	if e = tx.Commit(); e != nil {
		return nil, e
	}
	if r.Phase == EmberFailed567 {
		return nil, nil
	}
	return &r, nil
}

// Recover only already-committed successful runs. Interrupted claims roll back
// independently, and recovery never creates a clear or consumes a weekly entry.
func (s *Store) RecoverEmber567(ctx context.Context, role int64, rules *catalog.EmberRules567) (int, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = emberSchema567(ctx, tx); e != nil {
		return 0, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT payload FROM ember_runs567 WHERE character_id=? AND active=0", role)
	if e != nil {
		return 0, e
	}
	var todo []string
	for rows.Next() {
		var raw string
		var r EmberRun567
		if e = rows.Scan(&raw); e != nil {
			rows.Close()
			return 0, e
		}
		if e = json.Unmarshal([]byte(raw), &r); e != nil {
			rows.Close()
			return 0, e
		}
		if r.Phase == EmberSucceeded567 && !r.Claimed && r.ClearCount == len(r.Route.Dungeons) {
			todo = append(todo, r.ID)
		}
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, e
	}
	if e = tx.Commit(); e != nil {
		return 0, e
	}
	n := 0
	for _, id := range todo {
		items, e := s.EmberClaim567(ctx, role, id, rules)
		if e != nil {
			return n, e
		}
		if len(items) > 0 {
			n++
		}
	}
	return n, nil
}
