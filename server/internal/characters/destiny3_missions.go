package characters

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// 1022_DUD3_Mission/dud3_mission.evt, ids 0..4 reset at 06:00,
// 5..9 persist per account. These are not the December Romeo rewards.
var destiny3Goals = [...]uint32{1, 1, 3, 200, 4, 10, 16, 4, 30000, 1}
var destiny3Prizes = [...]MailAttachment{
	{Template: 490043214, Count: 300, Kind: "[material]"},
	{Template: 490043849, Count: 20, Kind: "[material]"},
	{Template: 490043849, Count: 20, Kind: "[material]"},
	{Template: 490043849, Count: 20, Kind: "[material]"},
	{Template: 490043849, Count: 40, Kind: "[material]"},
	{Template: 490043851, Count: 1, Kind: "[disguise]"},
	{Template: 490043852, Count: 1, Kind: "[waste]"},
	{Template: 490043853, Count: 1, Kind: "[waste]"},
	{Template: 490043854, Count: 1, Kind: "[booster selection]"},
	{Template: 490043855, Count: 1, Kind: "[booster selection]"},
}

type Destiny3Missions struct {
	Progress [10]uint16
	Claimed  [10]bool
	Mailed   int
	Pending  bool
}

func (p Destiny3Missions) CanClaim(id int) bool {
	return id >= 0 && id < len(destiny3Goals) && !p.Claimed[id] && uint32(p.Progress[id]) == destiny3Goals[id]
}

// A receipt describes one server-accepted trial action. Empty Run is a
// login / refresh. Shop is cumulative within this run, not blessing energy.
type Destiny3MissionStep struct {
	Run         string
	Phase, Node int
	Choice      bool
	Chest, Hell bool
	Shop        uint32
}

const destiny3MissionSchema = `
CREATE TABLE IF NOT EXISTS destiny3_mission_steps(
 account TEXT NOT NULL, run TEXT NOT NULL, phase INTEGER NOT NULL, node INTEGER NOT NULL,
 choice INTEGER NOT NULL, shop INTEGER NOT NULL, PRIMARY KEY(account,run,phase,node,choice));
CREATE TABLE IF NOT EXISTS destiny3_missions(
 account TEXT NOT NULL, period TEXT NOT NULL, spec INTEGER NOT NULL,
 progress INTEGER NOT NULL, sent INTEGER NOT NULL, PRIMARY KEY(account,period,spec));`

func (s *Store) ProgressDestiny3Missions(ctx context.Context, role int64, now time.Time, e Destiny3MissionStep) (Destiny3Missions, error) {
	return s.updateDestiny3Missions(ctx, role, now, e, -1)
}

// C680 is the only operation that can mail a mission reward. The sent flag
// covers both the earlier automatic awards and explicit claims after upgrade.
func (s *Store) ClaimDestiny3Mission(ctx context.Context, role int64, now time.Time, id uint32) (Destiny3Missions, error) {
	if id >= uint32(len(destiny3Goals)) {
		return Destiny3Missions{}, fmt.Errorf("unknown trial mission %d", id)
	}
	return s.updateDestiny3Missions(ctx, role, now, Destiny3MissionStep{}, int(id))
}

