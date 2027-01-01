package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"math"
	"time"
)

func consumeGuildStack(ctx context.Context, tx *sql.Tx, role int64, item uint32, cost int) error {
	if cost < 0 || item == 0 {
		return ErrGuildInvalid
	}
	if cost == 0 {
		return nil
	}
	type stack struct{ slot, qty int }
	var list []stack
	var total int
	rows, e := tx.QueryContext(ctx, "SELECT slot,quantity FROM stackable_items WHERE character_id=? AND template=? ORDER BY slot", role, item)
	if e != nil {
		return e
	}
	for rows.Next() {
		var x stack
		if e = rows.Scan(&x.slot, &x.qty); e != nil {
			rows.Close()
			return e
		}
		list = append(list, x)
		total += x.qty
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	if total < cost {
		return ErrGuildFunds
	}
	for _, x := range list {
		take := min(cost, x.qty)
		if take == x.qty {
			_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, x.slot, item)
		} else {
			_, e = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=quantity-? WHERE character_id=? AND slot=? AND template=?", take, role, x.slot, item)
		}
		if e != nil {
			return e
		}
		cost -= take
		if cost == 0 {
			break
		}
	}
	return nil
}
func guildChargeCurrency(ctx context.Context, tx *sql.Tx, id, role int64, currency, cost int) error {
	if cost < 0 {
		return ErrGuildInvalid
	}
	if currency == 2 {
		return consumeGuildStack(ctx, tx, role, catalog.GuildCoinID, cost)
	}
	field := "funds"
	if currency == 1 {
		field = "mileage"
	} else if currency != 0 {
		return ErrGuildInvalid
	}
	res, e := tx.ExecContext(ctx, "UPDATE guild_hall_v7 SET "+field+"="+field+"-? WHERE guild_id=? AND "+field+">=?", cost, id, cost)
	if e != nil {
		return e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrGuildFunds
	}
	return nil
}

