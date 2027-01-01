package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
	"time"
)

type ExpertMachineResult567 struct {
	State      catalog.ExpertInitial
	Gold, Cost uint32
}

func (s *Store) ProjectedExpertJob567(ctx context.Context, role int64) (catalog.ExpertInitial, error) {
	state, err := s.ExpertJob(ctx, role)
	if err != nil || state.Type == 0 {
		return state, err
	}
	var level byte
	if err = s.db.QueryRowContext(ctx, `SELECT level FROM characters WHERE id=? AND account='local-stage1'`, role).Scan(&level); err != nil {
		return state, err
	}
	return catalog.ProjectExpert567(state, level), nil
}

// Persistent transaction receipt uses the same existing item replay table.
// All fees and state changes commit together; the request never supplies costs.
func (s *Store) MaintainExpertMachine567(ctx context.Context, role int64, key string, opcode uint16) (ExpertMachineResult567, error) {
	var out ExpertMachineResult567
	if role <= 0 || key == "" || (opcode != 236 && opcode != 240) {
		return out, fmt.Errorf("invalid expert machine operation")
	}
	key = "expert-machine:" + key
	hash := sha256.Sum256([]byte{byte(opcode), byte(opcode >> 8)})
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO item_use_replay(character_id,operation_key,request_hash,response,created_at) VALUES(?,?,?,x'',?) ON CONFLICT(character_id,operation_key) DO NOTHING`, role, key, hash[:], time.Now().UTC().Format(time.RFC3339Nano))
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
			return out, fmt.Errorf("conflicting expert operation")
		}
		err = json.Unmarshal(raw, &out)
		return out, err
	}
	if _, err = tx.ExecContext(ctx, expertStateTable); err != nil {
		return out, err
	}
	var level byte
	var kind byte
	var raw string
	if err = tx.QueryRowContext(ctx, `SELECT c.level,e.kind,e.state FROM characters c JOIN expert_job_v121 e ON e.character_id=c.id WHERE c.id=? AND c.account='local-stage1'`, role).Scan(&level, &kind, &raw); err != nil {
		return out, err
	}
	var before catalog.ExpertInitial
	if err = json.Unmarshal([]byte(raw), &before); err != nil || kind != before.Type {
		return out, fmt.Errorf("invalid saved expert state")
	}
	quote, err := catalog.QuoteExpertMachine567(before, level, opcode == 240)
	if err != nil {
		return out, err
	}
	var gold uint32
	if err = tx.QueryRowContext(ctx, `SELECT gold FROM wallets WHERE character_id=?`, role).Scan(&gold); err != nil {
		return out, err
	}
	if gold < quote.Cost {
		return out, fmt.Errorf("insufficient expert repair gold")
	}
	out = ExpertMachineResult567{quote.After, gold - quote.Cost, quote.Cost}
	after, err := json.Marshal(out.State)
	if err != nil {
		return out, err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE wallets SET gold=gold-? WHERE character_id=? AND gold=?`, quote.Cost, role, gold); err != nil {
		return out, err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE expert_job_v121 SET state=? WHERE character_id=? AND kind=? AND state=?`, string(after), role, kind, raw); err != nil {
		return out, err
	}
	receipt, err := json.Marshal(out)
	if err != nil {
		return out, err
	}
	if err = expertChangeOne567(ctx, tx, `UPDATE item_use_replay SET response=? WHERE character_id=? AND operation_key=?`, receipt, role, key); err != nil {
		return out, err
	}
	return out, tx.Commit()
}
func expertChangeOne567(ctx context.Context, tx *sql.Tx, query string, args ...any) error {
	res, err := tx.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("expert transaction matched %d rows", n)
	}
	return nil
}