func (s *Store) updateDestiny3Missions(ctx context.Context, role int64, now time.Time, e Destiny3MissionStep, claimID int) (Destiny3Missions, error) {
	var empty, out Destiny3Missions
	if role <= 0 || e.Phase < 0 || e.Phase >= 5 || e.Node < 0 || e.Node > 15 || len(e.Run) > 120 ||
		e.Run == "" && e != (Destiny3MissionStep{}) || e.Choice && (e.Chest || e.Hell || e.Shop != 0) {
		return empty, fmt.Errorf("invalid destiny III mission step")
	}
	day, err := s.openDestiny3Settlement(ctx, now)
	if err != nil {
		return empty, err
	}
	if claimID >= 0 {
		if err = s.OpenMail(ctx); err != nil {
			return empty, err
		}
	}
	if _, err = s.db.ExecContext(ctx, destiny3MissionSchema); err != nil {
		return empty, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}
	defer tx.Rollback()
	// Take the same SQLite writer lock for login, progression and retries.
	if _, err = tx.ExecContext(ctx, `INSERT INTO destiny3_missions(account,period,spec,progress,sent)
 SELECT account,?,0,1,0 FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'
 ON CONFLICT DO NOTHING`, day, role); err != nil {
		return empty, err
	}
	a, err := readDestiny3Account(tx.QueryRowContext(ctx, destiny3AccountQuery, role), day)
	if err != nil {
		return empty, err
	}
	var n [10]uint32
	rows, err := tx.QueryContext(ctx, `SELECT spec,progress,sent FROM destiny3_missions WHERE account=? AND (period=? OR period='all')`, a.name, day)
	if err != nil {
		return empty, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int
		var val uint32
		var sent bool
		if err = rows.Scan(&id, &val, &sent); err != nil {
			return empty, err
		}
		if id < 0 || id >= len(n) || val > destiny3Goals[id] {
			return empty, fmt.Errorf("invalid destiny III mission record %d", id)
		}
		n[id], out.Claimed[id] = val, sent
	}
	if err = rows.Err(); err != nil {
		return empty, err
	}
	previous := n
	if e.Run != "" {
		var prior uint32
		if err = tx.QueryRowContext(ctx, `SELECT coalesce(max(shop),0) FROM destiny3_mission_steps WHERE account=? AND run=?`, a.name, e.Run).Scan(&prior); err != nil {
			return empty, err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO destiny3_mission_steps(account,run,phase,node,choice,shop) VALUES(?,?,?,?,?,?) ON CONFLICT DO NOTHING`, a.name, e.Run, e.Phase, e.Node, e.Choice, e.Shop)
		if err != nil {
			return empty, err
		}
		changed, err := res.RowsAffected()
		if err != nil {
			return empty, err
		}
		if changed != 0 {
			n[1] = 1
			if e.Choice {
				n[2]++
			}
			if e.Shop > prior {
				n[3] += min(e.Shop-prior, destiny3Goals[3])
			}
			if e.Chest {
				n[5]++
			}
			if e.Hell {
				n[6]++
			}
		}
	}
	if a.paid != 0 {
		n[1] = 1
	}
	n[4] = 0
	for i := 0; i < 4; i++ {
		if n[i] >= destiny3Goals[i] {
			n[4]++
		}
	}
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM destiny3_relics WHERE account=?", a.name).Scan(&n[7]); err != nil {
		return empty, err
	}
	n[8] = max(n[8], a.total)
	// Five regular bosses do not count as floor 8 of endless mode.
	best, err := bestDestiny3Floor(ctx, tx, a.name)
	if err != nil {
		return empty, err
	}
	if best >= 8 {
		n[9] = 1
	}
	for i, goal := range destiny3Goals {
		n[i] = min(n[i], goal)
		out.Progress[i] = uint16(n[i])
		period := day
		if i >= 5 {
			period = "all"
		}
		if i == claimID && n[i] == goal && !out.Claimed[i] {
			prize := destiny3Prizes[i]
			if !(CNMail{Attachment: prize}).Supported() {
				return empty, fmt.Errorf("unsupported trial reward %d", prize.Template)
			}
			mail := LocalAttendanceResult{LocalAttendanceState: LocalAttendanceState{Through: now.Unix()}}
			claim := attendanceClaim{key: fmt.Sprintf("destiny3-mission:%s:%d", period, i), title: "命运抉择：神之试炼", items: []attendanceItem{{asset: prize}}}
			err = mail.deliver(ctx, tx, role, a.name, claim)
			if errors.Is(err, ErrCNMailCapacity) {
				out.Pending = true
			} else if err != nil {
				return empty, err
			} else {
				out.Mailed++
				out.Claimed[i] = true
			}
		} else if previous[i] == n[i] {
			continue
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO destiny3_missions(account,period,spec,progress,sent) VALUES(?,?,?,?,?)
   ON CONFLICT(account,period,spec) DO UPDATE SET progress=excluded.progress,sent=excluded.sent`, a.name, period, i, n[i], out.Claimed[i]); err != nil {
			return empty, err
		}
	}
	if err = tx.Commit(); err != nil {
		return empty, err
	}
	return out, nil
}
