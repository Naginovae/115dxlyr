package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"errors"
	"fmt"
	"time"
)

const guildTrainerNPC567 uint32 = 400001064

var ErrGuildTrainerPrerequisite = errors.New("purchase lower trainer tiers first")

func trainerDef567(r *catalog.GuildProgressRules, id uint32) (catalog.GuildBenefitRule, bool) {
	if r == nil || id < 5001 || id > 5016 {
		return catalog.GuildBenefitRule{}, false
	}
	b, ok := r.Benefits[id]
	kinds := []string{"guild trainer attack raid buff", "guild trainer critical raid buff", "guild trainer speed raid buff", "guild trainer attribute raid buff"}
	tier := int((id-5001)%4 + 1)
	return b, ok && b.NPC == guildTrainerNPC567 && b.MinLevel == tier && !b.Common && b.Type == kinds[(id-5001)/4] && b.Cost1Kind == "member coins" && b.Cost2Kind == "gold" && b.Cost1 > 0 && b.Cost2 > 0 && b.DurationMinutes == 0 && len(b.Params) == 3 && b.Params[0] == 1281 && b.Params[1] == tier && b.Params[2] > 0
}
func guildTrainerStates567(raw [16]byte, coach GuildHallNPC, now time.Time) [16]byte {
	var out [16]byte
	if coach.Contract <= now.Unix() {
		return out
	}
	// Each four-tier category is independent. State 1 is the next
	// purchasable tier, state 0 is unavailable. Preserve every previously
	// purchased tier (2/3), including historical non-contiguous saves.
	prefixPurchased := true
	for i, state := range raw {
		if i%4 == 0 {
			prefixPurchased = true
		}
		if i%4+1 > coach.Level {
			continue
		}
		if state >= 2 && state <= 3 {
			out[i] = state
		} else {
			if prefixPurchased {
				out[i] = 1
			}
			prefixPurchased = false
		}
	}
	return out
}