// Purchase only goods with active server/client effect handling. Never charge for a disabled
// stat/EXP buff or an expiry-bearing item that cannot yet be represented.
func (s *Store) BuyGuildContent(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, content int, key string, now time.Time, statProjection bool) (GuildProgressResult, error) {
	var out GuildProgressResult
	if r == nil || key == "" {
		return out, ErrGuildInvalid
	}
	rule, ok := r.Contents[content]
	if !ok {
		return out, ErrGuildInvalid
	}
	statContract := rule.Kind == 3 && statProjection && rule.Item == 10149667 &&
		rule.Value == 167 && rule.Currency == 0 && (rule.Days == 1 || rule.Days == 7 || rule.Days == 30)
	expContract := rule.Kind == 1 && rule.Item == 10149666 && rule.Value > 0 && rule.Value <= 100 &&
		rule.Currency == 0 && (rule.Days == 1 || rule.Days == 7 || rule.Days == 30)
	permanentStat := statProjection && rule.Kind == 5 && rule.Value == 169 &&
		rule.Days == -1 && rule.Item == 10150602 && rule.Currency == 0
	if !statContract && !permanentStat && !expContract && rule.Kind != 4 && rule.Kind != 6 && rule.Kind != 7 && rule.Kind != 10 {
		return out, ErrGuildInvalid
	}
	if rule.Kind == 10 {
		if _, ok := r.DeferredRewards[uint32(rule.Item)]; ok {
			return out, ErrGuildInvalid
		}
	}
	if e := s.OpenMail(ctx); e != nil {
		return out, e
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return out, e
	}
	id, rank, e := guildMembership(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if id == 0 || rule.Currency != 2 && rank > 2 {
		return out, ErrGuildPermission
	}
	out.GuildID = id
	if e = guildProgressState(ctx, tx); e != nil {
		return out, e
	}
	f := fmt.Sprintf("guild-content:%d:%d", id, content)
	if prev, replay, e := guildReplay(ctx, tx, account, role, key, f); e != nil {
		return out, e
	} else if replay {
		if prev != id {
			return out, ErrGuildConflict
		}
		return out, tx.Commit()
	}
	switch rule.Kind {
	case 1:
		duration := int64(rule.Days) * 86400
		if _, e = tx.ExecContext(ctx, "INSERT INTO guild_buff_v7(guild_id,exp_until) VALUES(?,?+?) ON CONFLICT(guild_id) DO UPDATE SET exp_until=max(guild_buff_v7.exp_until,?)+?", id, now.Unix(), duration, now.Unix(), duration); e != nil {
			return out, e
		}
	case 3, 5:
		var current int64
		if e = tx.QueryRowContext(ctx, "SELECT stat_until FROM guild_buff_v7 WHERE guild_id=?", id).Scan(&current); e != nil && e != sql.ErrNoRows {
			return out, e
		}
		if current == math.MaxInt64 {
			return out, ErrGuildInvalid
		}
		if permanentStat {
			if _, e = tx.ExecContext(ctx, "INSERT INTO guild_buff_v7(guild_id,stat_until) VALUES(?,?) ON CONFLICT(guild_id) DO UPDATE SET stat_until=excluded.stat_until", id, int64(math.MaxInt64)); e != nil {
				return out, e
			}
			break
		}
		duration := int64(rule.Days) * 86400
		if _, e = tx.ExecContext(ctx, `
			INSERT INTO guild_buff_v7(guild_id,stat_until) VALUES(?,?+?)
			ON CONFLICT(guild_id) DO UPDATE SET stat_until=max(guild_buff_v7.stat_until,?)+?
		`, id, now.Unix(), duration, now.Unix(), duration); e != nil {
			return out, e
		}
	case 4:
		var cap int
		if e = tx.QueryRowContext(ctx, "SELECT cargo_slots FROM guilds_v7 WHERE id=?", id).Scan(&cap); e != nil {
			return out, e
		}
		if rule.Value <= 0 || cap+rule.Value > r.CargoMax {
			return out, ErrGuildInvalid
		}
		if _, e = tx.ExecContext(ctx, "UPDATE guilds_v7 SET cargo_slots=cargo_slots+? WHERE id=?", rule.Value, id); e != nil {
			return out, e
		}
	case 6:
		var cap int
		if e = tx.QueryRowContext(ctx, "SELECT max_members FROM guilds_v7 WHERE id=?", id).Scan(&cap); e != nil {
			return out, e
		}
		if rule.Value <= cap || rule.Value > 1000 {
			return out, ErrGuildInvalid
		}
		if _, e = tx.ExecContext(ctx, "UPDATE guilds_v7 SET max_members=? WHERE id=?", rule.Value, id); e != nil {
			return out, e
		}
	case 7:
		var crystal int
		if e = tx.QueryRowContext(ctx, "SELECT crystal FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&crystal); e != nil {
			return out, e
		}
		if rule.Value <= 0 || crystal+rule.Value > r.MaxCrystal {
			return out, ErrGuildInvalid
		}
		if _, e = tx.ExecContext(ctx, "UPDATE guild_hall_v7 SET crystal=crystal+? WHERE guild_id=?", rule.Value, id); e != nil {
			return out, e
		}
	case 10:
		item, ok := r.RewardItems[uint32(rule.Item)]
		if !ok {
			return out, ErrGuildInvalid
		}
		// Cost and delivered item are one transaction; a full bag/mail rolls back.
		if e = guildChargeCurrency(ctx, tx, id, role, rule.Currency, rule.Cost); e != nil {
			return out, e
		}
		out.BagChanged, out.MailChanged, e = guildTryDeliver(ctx, tx, role, "shop:"+key, item, 1, now.Unix())
		if e != nil {
			return out, e
		}
	}
	if rule.Kind != 10 {
		if e = guildChargeCurrency(ctx, tx, id, role, rule.Currency, rule.Cost); e != nil {
			return out, e
		}
	}
	if rule.Currency == 1 {
		var mileage int64
		if e = tx.QueryRowContext(ctx, "SELECT mileage FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&mileage); e != nil {
			return out, e
		}
		if e = guildMileage(ctx, tx, id, role, 3, -int64(rule.Cost), mileage, now); e != nil {
			return out, e
		}
	}
	if e = storeGuildReplay(ctx, tx, account, role, key, f, id); e != nil {
		return out, e
	}
	out.Applied = true
	out.BagChanged = out.BagChanged || rule.Currency == 2
	return out, tx.Commit()
}

// UpgradeGuildCargo consumes all three distinct PVF costs in one transaction.
func (s *Store) UpgradeGuildCargo(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, key string, now time.Time) (int, error) {
	if r == nil || key == "" {
		return 0, ErrGuildInvalid
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return 0, e
	}
	id, rank, e := guildMembership(ctx, tx, role)
	if e != nil {
		return 0, e
	}
	if id == 0 || rank > 2 {
		return 0, ErrGuildPermission
	}
	if e = guildProgressState(ctx, tx); e != nil {
		return 0, e
	}
	f := fmt.Sprintf("guild-cargo-upgrade:%d", id)
	if prev, replay, e := guildReplay(ctx, tx, account, role, key, f); e != nil {
		return 0, e
	} else if replay {
		return int(prev), tx.Commit()
	}
	var slots int
	if e = tx.QueryRowContext(ctx, "SELECT cargo_slots FROM guilds_v7 WHERE id=?", id).Scan(&slots); e != nil {
		return 0, e
	}
	rule, ok := r.CargoTiers[slots]
	if !ok || rule.Add <= 0 || slots+rule.Add > r.CargoMax {
		return 0, ErrGuildInvalid
	}
	if e = consumeGuildStack(ctx, tx, role, 3261, rule.Cubes); e != nil {
		return 0, e
	}
	if e = guildChargeCurrency(ctx, tx, id, role, 1, rule.Mileage); e != nil {
		return 0, e
	}
	res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", rule.Gold, role, rule.Gold)
	if e != nil {
		return 0, e
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return 0, ErrGuildFunds
	}
	slots += rule.Add
	if _, e = tx.ExecContext(ctx, "UPDATE guilds_v7 SET cargo_slots=? WHERE id=?", slots, id); e != nil {
		return 0, e
	}
	var mileage int64
	if e = tx.QueryRowContext(ctx, "SELECT mileage FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&mileage); e != nil {
		return 0, e
	}
	if e = guildMileage(ctx, tx, id, role, 3, -int64(rule.Mileage), mileage, now); e != nil {
		return 0, e
	}
	if e = storeGuildReplay(ctx, tx, account, role, key, f, int64(slots)); e != nil {
		return 0, e
	}
	return slots, tx.Commit()
}
