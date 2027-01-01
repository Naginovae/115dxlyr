package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

type GuildCargoStack struct {
	Slot            uint16
	Template, Count uint32
	State           []byte
}
type GuildCargoResult struct {
	GuildID int64
	Count   uint32
	Dest    uint16
	Applied bool
}

func guildCargoState(ctx context.Context, tx *sql.Tx, id int64) error {
	if _, e := tx.ExecContext(ctx, guildCargoEquipmentSchema567); e != nil {
		return e
	}
	if _, e := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS guild_cargo_stack_v7(guild_id INTEGER NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,count INTEGER NOT NULL,PRIMARY KEY(guild_id,slot))"); e != nil {
		return e
	}
	if _, e := tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS guild_cargo_log_v7(log_id INTEGER PRIMARY KEY AUTOINCREMENT,guild_id INTEGER NOT NULL,at INTEGER NOT NULL,action INTEGER NOT NULL,character_id INTEGER NOT NULL,name TEXT NOT NULL,item_id INTEGER NOT NULL,count INTEGER NOT NULL)"); e != nil {
		return e
	}
	var exists, n int
	if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name='legacy_cn110_guild_storage_item_r152'").Scan(&exists); e != nil {
		return e
	}
	if exists != 0 {
		if e := tx.QueryRowContext(ctx, "SELECT count(*) FROM legacy_cn110_guild_storage_item_r152 WHERE guild_id=?", id).Scan(&n); e != nil {
			return e
		}
		if n != 0 {
			return ErrGuildConflict
		}
	}
	return nil
}
func guildCargoPermission(ctx context.Context, tx *sql.Tx, id int64, rank int) error {
	if rank <= 2 {
		return nil
	}
	var mask int64
	e := tx.QueryRowContext(ctx, "SELECT mask FROM guild_rank_v7 WHERE guild_id=? AND rank=?", id, rank).Scan(&mask)
	if e != nil {
		return e
	}
	if mask&0x208 == 0 {
		return ErrGuildPermission
	}
	return nil
}
func guildCargoRead(ctx context.Context, tx *sql.Tx, id int64, slot uint16) (GuildCargoStack, error) {
	v := GuildCargoStack{Slot: slot}
	if eq, e := guildCargoEquipmentID(ctx, tx, id, slot); e != nil || eq != 0 {
		return v, ErrGuildConflict
	}
	e := tx.QueryRowContext(ctx, "SELECT template,count FROM guild_cargo_stack_v7 WHERE guild_id=? AND slot=?", id, slot).Scan(&v.Template, &v.Count)
	if e == sql.ErrNoRows {
		return v, nil
	}
	return v, e
}
func guildCargoWrite(ctx context.Context, tx *sql.Tx, id int64, v GuildCargoStack) error {
	if v.Count == 0 {
		_, e := tx.ExecContext(ctx, "DELETE FROM guild_cargo_stack_v7 WHERE guild_id=? AND slot=?", id, v.Slot)
		return e
	}
	_, e := tx.ExecContext(ctx, "INSERT INTO guild_cargo_stack_v7 VALUES(?,?,?,?) ON CONFLICT(guild_id,slot) DO UPDATE SET template=excluded.template,count=excluded.count", id, v.Slot, v.Template, v.Count)
	return e
}
func (s *Store) GuildCargoStacks(ctx context.Context, account string, role int64) (int, []GuildCargoStack, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return 0, nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return 0, nil, e
	}
	id, _, e := guildMembership(ctx, tx, role)
	if e != nil {
		return 0, nil, e
	}
	if id == 0 {
		return 0, nil, ErrGuildPermission
	}
	if e = guildCargoState(ctx, tx, id); e != nil {
		return 0, nil, e
	}
	var slots int
	if e = tx.QueryRowContext(ctx, "SELECT cargo_slots FROM guilds_v7 WHERE id=?", id).Scan(&slots); e != nil {
		return 0, nil, e
	}
	rows, e := tx.QueryContext(ctx, "SELECT slot,template,count FROM guild_cargo_stack_v7 WHERE guild_id=? ORDER BY slot", id)
	if e != nil {
		return 0, nil, e
	}
	var out []GuildCargoStack
	for rows.Next() {
		var v GuildCargoStack
		if e = rows.Scan(&v.Slot, &v.Template, &v.Count); e != nil {
			rows.Close()
			return 0, nil, e
		}
		if int(v.Slot) >= slots || v.Count == 0 {
			rows.Close()
			return 0, nil, ErrGuildConflict
		}
		out = append(out, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return 0, nil, e
	}
	// Equipment rows share the same capacity; never report two objects in one slot.
	ids, e := tx.QueryContext(ctx, "SELECT slot,item_id FROM guild_cargo_equipment_v7 WHERE guild_id=? ORDER BY slot", id)
	if e != nil {
		return 0, nil, e
	}
	type addr struct {
		slot uint16
		id   int64
	}
	var entries []addr
	for ids.Next() {
		var x addr
		if e = ids.Scan(&x.slot, &x.id); e != nil {
			ids.Close()
			return 0, nil, e
		}
		entries = append(entries, x)
	}
	e = ids.Err()
	ids.Close()
	if e != nil {
		return 0, nil, e
	}
	used := map[uint16]bool{}
	for _, x := range out {
		used[x.Slot] = true
	}
	for _, x := range entries {
		if int(x.slot) >= slots || used[x.slot] {
			return 0, nil, ErrGuildConflict
		}
		v, e := guildCargoEquipmentRecord(ctx, tx, x.id, x.slot)
		if e != nil {
			return 0, nil, e
		}
		out = append(out, v)
		used[x.slot] = true
	}
	return slots, out, tx.Commit()
}