// Native N1814 owns trainer selection state; current PVF owns the actual
// raid effects. Do not add a second generic N473 or server panel stat bonus.
func (s *Store) GuildTrainerAction567(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, unlock bool, ids []uint32, key string, now time.Time) (GuildProgressResult, error) {
	var out GuildProgressResult
	if key == "" || role <= 0 || unlock && len(ids) != 1 || len(ids) > 12 {
		return out, ErrGuildInvalid
	}
	selected := map[int]uint32{}
	for _, id := range ids {
		if _, ok := trainerDef567(r, id); !ok {
			return out, ErrGuildInvalid
		}
		selected[int(id-5001)/4] = id
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if e = guildOwns(ctx, tx, account, role); e != nil {
		return out, e
	}
	guild, _, e := guildMembership(ctx, tx, role)
	if e != nil {
		return out, e
	}
	if guild == 0 {
		return out, ErrGuildPermission
	}
	out.GuildID = guild
	if e = ensureGuildHallState(ctx, tx); e != nil {
		return out, e
	}
	if e = guildSettleNPCs(ctx, tx, guild, now); e != nil {
		return out, e
	}
	f := fmt.Sprintf("guild-trainer:%d:%t:%v", guild, unlock, ids)
	if prior, replayed, e := guildReplay(ctx, tx, account, role, key, f); e != nil {
		return out, e
	} else if replayed {
		if prior != guild {
			return out, ErrGuildConflict
		}
		out.Replayed = true
		return out, tx.Commit()
	}
	coach, e := guildNPCRead(ctx, tx, guild, guildTrainerNPC567)
	if e != nil {
		return out, e
	}
	if coach.Contract <= now.Unix() || coach.Finish > now.Unix() {
		return out, ErrGuildNPCCondition
	}
	if unlock {
		b, _ := trainerDef567(r, ids[0])
		if b.MinLevel > coach.Level {
			return out, ErrGuildNPCCondition
		}
		index := ids[0] - 5001
		var state int
		e = tx.QueryRowContext(ctx, "SELECT state FROM guild_hall_trainer_v7 WHERE guild_id=? AND character_id=? AND slot_index=?", guild, role, index).Scan(&state)
		if e != nil && e != sql.ErrNoRows {
			return out, e
		}
		if state > 3 {
			return out, ErrGuildConflict
		}
		if state < 2 {
			// A new purchase requires every prior tier in this same category.
			// Existing purchases are deliberately grandfathered above, with
			// no retroactive debit or newly granted prerequisite.
			var prior int
			groupStart := index - index%4
			if e = tx.QueryRowContext(ctx, "SELECT count(*) FROM guild_hall_trainer_v7 WHERE guild_id=? AND character_id=? AND slot_index>=? AND slot_index<? AND state IN (2,3)", guild, role, groupStart, index).Scan(&prior); e != nil {
				return out, e
			}
			if prior != int(index%4) {
				return out, ErrGuildTrainerPrerequisite
			}
			if e = guildBenefitCost(ctx, tx, guild, role, b.Cost1Kind, b.Cost1); e != nil {
				return out, e
			}
			if e = guildBenefitCost(ctx, tx, guild, role, b.Cost2Kind, b.Cost2); e != nil {
				return out, e
			}
			if _, e = tx.ExecContext(ctx, "INSERT INTO guild_hall_trainer_v7 VALUES(?,?,?,2) ON CONFLICT(guild_id,character_id,slot_index) DO UPDATE SET state=2", guild, role, index); e != nil {
				return out, e
			}
			out.Applied = true
			out.BagChanged = true
		}
	} else {
		// Validate entire selection before altering any existing state. One tier
		// per group; the last encoded entry wins, matching native legacy semantics.
		for _, id := range selected {
			b, _ := trainerDef567(r, id)
			if b.MinLevel > coach.Level {
				return out, ErrGuildNPCCondition
			}
			var state int
			e = tx.QueryRowContext(ctx, "SELECT state FROM guild_hall_trainer_v7 WHERE guild_id=? AND character_id=? AND slot_index=?", guild, role, id-5001).Scan(&state)
			if e != nil || state < 2 || state > 3 {
				return out, ErrGuildInvalid
			}
		}
		// A repeated click with a new request identity can be successful but
		// need not rewrite the same selection. Report whether an actual
		// change happened, separately from duplicate packet replay.
		rows, err := tx.QueryContext(ctx, "SELECT slot_index FROM guild_hall_trainer_v7 WHERE guild_id=? AND character_id=? AND state=3", guild, role)
		if err != nil {
			return out, err
		}
		current := map[uint32]bool{}
		for rows.Next() {
			var slot uint32
			if err = rows.Scan(&slot); err != nil {
				rows.Close()
				return out, err
			}
			current[slot+5001] = true
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		changed := len(current) != len(selected)
		for _, id := range selected {
			if !current[id] {
				changed = true
			}
		}
		if changed {
			if _, e = tx.ExecContext(ctx, "UPDATE guild_hall_trainer_v7 SET state=2 WHERE guild_id=? AND character_id=? AND state=3", guild, role); e != nil {
				return out, e
			}
			for _, id := range selected {
				if _, e = tx.ExecContext(ctx, "UPDATE guild_hall_trainer_v7 SET state=3 WHERE guild_id=? AND character_id=? AND slot_index=? AND state=2", guild, role, id-5001); e != nil {
					return out, e
				}
			}
			out.Applied = true
		}
	}
	if e = storeGuildReplay(ctx, tx, account, role, key, f, guild); e != nil {
		return out, e
	}
	return out, tx.Commit()
}

// GuildTrainerMatch567 is a read-only selection for one native dungeon match.
// Values identify what the client's guild_npc_trainer_buff must actually
// apply. Unlock state 2 is a purchased option, not an applied bonus.
type GuildTrainerMatch567 struct {
	Buff                              uint32
	States                            [16]byte
	Attack, Critical, Speed, FourStat int
}

func (s *Store) GuildTrainerMatchState567(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, now time.Time) (GuildTrainerMatch567, error) {
	var out GuildTrainerMatch567
	if r == nil || r.TrainerMatchBuff != 1281 {
		return out, nil
	}
	h, e := s.GuildHallDisplay(ctx, account, role, now)
	if errors.Is(e, ErrGuildPermission) {
		return out, nil
	}
	if e != nil {
		return out, e
	}
	var coach GuildHallNPC
	for _, n := range h.NPCs {
		if n.ID == guildTrainerNPC567 {
			coach = n
			break
		}
	}
	if coach.Contract <= now.Unix() || coach.Finish > now.Unix() || coach.Level < 1 || coach.Level > 4 {
		return out, nil
	}
	var seen [4]bool
	out.States = h.Trainer
	for i, state := range h.Trainer {
		if state != 3 {
			continue
		}
		g := i / 4
		if seen[g] {
			return GuildTrainerMatch567{}, fmt.Errorf("multiple selected trainer tiers")
		}
		seen[g] = true
		b, ok := trainerDef567(r, uint32(5001+i))
		if !ok || b.MinLevel > coach.Level || b.Params[0] != int(r.TrainerMatchBuff) {
			return GuildTrainerMatch567{}, fmt.Errorf("unverified trainer tier %d", i)
		}
		switch g {
		case 0:
			out.Attack = b.Params[2]
		case 1:
			out.Critical = b.Params[2]
		case 2:
			out.Speed = b.Params[2]
		case 3:
			out.FourStat = b.Params[2]
		}
		out.Buff = r.TrainerMatchBuff
	}
	return out, nil
}
