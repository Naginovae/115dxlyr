package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"fmt"
	"time"
)

// Current client N2698 reader 1478c7130 reads 24 bytes. Its first dword
// goes to native CTP slot indexer 14899b2e0, NOT a dungeon id. Initialize
// the lobby with the actual current monthly slot and only this role's
// saved known-score components. Zero hit is an unmeasured field, not an
// official complete score or a qualification for ranking awards.
func nightmareTownScore567(store *characters.Store, role int64, rule catalog.Conquest, now time.Time) (entryPacket, error) {
	var out entryPacket
	if store == nil || role <= 0 || rule.Content != 32 || len(rule.Stages) != 2 || rule.Stages[0].DungeonID != 100004530 || rule.Stages[1].DungeonID != 100004531 || now.IsZero() || rule.RotationStart.IsZero() {
		return out, fmt.Errorf("invalid Nightmare town score context")
	}
	rotation := rule.RotationIndex(now)
	route := rule.RouteAt(rotation)
	if len(route) != 1 {
		return out, fmt.Errorf("invalid Nightmare monthly rotation")
	}
	view := gamewire.ConquestState{Content: 32, Dungeon: route[0].DungeonID, Rotation: uint32(rotation)}
	period := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour).Format("M:2006-01")
	rows, e := store.NightmareKnownScores(context.Background(), period, view.Dungeon)
	if e != nil {
		return out, e
	}
	for _, row := range rows {
		if row.Role == role {
			view.KillScore, view.TimePenalty, view.PotionPenalty, view.DiePenalty = row.Kill, row.Time, row.Recovery, row.Death
			break
		}
	}
	p := view.NightmareScore()
	return entryPacket{"nightmare_town_score", p.Kind, p.ID, p.Body}, nil
}

// Historical monthly mail is checked on a real validated Seria-room login
// before the ordinary mailbox alarm snapshot. No temporary challenge town,
// client-selected address, or current-month completion can trigger it.
func nightmareSeriaMonthlyMail567(store *characters.Store, town *world.Session, course *conquestCourse, a *pvf.Archive, tickets *catalog.UpgradeTicketCatalog, now time.Time) (characters.NightmareMonthlyResult567, error) {
	var no characters.NightmareMonthlyResult567
	if town == nil || town.Transient || town.Position.Town != 38 || town.Position.Area != 1 || town.Role.ID <= 0 || course == nil || !course.nightmareNative {
		return no, nil
	}
	if e := town.Validate(town.Position); e != nil {
		return no, e
	}
	rules, e := catalog.ReadNightmareMonthlyRules567(a)
	if e != nil {
		return no, e
	}
	resolve := func(id uint32) (characters.MailAttachment, error) {
		d, ok := tickets.StackableDef(id)
		if !ok || !d.Stackable || d.Kind == "" {
			return characters.MailAttachment{}, fmt.Errorf("missing sourced Nightmare reward %d", id)
		}
		return characters.MailAttachment{Template: id, Kind: d.Kind, StackLimit: d.StackLimit}, nil
	}
	return store.DeliverNightmareMonthlyRoleMail567(context.Background(), course.rule, rules, town.Role.ID, now, true, resolve)
}
