package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"time"
)

type ExpertEnchantResult567 struct {
	Outcome catalog.ExpertEnchantOutcome567
	Card    uint32
	Target  uint32
}

// C593: use real slots, card, recipe and server-validated target. Receipt,
// materials, card, successful equipment change and experience share one tx.
func (s *Store) ExpertEnchant567(ctx context.Context, role int64, key string, body []byte, rules *catalog.OrdinaryEnchant, job string, expectedSource string, draw func(int) int) (ExpertEnchantResult567, error) {
	var out ExpertEnchantResult567
	if role <= 0 || role > 65535 || key == "" || len(body) != 16 || binary.LittleEndian.Uint16(body) != uint16(role) || body[6] != 2 || body[10] != 0 || !bytes.Equal(body[13:], []byte{0, 0, 0}) {
		return out, fmt.Errorf("invalid expert enchant request")
	}
	recipe := binary.LittleEndian.Uint32(body[2:])
	space := body[7]
	slot := binary.LittleEndian.Uint16(body[8:])
	cardSlot := binary.LittleEndian.Uint16(body[11:])
	first, last, ok := StackableSlotRange("[material expert job]")
	if !ok || cardSlot < first || cardSlot > last || !enchantTargetSlot(space, slot) {
		return out, fmt.Errorf("invalid expert enchant positions")
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	key = "expert-enchant:" + key
	hash := sha256.Sum256(body)
	now := time.Now().UTC().Format(time.RFC3339Nano)
	res, err := tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) SELECT id,?,?,x'',? FROM characters WHERE id=? AND account='local-stage1' ON CONFLICT(character_id,operation_key) DO NOTHING`, key, hash[:], now, role)
	if err != nil {
		return out, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return out, err
	}
	if n == 0 {
		var saved, raw []byte
		if err = tx.QueryRowContext(ctx, `SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?`, role, key).Scan(&saved, &raw); err != nil {
			return out, err
		}
		if !bytes.Equal(saved, hash[:]) {
			return out, fmt.Errorf("conflicting enchant replay")
		}
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	var level, profession, kind byte
	var options []byte
	var raw, source string
	if err = tx.QueryRowContext(ctx, `SELECT c.level,c.profession,c.options,e.kind,e.state,e.source FROM characters c JOIN expert_job_v121 e ON e.character_id=c.id WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&level, &profession, &options, &kind, &raw, &source); err != nil {
		return out, err
	}
	var state catalog.ExpertInitial
	if err = json.Unmarshal([]byte(raw), &state); err != nil || kind != 1 || state.Type != 1 {
		return out, fmt.Errorf("missing enchanter profession")
	}
	card, target, err := enchantItems(ctx, tx, role, cardSlot, space, slot)
	if err != nil {
		return out, err
	}
	rarity, err := rules.ValidateExpertCard567(card.Template, target.Template, 0, profession, CreationGrowth(options), job)
	if err != nil {
		return out, err
	}
	outcome, err := catalog.RollExpertEnchant567(state, level, recipe, card.Template, rarity, draw)
	if err != nil {
		return out, err
	}
	costs := make([]DungeonEntryCost, 0, len(outcome.Materials))
	for _, m := range outcome.Materials {
		if m.Item == card.Template || m.Item == target.Template {
			return out, fmt.Errorf("enchant material overlaps card or target")
		}
		costs = append(costs, DungeonEntryCost{Amount: m.Count, Alternatives: []DungeonEntryMaterial{{Template: m.Item}}})
	}
	if _, err = planDungeonMaterials(ctx, tx, role, costs, true); err != nil {
		return out, err
	}
	if card.Quantity == 1 {
		err = expertChangeOne567(ctx, tx, `DELETE FROM stackable_items WHERE character_id=? AND slot=? AND template=? AND quantity=?`, role, card.Slot, card.Template, card.Quantity)
	} else {
		err = expertChangeOne567(ctx, tx, `UPDATE stackable_items SET quantity=quantity-1 WHERE character_id=? AND slot=? AND template=? AND quantity=?`, role, card.Slot, card.Template, card.Quantity)
	}
	if err != nil {
		return out, err
	}
	if outcome.Success {
		enchant := EnchantResult{Card: card.Template, Title: rules.IsTitle(target.Template)}
		if !enchant.valid(space, slot) {
			return out, fmt.Errorf("incompatible enchant item slot")
		}
		enchant.apply(target.State)
		if err = expertChangeOne567(ctx, tx, `INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,?) ON CONFLICT(item_id) DO UPDATE SET state=excluded.state,updated_at=excluded.updated_at WHERE item_growth.character_id=excluded.character_id`, target.ID, role, target.State, now); err != nil {
			return out, err
		}
		// Only the confirmed 11009 native enchanter practice, never arbitrary
		// custom quests or client C33 claims. On success and after its required hand-in.
		if expectedSource != "" && source == expectedSource {
			if _, err = tx.ExecContext(ctx, `UPDATE quests SET remaining=0 WHERE character_id=? AND quest_id=11009 AND source=? AND status='accepted' AND remaining>0 AND EXISTS(SELECT 1 FROM quests p WHERE p.character_id=quests.character_id AND p.source=quests.source AND p.quest_id=11019 AND p.status='completed')`, role, expectedSource); err != nil {
				return out, err
			}
		}
	}
	projected, err := json.Marshal(outcome.State)
	if err != nil {
		return out, err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE expert_job_v121 SET state=? WHERE character_id=? AND kind=1 AND state=?`, string(projected), role, raw); err != nil {
		return out, err
	}
	out = ExpertEnchantResult567{outcome, card.Template, target.Template}
	receipt, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE item_use_replay SET response=? WHERE character_id=? AND operation_key=?`, receipt, role, key); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
