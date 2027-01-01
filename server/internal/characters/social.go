package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"time"
)

type SocialIdentity struct {
	Role    Role
	Account string
}
type SocialFriend struct {
	Peer               SocialIdentity
	Accepted, Outgoing bool
	Expires            int64
}

func (s *Store) SocialIdentity(ctx context.Context, role int64) (SocialIdentity, error) {
	var v SocialIdentity
	row := s.db.QueryRowContext(ctx, rosterSelect+" AND c.id=?", role)
	r, e := scanRosterRole(row)
	if e != nil {
		return v, e
	}
	v.Role = r
	e = s.db.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&v.Account)
	return v, e
}

const socialSchema = `CREATE TABLE IF NOT EXISTS native_social_friend(lo INTEGER NOT NULL,hi INTEGER NOT NULL,sender INTEGER NOT NULL,accepted INTEGER NOT NULL,expires INTEGER NOT NULL,PRIMARY KEY(lo,hi),CHECK(lo<hi));
CREATE TABLE IF NOT EXISTS native_social_receipt(role INTEGER NOT NULL,op_key TEXT NOT NULL,hash BLOB NOT NULL,PRIMARY KEY(role,op_key));`

func (s *Store) OpenSocial(ctx context.Context) error {
	_, e := s.db.ExecContext(ctx, socialSchema)
	return e
}
func (s *Store) SocialFriendAction(ctx context.Context, role, peer int64, op uint16, key string, identity []byte, now time.Time) error {
	if role <= 0 || peer <= 0 || role == peer || key == "" || len(key) > 160 || len(identity) == 0 {
		return fmt.Errorf("invalid friend operation")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM characters WHERE id IN (?,?) AND account='local-stage1'", role, peer).Scan(&n); e != nil || n != 2 {
		return fmt.Errorf("friend identity unavailable")
	}
	h := sha256.Sum256(identity)
	var old []byte
	e = tx.QueryRowContext(ctx, "SELECT hash FROM native_social_receipt WHERE role=? AND op_key=?", role, key).Scan(&old)
	if e == nil {
		if bytes.Equal(old, h[:]) {
			return nil
		}
		return fmt.Errorf("friend replay conflict")
	}
	if e != sql.ErrNoRows {
		return e
	}
	lo, hi := min(role, peer), max(role, peer)
	var sender int64
	var accepted bool
	var exp int64
	e = tx.QueryRowContext(ctx, "SELECT sender,accepted,expires FROM native_social_friend WHERE lo=? AND hi=?", lo, hi).Scan(&sender, &accepted, &exp)
	exists := e == nil
	if e != nil && e != sql.ErrNoRows {
		return e
	}
	if exists && !accepted && exp <= now.Unix() {
		if _, e = tx.ExecContext(ctx, "DELETE FROM native_social_friend WHERE lo=? AND hi=?", lo, hi); e != nil {
			return e
		}
		exists = false
	}
	switch op {
	case 1431:
		if !exists {
			_, e = tx.ExecContext(ctx, "INSERT INTO native_social_friend VALUES(?,?,?,0,?)", lo, hi, role, now.Add(7*24*time.Hour).Unix())
		} else if !accepted && sender != role {
			return fmt.Errorf("incoming friend request requires acceptance")
		}
	case 1432:
		if !exists || accepted || sender != peer {
			return fmt.Errorf("no incoming friend request")
		}
		_, e = tx.ExecContext(ctx, "UPDATE native_social_friend SET accepted=1 WHERE lo=? AND hi=?", lo, hi)
	case 1433:
		if !exists || !accepted {
			return fmt.Errorf("no accepted friend")
		}
		_, e = tx.ExecContext(ctx, "DELETE FROM native_social_friend WHERE lo=? AND hi=?", lo, hi)
	case 1434:
		if !exists || accepted {
			return fmt.Errorf("no pending friend")
		}
		_, e = tx.ExecContext(ctx, "DELETE FROM native_social_friend WHERE lo=? AND hi=?", lo, hi)
	default:
		return fmt.Errorf("unsupported friend command")
	}
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO native_social_receipt VALUES(?,?,?)", role, key, h[:]); e != nil {
		return e
	}
	return tx.Commit()
}
func (s *Store) SocialFriends(ctx context.Context, role int64, now time.Time) ([]SocialFriend, error) {
	if _, e := s.SocialIdentity(ctx, role); e != nil {
		return nil, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT CASE WHEN lo=? THEN hi ELSE lo END,sender,accepted,expires FROM native_social_friend WHERE (lo=? OR hi=?) AND (accepted=1 OR expires>?) ORDER BY lo,hi LIMIT 200", role, role, role, now.Unix())
	if e != nil {
		return nil, e
	}
	type raw struct {
		peer, sender int64
		accepted     bool
		exp          int64
	}
	var rs []raw
	for rows.Next() {
		var v raw
		if e = rows.Scan(&v.peer, &v.sender, &v.accepted, &v.exp); e != nil {
			rows.Close()
			return nil, e
		}
		rs = append(rs, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	var out []SocialFriend
	for _, v := range rs {
		p, e := s.SocialIdentity(ctx, v.peer)
		if e == nil {
			out = append(out, SocialFriend{p, v.accepted, v.sender == role, v.exp})
		}
	}
	return out, nil
}
