package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"dnflocal/internal/catalog"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"time"
)

type ExpertCraftReceipt567 struct {
	State   catalog.ExpertInitial
	Outputs []DisjointResult
}

// Source-backed qualified recipe only. This core is intentionally not wired
// to a speculative 56.7 production command. It uses the existing owned bag
// placement and replay engine; failed delivery rolls back all material/XP.
func (s *Store) CraftExpert567(ctx context.Context, role int64, key string, id uint32, lookup func(uint32) (catalog.Item, bool), source string, draw func(int) int) (ExpertCraftReceipt567, error) {
	var out ExpertCraftReceipt567
	if role <= 0 || key == "" || lookup == nil {
		return out, fmt.Errorf("invalid expert craft request")
	}
	key = "expert-craft:" + key
	hash := sha256.Sum256(binary.LittleEndian.AppendUint32(nil, id))
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) SELECT id,?,?,x'',? FROM characters WHERE id=? AND account='local-stage1' ON CONFLICT(character_id,operation_key) DO NOTHING`, key, hash[:], time.Now().UTC().Format(time.RFC3339Nano), role)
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
			return out, fmt.Errorf("conflicting craft replay")
		}
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	var level, kind byte
	var raw, expertSource string
	if err = tx.QueryRowContext(ctx, `SELECT c.level,e.kind,e.state,e.source FROM characters c JOIN expert_job_v121 e ON e.character_id=c.id WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&level, &kind, &raw, &expertSource); err != nil {
		return out, err
	}
	var state catalog.ExpertInitial
	if err = json.Unmarshal([]byte(raw), &state); err != nil || kind != state.Type {
		return out, fmt.Errorf("invalid profession state")
	}
	quote, err := catalog.ExpertCraftQuote567(id, state, level)
	if err != nil {
		return out, err
	}
	gainLo, gainHi, err := catalog.ExpertCraftGuaranteedExperience567(quote, id, state, level)
	if err != nil {
		return out, err
	}
	if draw == nil {
		draw = rand.IntN
	}
	gain := gainLo
	if gainHi > gainLo {
		n := draw(int(gainHi - gainLo + 1))
		if n < 0 || n > int(gainHi-gainLo) {
			return out, fmt.Errorf("invalid profession draw")
		}
		gain += uint32(n)
	}
	costs := make([]DungeonEntryCost, 0, len(quote.Input))
	for _, m := range quote.Input {
		costs = append(costs, DungeonEntryCost{Amount: m.Count, Alternatives: []DungeonEntryMaterial{{Template: m.Item}}})
	}
	grants := make([]DisjointGrant, 0, len(quote.Output))
	for _, m := range quote.Output {
		definition, ok := lookup(m.Item)
		if !ok || !definition.Stackable {
			return out, fmt.Errorf("unknown craft output %d", m.Item)
		}
		grants = append(grants, DisjointGrant{Template: m.Item, Count: m.Count, Kind: definition.Kind, StackLimit: definition.StackLimit})
	}
	if _, err = planDungeonMaterials(ctx, tx, role, costs, true); err != nil {
		return out, err
	}
	rows, err := placeDisjointRewards(ctx, tx, role, grants)
	if err != nil {
		return out, err
	}
	state = catalog.AddExpertExperience567(state, level, gain)
	newRaw, err := json.Marshal(state)
	if err != nil {
		return out, err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE expert_job_v121 SET state=? WHERE character_id=? AND kind=? AND state=?`, string(newRaw), role, kind, raw); err != nil {
		return out, err
	}
	// Actual quest material rewards correspond exactly to these two recipes.
	// Keep this core gated until the correct V7 crafting wire is known.
	if source != "" && source == expertSource {
		var quest, prior uint16
		switch id {
		case 2600149:
			quest, prior = 11015, 11014
		case 2600083:
			quest, prior = 11018, 11017
		}
		if quest != 0 {
			if _, err = tx.ExecContext(ctx, `UPDATE quests SET remaining=0 WHERE character_id=? AND quest_id=? AND source=? AND status='accepted' AND remaining>0 AND EXISTS(SELECT 1 FROM quests p WHERE p.character_id=quests.character_id AND p.source=quests.source AND p.quest_id=? AND p.status='completed')`, role, quest, source, prior); err != nil {
				return out, err
			}
		}
	}
	out = ExpertCraftReceipt567{state, rows}
	receipt, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE item_use_replay SET response=? WHERE character_id=? AND operation_key=?`, receipt, role, key); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
