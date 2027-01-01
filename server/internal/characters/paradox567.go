package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sort"
	"time"
)

type ParadoxPeak567 struct {
	Role   int64
	Points uint32
}
type ParadoxBoard567 struct {
	Region, Preset, Area, Level byte
	Day                         string
	Center, Side, Discovery     uint16
	BonusSide, BonusDiscovery   uint16
	Visible, Cleared            uint64
	Peaks                       []ParadoxPeak567 `json:"-"`
}
type ParadoxDiscover567 struct{ Region, Area, Cell byte }

const paradoxSchema567 = `CREATE TABLE IF NOT EXISTS paradox_board_567(account TEXT PRIMARY KEY,state BLOB NOT NULL);CREATE TABLE IF NOT EXISTS paradox_mercenary_peak_567(character_id INTEGER PRIMARY KEY REFERENCES characters(id),account TEXT NOT NULL,points INTEGER NOT NULL);CREATE TABLE IF NOT EXISTS paradox_mercenary_seed_567(account TEXT PRIMARY KEY);`

func (s *Store) ParadoxBoard567(ctx context.Context, role int64, cat catalog.ParadoxCatalog567, points map[int64]uint32, now time.Time, discover *ParadoxDiscover567) (ParadoxBoard567, error) {
	var b ParadoxBoard567
	if _, e := cat.Node(0, 0, 0, 3); e != nil {
		return b, e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return b, e
	}
	defer tx.Rollback()
	var account string
	var lv byte
	if e = tx.QueryRowContext(ctx, "SELECT account,level FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&account, &lv); e != nil || lv < 115 {
		return b, fmt.Errorf("paradox requires level115 owner")
	}
	if _, e = tx.ExecContext(ctx, paradoxSchema567); e != nil {
		return b, e
	}
	var seed bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM paradox_mercenary_seed_567 WHERE account=?)", account).Scan(&seed); e != nil {
		return b, e
	}
	if !seed {
		var has bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_cn110_mercenary_power_peak') AND EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_character')").Scan(&has); e != nil {
			return b, e
		}
		if has {
			if _, e = tx.ExecContext(ctx, `INSERT OR IGNORE INTO paradox_mercenary_peak_567 SELECT p.character_id,c.account,p.peak_points FROM legacy_cn110_mercenary_power_peak p JOIN legacy_character l ON l.character_id=p.character_id AND l.account_id=p.account_id JOIN characters c ON c.id=l.character_id WHERE c.account=? AND p.peak_points BETWEEN 0 AND 2147483647`, account); e != nil {
				return b, e
			}
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO paradox_mercenary_seed_567 VALUES(?)", account); e != nil {
			return b, e
		}
	}
	for id, p := range points {
		if p > 2147483647 {
			return b, fmt.Errorf("invalid mercenary power")
		}
		if _, e = tx.ExecContext(ctx, `INSERT INTO paradox_mercenary_peak_567 SELECT id,account,? FROM characters WHERE id=? AND account=? ON CONFLICT(character_id) DO UPDATE SET points=MAX(points,excluded.points) WHERE account=excluded.account`, p, id, account); e != nil {
			return b, e
		}
	}
	rs, e := tx.QueryContext(ctx, "SELECT p.character_id,p.points FROM paradox_mercenary_peak_567 p JOIN characters c ON c.id=p.character_id AND c.account=p.account WHERE p.account=? AND p.points>0 ORDER BY p.points DESC,p.character_id LIMIT 20", account)
	if e != nil {
		return b, e
	}
	var peaks []ParadoxPeak567
	var total uint64
	for rs.Next() {
		var p ParadoxPeak567
		if e = rs.Scan(&p.Role, &p.Points); e != nil {
			rs.Close()
			return b, e
		}
		peaks = append(peaks, p)
		total += uint64(p.Points)
	}
	e = rs.Err()
	rs.Close()
	if e != nil {
		return b, e
	}
	sort.SliceStable(peaks, func(i, j int) bool {
		if peaks[i].Points == peaks[j].Points {
			return peaks[i].Role < peaks[j].Role
		}
		return peaks[i].Points > peaks[j].Points
	})
	var raw []byte
	e = tx.QueryRowContext(ctx, "SELECT state FROM paradox_board_567 WHERE account=?", account).Scan(&raw)
	if e == sql.ErrNoRows {
		var has bool
		if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE name='legacy_cn110_paradox_board_r25')").Scan(&has); e != nil {
			return b, e
		}
		if has {
			var n int
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM legacy_cn110_paradox_board_r25").Scan(&n); e != nil || n != 0 {
				return b, fmt.Errorf("nonempty original board migration not verified")
			}
		}
		b.Preset = byte(rand.IntN(5))
		for i := 0; i < 5; i++ {
			b.Visible |= 1 << uint(i*7+3)
		}
	} else if e != nil {
		return b, e
	} else if e = json.Unmarshal(raw, &b); e != nil {
		return b, e
	}
	if b.Region >= 50 || b.Preset >= 5 || b.Area >= 5 || b.Visible>>35 != 0 || b.Cleared&^b.Visible != 0 {
		return b, fmt.Errorf("corrupt paradox board")
	}
	b.Level = catalog.ParadoxMercenaryLevel567(total)
	b.Peaks = peaks
	day := now.In(time.FixedZone("China", 8*3600)).Add(-6 * time.Hour).Format("2006-01-02")
	add := func(v *uint16, n uint16) error {
		if uint32(*v)+uint32(n) > 65535 {
			return fmt.Errorf("paradox ticket overflow")
		}
		*v += n
		return nil
	}
	if day > b.Day {
		b.Day = day
		b.BonusSide = 0
		b.BonusDiscovery = 0
		if e = add(&b.Center, 1); e != nil {
			return b, e
		}
		if e = add(&b.Side, 1); e != nil {
			return b, e
		}
		if e = add(&b.Discovery, 2); e != nil {
			return b, e
		}
	}
	if day == b.Day {
		sb, db := catalog.ParadoxSideBonus567[b.Level-1], catalog.ParadoxDiscoveryBonus567[b.Level-1]
		if sb > b.BonusSide {
			if e = add(&b.Side, sb-b.BonusSide); e != nil {
				return b, e
			}
			b.BonusSide = sb
		}
		if db > b.BonusDiscovery {
			if e = add(&b.Discovery, db-b.BonusDiscovery); e != nil {
				return b, e
			}
			b.BonusDiscovery = db
		}
	}
	if discover != nil {
		if discover.Region != b.Region || discover.Area >= 5 || discover.Cell >= 7 {
			return b, fmt.Errorf("stale paradox board")
		}
		bit := uint64(1) << uint(discover.Area*7+discover.Cell)
		if b.Visible&bit == 0 {
			if discover.Cell == 3 || b.Discovery == 0 {
				return b, fmt.Errorf("no discovery ticket")
			}
			b.Discovery--
			b.Visible |= bit
			b.Area = discover.Area
		}
	}
	raw, e = json.Marshal(b)
	if e != nil {
		return b, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO paradox_board_567(account,state) VALUES(?,?) ON CONFLICT(account) DO UPDATE SET state=excluded.state", account, raw); e != nil {
		return b, e
	}
	return b, tx.Commit()
}
