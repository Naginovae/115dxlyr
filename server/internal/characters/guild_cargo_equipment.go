package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"fmt"
	"time"
)

const guildCargoEquipmentSchema567 = "CREATE TABLE IF NOT EXISTS guild_cargo_equipment_v7(guild_id INTEGER NOT NULL, slot INTEGER NOT NULL, item_id INTEGER NOT NULL UNIQUE REFERENCES items(id), PRIMARY KEY(guild_id,slot))"

// A parked item remains the same native row and ID with all item-id tables
// intact; character_id=0 is never a valid authenticated character, space255
// is an internal parked address, and slot=id is unique. Only this guild
// transaction can restore positive ownership. No fake character is created.
func guildCargoEquipmentID(ctx context.Context, tx *sql.Tx, guild int64, slot uint16) (int64, error) {
	var id int64
	e := tx.QueryRowContext(ctx, "SELECT item_id FROM guild_cargo_equipment_v7 WHERE guild_id=? AND slot=?", guild, slot).Scan(&id)
	if e == sql.ErrNoRows {
		return 0, nil
	}
	return id, e
}
func guildCargoEquipmentRecord(ctx context.Context, tx *sql.Tx, id int64, slot uint16) (GuildCargoStack, error) {
	v := GuildCargoStack{Slot: slot, Count: 1}
	var raw []byte
	var durability uint16
	var opts [10]byte
	e := tx.QueryRowContext(ctx, "SELECT i.template,i.durability,g.state,coalesce(r.option_count,0),coalesce(r.type0,0),coalesce(r.type1,0),coalesce(r.type2,0),coalesce(r.value10,0),coalesce(r.value11,0),coalesce(r.value12,0),coalesce(r.value20,0),coalesce(r.value21,0),coalesce(r.value22,0) FROM items i JOIN item_growth g ON g.item_id=i.id AND g.character_id=0 LEFT JOIN item_random_options r ON r.item_id=i.id WHERE i.id=? AND i.character_id=0 AND i.space=255 AND i.slot=i.id", id).Scan(&v.Template, &durability, &raw, &opts[0], &opts[1], &opts[2], &opts[3], &opts[4], &opts[5], &opts[6], &opts[7], &opts[8], &opts[9])
	if e != nil || len(raw) != 212 || binary.LittleEndian.Uint32(raw[2:]) != v.Template {
		return v, ErrGuildConflict
	}
	v.State = append([]byte(nil), raw...)
	binary.LittleEndian.PutUint16(v.State, slot)
	binary.LittleEndian.PutUint16(v.State[11:], durability)
	// Same authoritative random option overlay as current InventoryStateRecord.
	if opts[0] > 0 {
		copy(v.State[0x47:0x51], opts[:])
		v.State[0x51] = 0
		v.State[0x52] = 0xff
	}
	return v, nil
}
func (s *Store) GuildCargoEquipmentAction(ctx context.Context, account string, role int64, rules *catalog.GuildProgressRules, action int, item catalog.Item, from, to uint16, toTemplate, count uint32, key string, now time.Time) (GuildCargoResult, error) {
	var out GuildCargoResult
	if role <= 0 || key == "" || action < 1 || action > 3 || action < 3 && count != 1 || item.ID <= 1 || item.Stackable {
		return out, ErrGuildInvalid
	}
	if _, ok := BodySlots[item.Kind]; !ok {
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
	guild, rank, e := guildMembership(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if guild == 0 {
		return out, ErrGuildPermission
	}
	out.GuildID = guild
	if action != 1 {
		if e = guildCargoPermission(ctx, tx, guild, rank); e != nil {
			return out, e
		}
	}
	if e = guildCargoState(ctx, tx, guild); e != nil {
		return out, e
	}
	var cap int
	if e = tx.QueryRowContext(ctx, "SELECT cargo_slots FROM guilds_v7 WHERE id=?", guild).Scan(&cap); e != nil {
		return out, e
	}
	f := fmt.Sprintf("guild-cargo-equip:%d:%d:%d:%d:%d:%d:%d", guild, action, item.ID, from, to, toTemplate, count)
	if prev, replay, e := guildReplay(ctx, tx, account, role, key, f); e != nil {
		return out, e
	} else if replay {
		out.Dest = uint16(prev >> 32)
		out.Count = uint32(prev)
		return out, tx.Commit()
	}
	var id int64
	if action == 1 {
		if from < 9 || from > 64 || int(to) >= cap {
			return out, ErrGuildInvalid
		}
		var raw []byte
		var template uint32
		e = tx.QueryRowContext(ctx, "SELECT i.id,i.template,g.state FROM items i JOIN item_growth g ON i.id=g.item_id AND i.character_id=g.character_id WHERE i.character_id=? AND i.space=0 AND i.slot=?", role, from).Scan(&id, &template, &raw)
		if e != nil || template != item.ID || !catalog.GuildCargoEquipment567(item, raw) || !rules.GuildCargoEquipmentRarity567(item) {
			return out, ErrGuildConflict
		}
		// Character-bound references must not be exported across accounts.
		for _, table := range []string{"character_buff_item", "item_creature", "account_vault_items", "avatar_dye_567"} {
			var exists, n int
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&exists); e != nil {
				return out, e
			}
			if exists != 0 {
				if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM "+table+" WHERE item_id=?", id).Scan(&n); e != nil || n != 0 {
					return out, ErrGuildConflict
				}
			}
		}
		// Legacy extra arrays are not represented in the current end-to-end
		// equipment protocol. Never move one whose ownership would leave data behind.
		var legacyExists, extras int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_master WHERE type='table' AND name='legacy_character_item'").Scan(&legacyExists); e != nil {
			return out, e
		}
		if legacyExists != 0 {
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM legacy_character_item WHERE instance_id=? AND (coalesce(length(sockets),0)>0 OR coalesce(length(auxiliary),0)>0 OR coalesce(length(fusion),0)>0 OR coalesce(avatar_suffix,0)<>0)", id).Scan(&extras); e != nil || extras != 0 {
				return out, ErrGuildConflict
			}
		}
		dst, e := guildCargoRead(ctx, tx, guild, to)
		if e != nil || dst.Template != 0 {
			return out, ErrGuildConflict
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO guild_cargo_equipment_v7(guild_id,slot,item_id) VALUES(?,?,?)", guild, to, id); e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, "UPDATE items SET character_id=0,space=255,slot=id WHERE id=? AND character_id=? AND space=0 AND slot=?", id, role, from); e != nil {
			return out, e
		}
		if _, e = tx.ExecContext(ctx, "UPDATE item_growth SET character_id=0 WHERE item_id=? AND character_id=?", id, role); e != nil {
			return out, e
		}
		out.Dest = to
	} else {
		if int(from) >= cap {
			return out, ErrGuildInvalid
		}
		id, e = guildCargoEquipmentID(ctx, tx, guild, from)
		if e != nil || id == 0 {
			return out, ErrGuildConflict
		}
		src, e := guildCargoEquipmentRecord(ctx, tx, id, from)
		if e != nil || src.Template != item.ID {
			return out, ErrGuildConflict
		}
		if action == 2 {
			used, e := usedBagSlots(ctx, tx, role)
			if e != nil {
				return out, e
			}
			var slot uint16
			for j := uint16(9); j <= 64; j++ {
				if !used[uint32(j)] {
					slot = j
					break
				}
			}
			if slot == 0 {
				return out, ErrGuildConflict
			}
			if _, e = tx.ExecContext(ctx, "UPDATE items SET character_id=?,space=0,slot=? WHERE id=? AND character_id=0 AND space=255", role, slot, id); e != nil {
				return out, e
			}
			if _, e = tx.ExecContext(ctx, "UPDATE item_growth SET character_id=? WHERE item_id=? AND character_id=0", role, id); e != nil {
				return out, e
			}
			if _, e = tx.ExecContext(ctx, "DELETE FROM guild_cargo_equipment_v7 WHERE guild_id=? AND slot=? AND item_id=?", guild, from, id); e != nil {
				return out, e
			}
			out.Dest = slot
		} else {
			if int(to) >= cap || from == to {
				return out, ErrGuildInvalid
			}
			dest, e := guildCargoEquipmentID(ctx, tx, guild, to)
			if e != nil {
				return out, e
			}
			if dest != 0 {
				d, e := guildCargoEquipmentRecord(ctx, tx, dest, to)
				if e != nil || d.Template != toTemplate {
					return out, ErrGuildConflict
				}
				if _, e = tx.ExecContext(ctx, "UPDATE guild_cargo_equipment_v7 SET slot=-1 WHERE guild_id=? AND item_id=?", guild, id); e != nil {
					return out, e
				}
				if _, e = tx.ExecContext(ctx, "UPDATE guild_cargo_equipment_v7 SET slot=? WHERE guild_id=? AND item_id=?", from, guild, dest); e != nil {
					return out, e
				}
			} else {
				d, e := guildCargoRead(ctx, tx, guild, to)
				if e != nil || d.Template != 0 || toTemplate != 0 {
					return out, ErrGuildConflict
				}
			}
			if _, e = tx.ExecContext(ctx, "UPDATE guild_cargo_equipment_v7 SET slot=? WHERE guild_id=? AND item_id=?", to, guild, id); e != nil {
				return out, e
			}
			out.Dest = to
		}
	}
	if action < 3 {
		if _, e = tx.ExecContext(ctx, "INSERT INTO guild_cargo_log_v7(guild_id,at,action,character_id,name,item_id,count) SELECT ?,?,?,id,name,?,1 FROM characters WHERE id=?", guild, now.Unix(), action, item.ID, role); e != nil {
			return out, e
		}
	}
	out.Count = 1
	if e = storeGuildReplay(ctx, tx, account, role, key, f, int64(out.Dest)<<32|1); e != nil {
		return out, e
	}
	out.Applied = true
	return out, tx.Commit()
}