// Action1 pushes a stack from the verified inventory slot; action2 withdraws
// into one valid stack; action3 swaps exactly the two claimed identities.
func (s *Store) GuildCargoStackAction(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, action int, item catalog.Item, from, to uint16, toTemplate, count uint32, key string, now time.Time) (GuildCargoResult, error) {
	var out GuildCargoResult
	if r == nil || key == "" || now.Unix() <= 0 || action < 1 || action > 3 {
		return out, ErrGuildInvalid
	}
	limit, e := catalog.GuildCargoStackable(item)
	if e != nil {
		return out, ErrGuildInvalid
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
	if id == 0 {
		return out, ErrGuildPermission
	}
	out.GuildID = id
	if action != 1 {
		if e = guildCargoPermission(ctx, tx, id, rank); e != nil {
			return out, e
		}
	}
	if e = guildCargoState(ctx, tx, id); e != nil {
		return out, e
	}
	var cap int
	if e = tx.QueryRowContext(ctx, "SELECT cargo_slots FROM guilds_v7 WHERE id=?", id).Scan(&cap); e != nil {
		return out, e
	}
	f := fmt.Sprintf("guild-cargo:%d:%d:%d:%d:%d:%d:%d", id, action, item.ID, from, to, toTemplate, count)
	if prev, replay, e := guildReplay(ctx, tx, account, role, key, f); e != nil {
		return out, e
	} else if replay {
		out.Dest = uint16(prev >> 32)
		out.Count = uint32(prev)
		return out, tx.Commit()
	}
	low, hi, ok := catalog.StackableSlotRange(item.Kind)
	if !ok {
		return out, ErrGuildInvalid
	}
	if action == 1 {
		if from < low || from > hi || int(to) >= cap || count == 0 {
			return out, ErrGuildInvalid
		}
		var src, q uint32
		if e = tx.QueryRowContext(ctx, "SELECT template,quantity FROM stackable_items WHERE character_id=? AND slot=?", role, from).Scan(&src, &q); e != nil {
			return out, e
		}
		if src != item.ID || q < count {
			return out, ErrGuildConflict
		}
		dst, e := guildCargoRead(ctx, tx, id, to)
		if e != nil {
			return out, e
		}
		if dst.Template != 0 && dst.Template != item.ID || uint64(dst.Count)+uint64(count) > uint64(limit) {
			return out, ErrGuildConflict
		}
		if q == count {
			_, e = tx.ExecContext(ctx, "DELETE FROM stackable_items WHERE character_id=? AND slot=?", role, from)
		} else {
			_, e = tx.ExecContext(ctx, "UPDATE stackable_items SET quantity=quantity-? WHERE character_id=? AND slot=?", count, role, from)
		}
		if e != nil {
			return out, e
		}
		dst.Template = item.ID
		dst.Count += count
		if e = guildCargoWrite(ctx, tx, id, dst); e != nil {
			return out, e
		}
		out.Dest = to
		out.Count = count
	} else if action == 2 {
		if int(from) >= cap || count == 0 {
			return out, ErrGuildInvalid
		}
		src, e := guildCargoRead(ctx, tx, id, from)
		if e != nil {
			return out, e
		}
		if src.Template != item.ID || src.Count < count {
			return out, ErrGuildConflict
		}
		placed, e := grantQuestStack(ctx, tx, role, item.ID, count, limit, [2]uint16{low, hi})
		if e != nil {
			return out, e
		}
		if len(placed) != 1 {
			return out, ErrGuildConflict
		}
		src.Count -= count
		if e = guildCargoWrite(ctx, tx, id, src); e != nil {
			return out, e
		}
		out.Dest = placed[0].Slot
		out.Count = count
	} else {
		if int(from) >= cap || int(to) >= cap || from == to {
			return out, ErrGuildInvalid
		}
		src, e := guildCargoRead(ctx, tx, id, from)
		if e != nil {
			return out, e
		}
		dst, e := guildCargoRead(ctx, tx, id, to)
		if e != nil {
			return out, e
		}
		if src.Template != item.ID || src.Count == 0 || dst.Template != toTemplate {
			return out, ErrGuildConflict
		}
		src.Slot, dst.Slot = to, from
		if e = guildCargoWrite(ctx, tx, id, src); e != nil {
			return out, e
		}
		if e = guildCargoWrite(ctx, tx, id, dst); e != nil {
			return out, e
		}
		out.Dest = to
		out.Count = src.Count
	}
	if action < 3 {
		if _, e = tx.ExecContext(ctx, "INSERT INTO guild_cargo_log_v7(guild_id,at,action,character_id,name,item_id,count) SELECT ?,?,?,id,name,?,? FROM characters WHERE id=?", id, now.Unix(), action, item.ID, count, role); e != nil {
			return out, e
		}
	}
	if e = storeGuildReplay(ctx, tx, account, role, key, f, int64(out.Dest)<<32|int64(out.Count)); e != nil {
		return out, e
	}
	out.Applied = true
	return out, tx.Commit()
}

type GuildCargoLog struct {
	At          int64
	Action      byte
	Name        string
	Item, Count uint32
}

func (s *Store) GuildCargoHistory(ctx context.Context, account string, role int64) ([]GuildCargoLog, error) {
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return nil, e
	}
	id, _, e := guildMembership(ctx, tx, role)
	if e != nil {
		return nil, e
	}
	if id == 0 {
		return nil, ErrGuildPermission
	}
	if e = guildCargoState(ctx, tx, id); e != nil {
		return nil, e
	}
	query := "SELECT at,action,name,item_id,count FROM guild_cargo_log_v7 WHERE guild_id=?"
	var exists int
	if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE name='legacy_cn110_guild_storage_log_r152'").Scan(&exists); e != nil {
		return nil, e
	}
	args := []any{id}
	if exists != 0 {
		query += " UNION ALL SELECT at,action,name,item_id,count FROM legacy_cn110_guild_storage_log_r152 WHERE guild_id=?"
		args = append(args, id)
	}
	rows, e := tx.QueryContext(ctx, query+" ORDER BY at DESC LIMIT 50", args...)
	if e != nil {
		return nil, e
	}
	var out []GuildCargoLog
	for rows.Next() {
		var x GuildCargoLog
		if e = rows.Scan(&x.At, &x.Action, &x.Name, &x.Item, &x.Count); e != nil {
			rows.Close()
			return nil, e
		}
		out = append(out, x)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return nil, e
	}
	return out, tx.Commit()
}
