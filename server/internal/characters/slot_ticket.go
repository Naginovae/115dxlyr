package characters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"dnflocal/internal/catalog"
)

var (
	ErrSlotTicketUsed  = errors.New("slot already unlocked or quest already completed")
	ErrSlotTicketLevel = errors.New("slot ticket level or tutorial requirement not met")
)

const firstSlotTicket = 490710143

// [any quest clear] lists a retired quest followed by its CN replacement.
// Only the latter is in this catalog. The subsequent material quests are
// independent and do not belong to the ticket.
var slotTicketRules = [...]struct {
	legacy, quest, body uint16
	level               byte
}{
	{674, 649, 22, 60},
	{675, 650, 23, 65},
	{2635, 2636, 25, 90},
}

func IsSlotTicket(template uint32) bool {
	return template >= firstSlotTicket && template < firstSlotTicket+uint32(len(slotTicketRules))
}

func validSlotTicket(template uint32, tickets *catalog.UpgradeTicketCatalog, qc *catalog.QuestCatalog) bool {
	if !IsSlotTicket(template) || tickets == nil || qc == nil || !tickets.Source.PermanentItems || !qc.Source.PermanentItems ||
		qc.Source.Checksum == "" || qc.Source.Checksum != tickets.Source.Checksum {
		return false
	}
	idx := template - firstSlotTicket
	r := slotTicketRules[idx]
	item, ok := tickets.StackableDef(template)
	if !ok || item.Kind != "[etc]" || item.MinimumLevel != int32(r.level) {
		return false
	}
	action := catalog.SectionTokens(item.Source, "[action type]")
	place := catalog.SectionTokens(item.Source, "[action usable place]")
	packet := catalog.SectionTokens(item.Source, "[use action packet]")
	if len(action) != 3 || action[0].Text != "[any quest clear]" || action[1].Type != 0 || action[1].Value != int32(r.legacy) ||
		action[2].Type != 0 || action[2].Value != int32(r.quest) || len(place) != 1 || place[0].Text != "[village]" ||
		len(packet) != 1 || packet[0].Type != 0 || packet[0].Value != 0 {
		return false
	}
	if _, live := qc.Quests[uint32(r.legacy)]; live {
		return false
	}
	d, ok := qc.Quests[uint32(r.quest)]
	reward := catalog.SectionTokens(d.Script, "[reward type]")
	return ok && d.ID == uint32(r.quest) && d.Kind == "[meet npc]" && d.Grade == "[side]" &&
		d.MinimumLevel == uint32(r.level) && d.MaximumLevel >= 115 && len(d.Jobs) == 1 && d.Jobs[0] == "[all]" &&
		len(d.GrowTypes) == 1 && d.GrowTypes[0] == -1 && len(d.Prerequisites) == 0 && len(d.PrerequisiteGroups) == 0 && len(d.CollisionQuests) == 0 &&
		len(reward) == 1 && reward[0].Text == "[slot expansion]" && len(d.RewardCells) == 1 && d.RewardCells[0].Type == 0 && d.RewardCells[0].Value == int32(idx)
}

// completeSlotQuestTx is shared with offline role initialization. The
// caller must verify eligibility before issuing a paid completion.
func completeSlotQuestTx(ctx context.Context, tx *sql.Tx, id int64, source string, quest uint16, idx int, xp uint64, level byte) error {
	if err := UnlockEquipmentSlotTx(ctx, tx, id, idx); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO quests(character_id,quest_id,source,status,remaining)
		VALUES(?,?,?,'completed',0) ON CONFLICT(character_id,quest_id)
		DO UPDATE SET status='completed',remaining=0 WHERE quests.source=excluded.source`, id, quest, source); err != nil {
		return err
	}
	slot := byte(idx)
	b, err := json.Marshal(QuestReceipt{Quest: quest, Total: xp, Level: level, SlotExpansion: &slot})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO quest_receipts(character_id,quest_id,source,receipt)
		VALUES(?,?,?,?) ON CONFLICT(character_id,quest_id) DO NOTHING`, id, quest, source, string(b))
	return err
}

func (s *Store) UseSlotTicket(ctx context.Context, id int64, slot uint16, template uint32, tickets *catalog.UpgradeTicketCatalog, qc *catalog.QuestCatalog) (Item, error) {
	if !validSlotTicket(template, tickets, qc) {
		return Item{}, fmt.Errorf("unverified slot ticket %d", template)
	}
	idx := int(template - firstSlotTicket)
	r, source := slotTicketRules[idx], qc.Source.Checksum
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, err
	}
	defer tx.Rollback()
	var level byte
	var xp uint64
	err = tx.QueryRowContext(ctx, `SELECT c.level,coalesce(x.total,0) FROM characters c
		JOIN tutorial_progress t ON t.character_id=c.id AND t.complete=1 AND t.source=?
		LEFT JOIN experience x ON x.character_id=c.id WHERE c.id=? AND c.account='local-stage1'`, source, id).Scan(&level, &xp)
	if err == sql.ErrNoRows {
		return Item{}, ErrSlotTicketLevel
	}
	if err != nil {
		return Item{}, err
	}
	if level < r.level {
		return Item{}, ErrSlotTicketLevel
	}
	flags, err := equipmentSlotFlags(ctx, tx, id)
	if err != nil {
		return Item{}, err
	}
	if EquipmentSlotUnlocked(flags, r.body) {
		return Item{}, ErrSlotTicketUsed
	}
	var blocked bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM quests WHERE character_id=? AND quest_id=?
		AND (status NOT IN ('accepted','abandoned') OR source<>?))
		OR EXISTS(SELECT 1 FROM quest_receipts WHERE character_id=? AND quest_id=?)`, id, r.quest, source, id, r.quest).Scan(&blocked)
	if err != nil {
		return Item{}, err
	}
	if blocked {
		return Item{}, ErrSlotTicketUsed
	}
	item, err := consumeMedicine(ctx, tx, id, slot, template)
	if err != nil {
		return Item{}, err
	}
	if err := completeSlotQuestTx(ctx, tx, id, source, r.quest, idx, xp, level); err != nil {
		return Item{}, err
	}
	if err := tx.Commit(); err != nil {
		return Item{}, err
	}
	return item, nil
}
