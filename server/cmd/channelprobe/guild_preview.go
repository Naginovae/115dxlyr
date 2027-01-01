package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"fmt"
	"time"
)

// Read-only preview gated by an explicit flag and exact client build. C67
// and C1499 requests match actual 567 plaintext captures, and old native reply
// lengths match the current migrated roster. The 567 client still needs
// in-game receiver acceptance before enabling this in production.
func handleGuildQuery567(ctx context.Context, store *characters.Store, role characters.Role, op uint16, body []byte, server, channel byte, rules catalog.GuildRules, now time.Time, send func(byte, uint16, []byte) error, event func(map[string]any)) (bool, error) {
	if !gamewire.GuildReadQuery567(op, body) {
		return false, nil
	}
	switch op {
	case 67, 140:
		p, e := store.GuildProfile(ctx, "local-stage1", role.ID)
		if e != nil {
			return true, e
		}
		fame := map[int64]uint32{}
		if p != nil {
			for _, m := range p.Members {
				items, e := store.Items(ctx, m.CharacterID)
				if e != nil {
					return true, e
				}
				f, _ := wornFameForRole567(m.CharacterID, items, m.Level)
				fame[m.CharacterID] = f
			}
		}
		encoder := gamewire.GuildMembers67CN
		if op == 140 {
			encoder = gamewire.GuildMembers140CN
		}
		reply, e := encoder(p, server, map[int64]byte{role.ID: channel}, fame, rules.WeeklyContribAim, now)
		if e != nil {
			return true, e
		}
		if p != nil {
			grade, e := gamewire.GuildMemberGradeCN(p.Member.Rank)
			if e != nil {
				return true, e
			}
			if e = send(0, 127, grade); e != nil {
				return true, e
			}
		}
		if e = send(1, op, reply); e != nil {
			return true, e
		}
		event(map[string]any{"kind": "guild_readonly_preview", "command": op, "plain_bytes": len(reply)})
		return true, nil
	case 1498:
		p, e := store.GuildProfile(ctx, "local-stage1", role.ID)
		if e != nil {
			return true, e
		}
		if p == nil {
			return true, send(1, 1498, gamewire.GuildActionErrorCN(34))
		}
		all, e := store.GuildRankings(ctx, now, rules.WeeklyResetDay)
		if e != nil {
			return true, e
		}
		var current *characters.GuildRanking
		for i := range all {
			if all[i].ID == p.Guild.ID {
				current = &all[i]
				break
			}
		}
		reply, e := gamewire.GuildRanking1498CN(p.Guild.ID, current)
		if e != nil {
			return true, e
		}
		if e = send(1, 1498, reply); e != nil {
			return true, e
		}
		event(map[string]any{"kind": "guild_readonly_preview", "command": 1498, "plain_bytes": len(reply)})
		return true, nil
	case 1499:
		all, e := store.GuildRankings(ctx, now, rules.WeeklyResetDay)
		if e != nil {
			return true, e
		}
		reply, e := gamewire.GuildRanking1499CN(all)
		if e != nil {
			return true, e
		}
		if e = send(1, 1499, reply); e != nil {
			return true, e
		}
		event(map[string]any{"kind": "guild_readonly_preview", "command": 1499, "plain_bytes": len(reply)})
		return true, nil
	}
	return false, fmt.Errorf("unexpected guild query")
}
