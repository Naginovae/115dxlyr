package characters

import (
	"context"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"golang.org/x/text/encoding/simplifiedchinese"
)

const oathClaimSchema567 = "CREATE TABLE IF NOT EXISTS account_oath_stage_claim567(account TEXT NOT NULL,season INTEGER NOT NULL,stage INTEGER NOT NULL,mask INTEGER NOT NULL,role INTEGER NOT NULL,item INTEGER NOT NULL,PRIMARY KEY(account,season,stage)); CREATE TABLE IF NOT EXISTS account_oath_acquire567(account TEXT NOT NULL,season INTEGER NOT NULL,ordinal INTEGER NOT NULL,role INTEGER NOT NULL,item INTEGER NOT NULL,created_at INTEGER NOT NULL,character_name BLOB NOT NULL,operation TEXT NOT NULL,PRIMARY KEY(account,season,ordinal),UNIQUE(account,season,operation));"

type OathHistory567 struct {
	Name            []byte
	Item, CreatedAt uint32
}

func readOathClaimState567(ctx context.Context, q oathRows567, s *OathProgress567) error {
	table := func(name string) (bool, error) {
		r, e := q.QueryContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name=?)", name)
		if e != nil {
			return false, e
		}
		defer r.Close()
		var v bool
		if r.Next() {
			e = r.Scan(&v)
		}
		return v, e
	}
	exists, e := table("account_oath_legacy567")
	if e != nil {
		return e
	}
	if exists {
		r, e := q.QueryContext(ctx, "SELECT acquisitions FROM account_oath_legacy567 WHERE account='local-stage1' AND season=1")
		if e != nil {
			return e
		}
		if r.Next() {
			e = r.Scan(&s.Acquisitions)
		}
		r.Close()
		if e != nil {
			return e
		}
		exists, e = table("legacy_account_season_oath")
		if e != nil {
			return e
		}
		if exists {
			r, e := q.QueryContext(ctx, "SELECT h.character_name,h.item_id,h.created_at FROM legacy_account_season_oath h JOIN account_oath_legacy567 a ON a.legacy_account=h.account_id AND a.season=h.season WHERE a.account='local-stage1' AND h.season=1 ORDER BY h.ordinal")
			if e != nil {
				return e
			}
			for r.Next() {
				var row OathHistory567
				if e = r.Scan(&row.Name, &row.Item, &row.CreatedAt); e != nil {
					r.Close()
					return e
				}
				s.History = append(s.History, row)
			}
			e = r.Err()
			r.Close()
			if e != nil {
				return e
			}
		}
	}
	exists, e = table("account_oath_stage_claim567")
	if e != nil {
		return e
	}
	if exists {
		r, e := q.QueryContext(ctx, "SELECT mask FROM account_oath_stage_claim567 WHERE account='local-stage1' AND season=1")
		if e != nil {
			return e
		}
		for r.Next() {
			var mask uint32
			if e = r.Scan(&mask); e != nil {
				r.Close()
				return e
			}
			s.Claimed |= mask
		}
		e = r.Err()
		r.Close()
		if e != nil {
			return e
		}
	}
	exists, e = table("account_oath_acquire567")
	if e != nil {
		return e
	}
	if exists {
		r, e := q.QueryContext(ctx, "SELECT character_name,item,created_at FROM account_oath_acquire567 WHERE account='local-stage1' AND season=1 ORDER BY ordinal")
		if e != nil {
			return e
		}
		for r.Next() {
			var row OathHistory567
			if e = r.Scan(&row.Name, &row.Item, &row.CreatedAt); e != nil {
				r.Close()
				return e
			}
			if s.Acquisitions == ^uint32(0) {
				r.Close()
				return fmt.Errorf("oath acquisition counter overflow")
			}
			s.Acquisitions++
			s.History = append(s.History, row)
		}
		e = r.Err()
		r.Close()
		if e != nil {
			return e
		}
	}
	if uint32(len(s.History)) > s.Acquisitions {
		return fmt.Errorf("oath acquisition history exceeds saved count")
	}
	return nil
}

