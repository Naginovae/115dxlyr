package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

// GuildNPCAction schedules an upgrade or contract extension, never completes an upgrade early.
func (s *Store) GuildNPCAction(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, npc uint32, operation, days int, key string, now time.Time) (GuildHallNPC, error) {
	var out GuildHallNPC
	if r == nil || key == "" || now.Unix() <= 0 || (operation != 1 && operation != 2) {
		return out, ErrGuildInvalid
	}
	def, ok := r.NPCs[npc]
	if !ok {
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
	if id == 0 || rank > 2 {
		return out, ErrGuildPermission
	}
	if e = guildProgressState(ctx, tx); e != nil {
		return out, e
	}
	if e = guildSettleNPCs(ctx, tx, id, now); e != nil {
		return out, e
	}
	out, e = guildNPCRead(ctx, tx, id, npc)
	if e != nil {
		return out, e
	}
	finger := fmt.Sprintf("guild-npc:%d:%d:%d:%d", id, npc, operation, days)
	if prev, replay, e := guildReplay(ctx, tx, account, role, key, finger); e != nil {
		return out, e
	} else if replay {
		if prev != id {
			return out, ErrGuildConflict
		}
		return out, tx.Commit()
	}
	var exp, funds, crystal int64
	if e = tx.QueryRowContext(ctx, "SELECT exp,funds,crystal FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&exp, &funds, &crystal); e != nil {
		return out, e
	}
	cost, crystals := 0, 0
	if operation == 1 {
		if days != 0 {
			return out, ErrGuildInvalid
		}
		var busy int
		if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_npc_ext_v7 WHERE guild_id=? AND finish>?", id, now.Unix()).Scan(&busy); e != nil {
			return out, e
		}
		if busy > 0 {
			return out, ErrGuildNPCBusy
		}
		level, ok := def.Levels[out.Level]
		if !ok || level.Days <= 0 {
			return out, ErrGuildNPCCondition
		}
		stone, e := guildNPCRead(ctx, tx, id, 400001060)
		if e != nil {
			return out, e
		}
		guildLevel, e := r.GuildLevel(stone.Level, exp)
		if e != nil {
			return out, e
		}
		if stone.Level-1 < level.RequiredGrade || guildLevel < level.RequiredLevel {
			return out, ErrGuildNPCCondition
		}
		cost, crystals = level.Funds, level.Crystal
		out.Finish = now.Add(time.Duration(level.Days) * 24 * time.Hour).Unix()
	} else {
		if !def.Contract || out.Level < 2 || out.Finish > now.Unix() {
			return out, ErrGuildNPCCondition
		}
		cost, e = r.ContractCost(out.Level, days)
		if e != nil {
			return out, ErrGuildInvalid
		}
		out.Contract = max(now.Unix(), out.Contract) + int64(days)*86400
		if out.Contract > now.Unix()+int64(r.ContractLimitDays)*86400 {
			return out, ErrGuildNPCCondition
		}
	}
	if funds < int64(cost) || crystal < int64(crystals) {
		return out, ErrGuildFunds
	}
	if _, e = tx.ExecContext(ctx, "UPDATE guild_hall_v7 SET funds=funds-?,crystal=crystal-? WHERE guild_id=?", cost, crystals, id); e != nil {
		return out, e
	}
	if e = guildUpdateNPC(ctx, tx, id, out); e != nil {
		return out, e
	}
	if e = storeGuildReplay(ctx, tx, account, role, key, finger, id); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// GuildFourStatBonus derives only the guardian and purchased spirit buffs;
// trainer/client-side skill effects are not added to these attributes.
func (s *Store) GuildFourStatBonus(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, now time.Time) (uint32, int, error) {
	if r == nil {
		return 0, 0, ErrGuildInvalid
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return 0, 0, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return 0, 0, e
	}
	id, _, e := guildMembership(ctx, tx, role)
	if e != nil || id == 0 {
		return 0, 0, e
	}
	if e = guildSettleNPCs(ctx, tx, id, now); e != nil {
		return 0, 0, e
	}
	n, e := guildNPCRead(ctx, tx, id, 400001060)
	if e != nil {
		return 0, 0, e
	}
	if n.Level < 1 || n.Level > 5 {
		return 0, 0, ErrGuildInvalid
	}
	bonus := r.StoneStats[n.Level-1]
	var until int64
	if e = tx.QueryRowContext(ctx, "SELECT stat_until FROM guild_buff_v7 WHERE guild_id=?", id).Scan(&until); e != nil && e != sql.ErrNoRows {
		return 0, 0, e
	}
	if until > now.Unix() {
		bonus += 60
	}
	return r.StoneBuff[n.Level-1], bonus, tx.Commit()
}

// GuildClearExperiencePercent reads current membership and the native guardian
// and contract effects. It does not change NPC or contract state.
func (s *Store) GuildClearExperiencePercent(ctx context.Context, role int64, r *catalog.GuildProgressRules, now time.Time) (uint32, error) {
	if r == nil {
		return 0, nil
	}
	var level int
	var finish, until int64
	err := s.db.QueryRowContext(ctx, "SELECT COALESCE(n.level,0),COALESCE(n.finish,0),COALESCE(b.exp_until,0) FROM guild_members_v7 m JOIN guilds_v7 g ON g.id=m.guild_id LEFT JOIN guild_npc_ext_v7 n ON n.guild_id=g.id AND n.npc_id=400001061 LEFT JOIN guild_buff_v7 b ON b.guild_id=g.id WHERE m.character_id=?", role).Scan(&level, &finish, &until)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if npc, ok := r.NPCs[400001061]; ok && finish > 0 && finish <= now.Unix() {
		if _, ok := npc.Levels[level+1]; ok {
			level++
		}
	}
	var bonus uint32
	for _, benefit := range r.Benefits {
		if benefit.NPC == 400001061 && benefit.MinLevel == level && benefit.Type == "dungeon exp increase" && len(benefit.Params) == 1 && benefit.Params[0] > 0 && benefit.Params[0] <= 100 {
			bonus = uint32(benefit.Params[0])
			break
		}
	}
	if offer := r.Contents[3]; until > now.Unix() && offer.Kind == 1 && offer.Item == 10149666 && offer.Value > 0 && offer.Value <= 100 {
		bonus += uint32(offer.Value)
	}
	return bonus, nil
}
