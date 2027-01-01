package characters

import (
	"context"
	"crypto/rand"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"math/big"
	"time"
)

type AssaultStatus567 struct {
	Normal, Hidden, Weekday byte
	Day                     string
	Level                   uint32
}
type AssaultChoice567 struct {
	Status  AssaultStatus567
	Mission catalog.AssaultMission567
	Replay  bool
}

const assaultPreviewSchema567 = `CREATE TABLE IF NOT EXISTS assault_usage567(role INTEGER NOT NULL,day TEXT NOT NULL,normal INTEGER NOT NULL,hidden INTEGER NOT NULL,PRIMARY KEY(role,day));
CREATE TABLE IF NOT EXISTS assault_choices567(role INTEGER NOT NULL,day TEXT NOT NULL,source TEXT NOT NULL,request_key TEXT NOT NULL,root INTEGER NOT NULL,dungeon INTEGER NOT NULL,PRIMARY KEY(role,day,request_key));`

func assaultStatusTx567(ctx context.Context, tx *sql.Tx, role int64, p *catalog.AssaultPlan567, source string, pos Position, at time.Time) (AssaultStatus567, error) {
	var out AssaultStatus567
	if !p.Verified() || role <= 0 || at.IsZero() || source == "" || pos.Town != p.Town || pos.Area != p.Area {
		return out, fmt.Errorf("assault requires current Harlem gate")
	}
	if _, e := tx.ExecContext(ctx, assaultPreviewSchema567); e != nil {
		return out, e
	}
	var ok bool
	if e := tx.QueryRowContext(ctx, "SELECT level FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&out.Level); e != nil {
		return out, e
	}
	if out.Level < 95 {
		return out, fmt.Errorf("assault requires level 95")
	}
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tutorial_progress WHERE character_id=? AND source=? AND complete=1)", role, source).Scan(&ok); e != nil || !ok {
		return out, fmt.Errorf("assault tutorial gate")
	}
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM quests WHERE character_id=? AND quest_id=? AND source=? AND status='completed' AND remaining=0)", role, p.UnlockQuest, source).Scan(&ok); e != nil || !ok {
		return out, fmt.Errorf("assault unlock quest required")
	}
	out.Day, out.Weekday = catalog.AssaultDayKey567(at)
	// Existing legacy snapshot contains no Assault run or usage. If there is
	// old data in another save, preserve it until its exact legacy period is decoded.
	var has bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_special_dungeon_usage')").Scan(&has); e != nil {
		return out, e
	}
	if has {
		var prior int
		if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM legacy_special_dungeon_usage WHERE character_id=? AND content='assault'", role).Scan(&prior); e != nil || prior != 0 {
			return out, fmt.Errorf("legacy assault usage requires reconciliation")
		}
	}
	e := tx.QueryRowContext(ctx, "SELECT normal,hidden FROM assault_usage567 WHERE role=? AND day=?", role, out.Day).Scan(&out.Normal, &out.Hidden)
	if e == sql.ErrNoRows {
		e = nil
	}
	if e != nil || out.Normal > 3 || out.Hidden > 1 {
		return out, fmt.Errorf("invalid assault usage")
	}
	return out, nil
}
func (s *Store) AssaultStatus567(ctx context.Context, role int64, p *catalog.AssaultPlan567, source string, pos Position, at time.Time) (AssaultStatus567, error) {
	var out AssaultStatus567
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	out, e = assaultStatusTx567(ctx, tx, role, p, source, pos, at)
	if e != nil {
		return out, e
	}
	return out, tx.Commit()
}
func (s *Store) ChooseAssault567(ctx context.Context, role int64, p *catalog.AssaultPlan567, source string, pos Position, at time.Time, root uint32, key string) (AssaultChoice567, error) {
	var out AssaultChoice567
	if key == "" || len(key) > 240 {
		return out, fmt.Errorf("invalid assault selection key")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	out.Status, e = assaultStatusTx567(ctx, tx, role, p, source, pos, at)
	if e != nil {
		return out, e
	}
	opts := p.Available(out.Status.Weekday, root, out.Status.Normal, out.Status.Hidden, out.Status.Level)
	if len(opts) == 0 {
		return out, fmt.Errorf("assault root unavailable today")
	}
	var savedRoot, id uint32
	var fp string
	e = tx.QueryRowContext(ctx, "SELECT root,dungeon,source FROM assault_choices567 WHERE role=? AND day=? AND request_key=?", role, out.Status.Day, key).Scan(&savedRoot, &id, &fp)
	if e == nil {
		if savedRoot != root || fp != p.Source {
			return out, fmt.Errorf("assault selection replay conflict")
		}
		for _, v := range opts {
			if v.Dungeon == id {
				out.Mission = v
				out.Replay = true
				return out, tx.Commit()
			}
		}
		return out, fmt.Errorf("assault selection no longer available")
	}
	if e != sql.ErrNoRows {
		return out, e
	}
	ix, e := rand.Int(rand.Reader, big.NewInt(int64(len(opts))))
	if e != nil {
		return out, e
	}
	out.Mission = opts[ix.Int64()]
	if _, e = tx.ExecContext(ctx, "INSERT INTO assault_choices567 VALUES(?,?,?,?,?,?)", role, out.Status.Day, p.Source, key, root, out.Mission.Dungeon); e != nil {
		return out, e
	}
	// Selection is not admission: no ticket, fatigue, clear counter or reward changes.
	return out, tx.Commit()
}