// ClaimOathSeason567 performs the grant and account claim in the same SQL
// transaction. Failure, full bags or retransmission cannot consume a claim.
// code 2405 selects a native oath list index, 2416 selects a configured stage.
func (s *Store) ClaimOathSeason567(ctx context.Context, role int64, code uint16, value uint32, operation string, rules catalog.OathClaims567, now time.Time) (OathProgress567, []Item, error) {
	var zero OathProgress567
	if operation == "" || len(operation) > 200 || role <= 0 {
		return zero, nil, fmt.Errorf("invalid oath operation")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return zero, nil, e
	}
	defer tx.Rollback()
	if e = ensureOathXP567(ctx, tx); e != nil {
		return zero, nil, e
	}
	if _, e = tx.ExecContext(ctx, oathClaimSchema567); e != nil {
		return zero, nil, e
	}
	var level byte
	var name string
	if e = tx.QueryRowContext(ctx, "SELECT level,name FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&level, &name); e != nil {
		return zero, nil, e
	}
	week := romeo567Week(now)
	state, e := oathProgress567(ctx, tx, week)
	if e != nil {
		return zero, nil, e
	}
	if rules.Season.InitialLevel(level) == 0 {
		return zero, nil, fmt.Errorf("oath requires level 115")
	}
	var rewards []Item
	switch code {
	case 2416:
		award, ok := rules.Stage(value)
		if !ok || state.Claimed&award.Mask != 0 || rules.Season.Level(level, state.XP) < award.Level {
			return zero, nil, fmt.Errorf("oath stage unavailable or claimed")
		}
		lo, hi, ok := catalog.StackableSlotRange(award.Item.Kind)
		if !ok || !award.Item.Stackable {
			return zero, nil, fmt.Errorf("unverified reward slot")
		}
		rewards, e = grantQuestStack(ctx, tx, role, award.Item.ID, award.Count, award.Item.StackLimit, [2]uint16{lo, hi})
		if e != nil {
			return zero, nil, e
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO account_oath_stage_claim567 VALUES('local-stage1',1,?,?,?,?)", award.Level, award.Mask, role, award.Item.ID); e != nil {
			return zero, nil, e
		}
	case 2405:
		def, ok := rules.Equipment(value)
		if !ok || state.Acquisitions >= rules.EarnedAcquisitions(level, state.XP) {
			return zero, nil, fmt.Errorf("oath acquisition unavailable")
		}
		var exists bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_oath_acquire567 WHERE account='local-stage1' AND season=1 AND operation=?)", operation).Scan(&exists); e != nil {
			return zero, nil, e
		}
		if exists {
			return zero, nil, fmt.Errorf("duplicate oath acquisition operation")
		}
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND template=?)", role, def.ID).Scan(&exists); e != nil {
			return zero, nil, e
		}
		if exists {
			return zero, nil, fmt.Errorf("role already owns this oath")
		}
		enc, e := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(name))
		if e != nil || len(enc) > 29 {
			return zero, nil, fmt.Errorf("invalid oath character name")
		}
		when := now.Unix()
		if when < 0 || when > int64(^uint32(0)) {
			return zero, nil, fmt.Errorf("invalid oath acquisition timestamp")
		}
		used, e := usedBagSlots(ctx, tx, role)
		if e != nil {
			return zero, nil, e
		}
		item, e := placeEquipment(ctx, tx, role, def.ID, def.Durability, fmt.Sprintf("oath-season567:%d", state.Acquisitions+1), used)
		if e != nil {
			return zero, nil, e
		}
		rewards = []Item{item}
		if _, e = tx.ExecContext(ctx, "INSERT INTO account_oath_acquire567 VALUES('local-stage1',1,?,?,?,?,?,?)", state.Acquisitions+1, role, def.ID, when, enc, operation); e != nil {
			return zero, nil, e
		}
	default:
		return zero, nil, fmt.Errorf("unsupported oath claim")
	}
	next, e := oathProgress567(ctx, tx, week)
	if e != nil {
		return zero, nil, e
	}
	if e = tx.Commit(); e != nil {
		return zero, nil, e
	}
	return next, rewards, nil
}
