package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

func guildBenefitCost(ctx context.Context, tx *sql.Tx, id, role int64, kind string, cost int) error {
	if cost == 0 {
		return nil
	}
	if cost < 0 {
		return ErrGuildInvalid
	}
	switch kind {
	case "public funds":
		return guildChargeCurrency(ctx, tx, id, role, 0, cost)
	case "member coins":
		return guildChargeCurrency(ctx, tx, id, role, 2, cost)
	case "gold":
		res, e := tx.ExecContext(ctx, "UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold>=?", cost, role, cost)
		if e != nil {
			return e
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return ErrGuildFunds
		}
		return nil
	}
	return ErrGuildInvalid
}
func (s *Store) CraftGuildBenefit(ctx context.Context, account string, role int64, r *catalog.GuildProgressRules, npc, benefit uint32, key string, now time.Time) (GuildProgressResult, error) {
	var out GuildProgressResult
	if r == nil || key == "" {
		return out, ErrGuildInvalid
	}
	def, ok := r.Benefits[benefit]
	if !ok || def.NPC != npc || len(def.Params) < 2 {
		return out, ErrGuildInvalid
	}
	if def.Type != "pure will crystal craft" && def.Type != "crafting item" {
		return out, ErrGuildInvalid
	}
	if def.Type == "crafting item" {
		if _, ok := r.DeferredRewards[uint32(def.Params[0])]; ok {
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
	if id == 0 || def.Common && rank > 2 {
		return out, ErrGuildPermission
	}
	out.GuildID = id
	if e = ensureGuildHallState(ctx, tx); e != nil {
		return out, e
	}
	if e = guildSettleNPCs(ctx, tx, id, now); e != nil {
		return out, e
	}
	f := fmt.Sprintf("guild-craft:%d:%d:%d", id, npc, benefit)
	if prev, replay, e := guildReplay(ctx, tx, account, role, key, f); e != nil {
		return out, e
	} else if replay {
		if prev != id {
			return out, ErrGuildConflict
		}
		return out, tx.Commit()
	}
	n, e := guildNPCRead(ctx, tx, id, npc)
	if e != nil {
		return out, e
	}
	if n.Finish > now.Unix() {
		return out, ErrGuildNPCBusy
	}
	if n.Level < def.MinLevel || npc >= 400001064 && n.Contract <= now.Unix() {
		return out, ErrGuildNPCCondition
	}
	if e = guildBenefitCost(ctx, tx, id, role, def.Cost1Kind, def.Cost1); e != nil {
		return out, e
	}
	if e = guildBenefitCost(ctx, tx, id, role, def.Cost2Kind, def.Cost2); e != nil {
		return out, e
	}
	if def.Type == "pure will crystal craft" {
		var was int
		if e = tx.QueryRowContext(ctx, "SELECT crystal FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&was); e != nil {
			return out, e
		}
		if def.Params[1] <= 0 || was+def.Params[1] > r.MaxCrystal {
			return out, ErrGuildInvalid
		}
		if _, e = tx.ExecContext(ctx, "UPDATE guild_hall_v7 SET crystal=crystal+? WHERE guild_id=?", def.Params[1], id); e != nil {
			return out, e
		}
	} else {
		item, ok := r.RewardItems[uint32(def.Params[0])]
		if !ok || def.Params[1] <= 0 {
			return out, ErrGuildInvalid
		}
		out.BagChanged, out.MailChanged, e = guildTryDeliver(ctx, tx, role, "craft:"+key, item, uint32(def.Params[1]), now.Unix())
		if e != nil {
			return out, e
		}
	}
	owner := role
	if def.Common {
		owner = 0
	}
	minutes := def.DurationMinutes
	if minutes <= 0 {
		minutes = 30
	}
	until := now.Add(time.Duration(minutes) * time.Minute).Unix()
	if _, e = tx.ExecContext(ctx, "INSERT INTO guild_hall_benefit_v7 VALUES(?,?,?,1,?) ON CONFLICT(guild_id,character_id,benefit_id) DO UPDATE SET count_val=MIN(65535,count_val+1),expire_at=excluded.expire_at", id, owner, benefit, until); e != nil {
		return out, e
	}
	if e = storeGuildReplay(ctx, tx, account, role, key, f, id); e != nil {
		return out, e
	}
	out.BagChanged = out.BagChanged || def.Cost1Kind == "gold" || def.Cost2Kind == "gold" || def.Cost1Kind == "member coins" || def.Cost2Kind == "member coins"
	out.Applied = true
	return out, tx.Commit()
}
