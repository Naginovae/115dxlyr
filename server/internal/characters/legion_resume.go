package characters

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// LegionResume belongs to a single paid solo run. ChannelType alone does
// not identify the user's channel, and Forest normal and hard share a town.
type LegionResume struct {
	Role              int64
	Server, Channel   byte
	ChannelType       uint32
	Content           uint16
	Run, Week, Source string
	Expires           time.Time
	Version           int64
	State             []byte
}

var ErrLegionResumeConflict = errors.New("军团记录已失效或已在其他连接恢复。")

const createLegionResume = `CREATE TABLE IF NOT EXISTS legion_resume(
 character_id INTEGER NOT NULL, server INTEGER NOT NULL, channel INTEGER NOT NULL, channel_type INTEGER NOT NULL,
 content INTEGER NOT NULL, run TEXT NOT NULL, week TEXT NOT NULL, source TEXT NOT NULL,
 expires_ns INTEGER NOT NULL, version INTEGER NOT NULL, state BLOB NOT NULL,
 PRIMARY KEY(character_id,server,channel,channel_type), UNIQUE(character_id,run))`

func (r LegionResume) valid() bool {
	return r.Role > 0 && r.Content >= 101 && r.Content <= 107 && r.Run != "" && r.Week != "" &&
		r.Source != "" && !r.Expires.IsZero() && len(r.State) > 0 && len(r.State) <= 16*1024 && r.Version > 0
}

// reserve runs in the same transaction that creates the paid attempt,
// spends fatigue, and consumes any required materials. Never infer a
// checkpoint from the older admission ledger alone.
func (r LegionResume) reserve(ctx context.Context, tx *sql.Tx, role int64, run string, content uint16, week string) error {
	if !r.valid() || r.Role != role || r.Content != content || r.Week != week || r.Run != run || r.Version != 1 {
		return fmt.Errorf("invalid initial legion checkpoint")
	}
	if _, err := tx.ExecContext(ctx, createLegionResume); err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO legion_resume
 (character_id,server,channel,channel_type,content,run,week,source,expires_ns,version,state)
 VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
		role, r.Server, r.Channel, r.ChannelType, content, run, week, r.Source, r.Expires.UnixNano(), r.Version, r.State)
	return legionUpdated(res, err)
}

func legionUpdated(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return ErrLegionResumeConflict
	}
	return err
}

// ClaimLegionResume fences out a late save/disconnect from the old connection
// before reconstructing any party state. A normal channel, a different PVF
// or a different role cannot acquire a saved run. Return the zero value
// when no paid, unfinished run is available.
func (s *Store) ClaimLegionResume(ctx context.Context, role int64, server, channel byte, channelType uint32, week, source string, now time.Time) (LegionResume, error) {
	var r LegionResume
	if role <= 0 || week == "" || source == "" || now.IsZero() {
		return r, fmt.Errorf("invalid legion resume identity")
	}
	// Older saves contain no checkpoints. Don't create gameplay/quest
	// tables, change admission counts, or try to repair them on login.
	var exists bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legion_resume')`).Scan(&exists); err != nil || !exists {
		return r, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return r, err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `DELETE FROM legion_resume WHERE character_id=? AND (expires_ns<=? OR week<>?)`, role, now.UnixNano(), week); err != nil {
		return r, err
	}
	var expires int64
	err = tx.QueryRowContext(ctx, `UPDATE legion_resume SET version=version+1
 WHERE character_id=? AND server=? AND channel=? AND channel_type=? AND source=?
 RETURNING content,run,expires_ns,version,state`, role, server, channel, channelType, source).
		Scan(&r.Content, &r.Run, &expires, &r.Version, &r.State)
	if err == sql.ErrNoRows {
		return LegionResume{}, tx.Commit()
	}
	if err != nil {
		return LegionResume{}, err
	}
	r.Role, r.Server, r.Channel, r.ChannelType = role, server, channel, channelType
	r.Week, r.Source, r.Expires = week, source, time.Unix(0, expires)
	var paid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM legion_entries e
 JOIN characters c ON c.id=e.character_id AND c.account='local-stage1'
 JOIN fatigue_events f ON f.character_id=e.character_id AND f.event_key=?
 WHERE e.character_id=? AND e.run=? AND e.content=? AND e.week=?)`,
		fmt.Sprintf("dungeon-entry:%d:%s", role, r.Run), role, r.Run, r.Content, week).Scan(&paid)
	if err != nil {
		return LegionResume{}, err
	}
	// A crash can happen after the reward or quest receipt commits and
	// before the session retires its checkpoint. Both ledgers are lazy.
	for _, table := range []string{"solo_clear_rewards", "legion_quest_clears"} {
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name=?)`, table).Scan(&exists); err != nil {
			return LegionResume{}, err
		}
		if exists {
			var done bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+` WHERE character_id=? AND run=?)`, role, r.Run).Scan(&done); err != nil {
				return LegionResume{}, err
			}
			if done {
				paid = false
				break
			}
		}
	}
	if !paid || !r.valid() {
		if _, err = tx.ExecContext(ctx, `DELETE FROM legion_resume WHERE character_id=? AND run=?`, role, r.Run); err != nil {
			return LegionResume{}, err
		}
		return LegionResume{}, tx.Commit()
	}
	return r, tx.Commit()
}

func (s *Store) SaveLegionResume(ctx context.Context, r *LegionResume) error {
	if r == nil || !r.valid() {
		return fmt.Errorf("invalid legion checkpoint")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE legion_resume SET state=?,expires_ns=?,version=version+1
 WHERE character_id=? AND run=? AND version=? AND content=? AND week=? AND source=?
 AND server=? AND channel=? AND channel_type=?`, r.State, r.Expires.UnixNano(), r.Role, r.Run, r.Version,
		r.Content, r.Week, r.Source, r.Server, r.Channel, r.ChannelType)
	if err = legionUpdated(res, err); err != nil {
		return err
	}
	r.Version++
	return nil
}

func (s *Store) FinishLegionResume(ctx context.Context, r LegionResume) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM legion_resume WHERE character_id=? AND run=? AND version=?
 AND content=? AND week=? AND source=? AND server=? AND channel=? AND channel_type=?`,
		r.Role, r.Run, r.Version, r.Content, r.Week, r.Source, r.Server, r.Channel, r.ChannelType)
	return legionUpdated(res, err)
}
