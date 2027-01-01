package characters

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"fmt"
	"time"
)

const CubeNone byte = 255
const cubeContractSchema = `CREATE TABLE IF NOT EXISTS cube_contract_native(character_id INTEGER PRIMARY KEY,selection INTEGER NOT NULL CHECK(selection BETWEEN 0 AND 255),changed_at INTEGER NOT NULL CHECK(changed_at>=0),dungeon_run TEXT NOT NULL,dungeon_changes INTEGER NOT NULL CHECK(dungeon_changes>=0));
CREATE TABLE IF NOT EXISTS cube_contract_receipt(character_id INTEGER NOT NULL,operation TEXT NOT NULL,hash BLOB NOT NULL,response INTEGER NOT NULL,PRIMARY KEY(character_id,operation));
CREATE TABLE IF NOT EXISTS cube_contract_consumption(character_id INTEGER PRIMARY KEY,selection INTEGER NOT NULL,run TEXT NOT NULL,last_ms INTEGER NOT NULL);`

type CubeContractState struct {
	Selection byte
	ChangedAt int64
	Run       string
	Changes   uint32
}

func (s *Store) RestoreCubeContract(ctx context.Context, role int64, rules *catalog.CubeContractCatalog) error {
	if rules == nil {
		return fmt.Errorf("cube rules unavailable")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	var account string
	if e = tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&account); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, cubeContractSchema); e != nil {
		return e
	}
	var exists bool
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM cube_contract_native WHERE character_id=?)", role).Scan(&exists); e != nil {
		return e
	}
	if exists {
		return tx.Commit()
	}
	old, e := legacyAccountOwner(ctx, tx, account)
	if e != nil {
		return e
	}
	st := CubeContractState{Selection: CubeNone}
	if e = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='legacy_character_cube_contract')").Scan(&exists); e != nil {
		return e
	}
	if exists && old != 0 {
		e = tx.QueryRowContext(ctx, "SELECT x.selection,x.changed_at,x.dungeon_run,x.dungeon_changes FROM legacy_character_cube_contract x JOIN legacy_character l ON x.character_id=l.character_id WHERE x.character_id=? AND l.account_id=?", role, old).Scan(&st.Selection, &st.ChangedAt, &st.Run, &st.Changes)
		if e != nil && e != sql.ErrNoRows {
			return e
		}
		if st.Selection != CubeNone {
			if _, ok := rules.Choice(st.Selection); !ok {
				return fmt.Errorf("invalid migrated cube selection")
			}
		}
		if st.ChangedAt < 0 || len(st.Run) > 256 || st.Changes > rules.DungeonChanges {
			return fmt.Errorf("invalid migrated cube cooldown")
		}
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO cube_contract_native VALUES(?,?,?,?,?)", role, st.Selection, st.ChangedAt, st.Run, st.Changes); e != nil {
		return e
	}
	return tx.Commit()
}
func cubeStateTx(ctx context.Context, tx *sql.Tx, role int64) (CubeContractState, error) {
	var st CubeContractState
	e := tx.QueryRowContext(ctx, "SELECT selection,changed_at,dungeon_run,dungeon_changes FROM cube_contract_native WHERE character_id=?", role).Scan(&st.Selection, &st.ChangedAt, &st.Run, &st.Changes)
	return st, e
}
func cubePremium(ctx context.Context, tx *sql.Tx, role int64, now time.Time) (string, bool, error) {
	var account string
	if e := tx.QueryRowContext(ctx, "SELECT account FROM characters WHERE id=? AND account<>'' AND account NOT LIKE 'deleted:%'", role).Scan(&account); e != nil {
		return "", false, e
	}
	var exists bool
	if e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM sqlite_schema WHERE name='account_shop_contracts_cn')").Scan(&exists); e != nil || !exists {
		return account, false, e
	}
	var active bool
	e := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM account_shop_contracts_cn WHERE account=? AND kind=? AND expires>?)", account, catalog.CubeContractPremium, now.Unix()).Scan(&active)
	return account, active, e
}
func (s *Store) CubeContractCurrent(ctx context.Context, role int64, rules *catalog.CubeContractCatalog, now time.Time) (byte, error) {
	tx, e := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if e != nil {
		return CubeNone, e
	}
	defer tx.Rollback()
	_, active, e := cubePremium(ctx, tx, role, now)
	if e != nil || !active {
		return CubeNone, e
	}
	st, e := cubeStateTx(ctx, tx, role)
	if e != nil {
		return CubeNone, e
	}
	if _, ok := rules.Choice(st.Selection); !ok {
		return CubeNone, nil
	}
	return st.Selection, tx.Commit()
}
func cubeReceipt(ctx context.Context, tx *sql.Tx, role int64, key string, identity []byte) (uint32, bool, error) {
	var h []byte
	var response uint32
	e := tx.QueryRowContext(ctx, "SELECT hash,response FROM cube_contract_receipt WHERE character_id=? AND operation=?", role, key).Scan(&h, &response)
	if e == sql.ErrNoRows {
		return 0, false, nil
	}
	if e != nil {
		return 0, false, e
	}
	sum := sha256.Sum256(identity)
	if !bytes.Equal(h, sum[:]) {
		return 0, false, fmt.Errorf("cube request replay conflict")
	}
	return response, true, nil
}
func cubeSave(ctx context.Context, tx *sql.Tx, role int64, key string, identity []byte, v uint32) error {
	h := sha256.Sum256(identity)
	_, e := tx.ExecContext(ctx, "INSERT INTO cube_contract_receipt VALUES(?,?,?,?)", role, key, h[:], v)
	return e
}
func (s *Store) SelectCubeContract(ctx context.Context, role int64, selection byte, run, key string, identity []byte, rules *catalog.CubeContractCatalog, now time.Time) (bool, error) {
	if rules == nil || key == "" || len(key) > 160 || len(identity) != 2 || identity[1] != selection || len(run) > 256 {
		return false, fmt.Errorf("invalid cube contract selection")
	}
	if _, ok := rules.Choice(selection); selection != CubeNone && !ok {
		return false, fmt.Errorf("invalid cube contract choice")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return false, e
	}
	defer tx.Rollback()
	if _, yes, e := cubeReceipt(ctx, tx, role, key, identity); e != nil || yes {
		return yes, e
	}
	_, active, e := cubePremium(ctx, tx, role, now)
	if e != nil || !active {
		return false, fmt.Errorf("cube contract inactive")
	}
	st, e := cubeStateTx(ctx, tx, role)
	if e != nil {
		return false, e
	}
	ms := now.UnixMilli()
	if ms < st.ChangedAt {
		return false, fmt.Errorf("stale cube selection time")
	}
	if st.Selection != selection {
		if st.ChangedAt != 0 && ms-st.ChangedAt < int64(rules.Cooldown) {
			return false, fmt.Errorf("cube selection cooling down")
		}
		changes := st.Changes
		if st.Run != run {
			changes = 0
		}
		if run != "" && changes >= rules.DungeonChanges {
			return false, fmt.Errorf("cube selection dungeon limit")
		}
		if run != "" {
			changes++
		} else {
			changes = 0
		}
		if _, e = tx.ExecContext(ctx, "UPDATE cube_contract_native SET selection=?,changed_at=?,dungeon_run=?,dungeon_changes=? WHERE character_id=?", selection, ms, run, changes, role); e != nil {
			return false, e
		}
	}
	if e = cubeSave(ctx, tx, role, key, identity, uint32(selection)); e != nil {
		return false, e
	}
	return false, tx.Commit()
}

// Only the authored shared material and quantity can be consumed in a real
// loaded scene. A verified free-material scene never takes an item; expired
// premium or wrong-slot requests never mint a client effect.
func (s *Store) ConsumeCubeContract(ctx context.Context, role int64, req DiscardRequest, run, key string, rules *catalog.CubeContractCatalog, now time.Time, free bool) (uint32, bool, error) {
	if rules == nil || run == "" || len(run) > 256 || key == "" || len(key) > 160 || len(req.Body) == 0 || req.Space != 0 || req.Reason != 3 && req.Reason != 5 {
		return 0, false, fmt.Errorf("invalid cube material request")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, false, e
	}
	defer tx.Rollback()
	if v, ok, e := cubeReceipt(ctx, tx, role, key, req.Body); e != nil || ok {
		return v, ok, e
	}
	account, active, e := cubePremium(ctx, tx, role, now)
	if e != nil || !active {
		return 0, false, fmt.Errorf("cube contract inactive")
	}
	st, e := cubeStateTx(ctx, tx, role)
	if e != nil {
		return 0, false, e
	}
	q, ok := rules.Choice(st.Selection)
	if !ok || q.Material != req.Template || q.Count != req.Count {
		return 0, false, fmt.Errorf("cube material does not match selected native effect")
	}
	slot, ok := catalog.SharedMaterialSlot(req.Template)
	if !ok || req.Slot != slot {
		return 0, false, fmt.Errorf("invalid shared cube slot")
	}
	a, enabled, e := sharedMaterialAccount(ctx, tx, role)
	if e != nil || !enabled || a != account {
		return 0, false, fmt.Errorf("shared materials inactive")
	}
	var priorSelection byte
	var last int64
	var priorRun string
	e = tx.QueryRowContext(ctx, "SELECT selection,run,last_ms FROM cube_contract_consumption WHERE character_id=?", role).Scan(&priorSelection, &priorRun, &last)
	if e != nil && e != sql.ErrNoRows {
		return 0, false, e
	}
	ms := now.UnixMilli()
	if e == nil && priorRun == run && priorSelection == st.Selection && ms-last < int64(q.Interval) {
		return 0, false, fmt.Errorf("cube effect interval not elapsed")
	}
	var remain uint32
	if free {
		remain, e = sharedMaterialBalance(ctx, tx, account, req.Template)
	} else {
		var v Item
		v, e = sharedMaterialChange(ctx, tx, account, req.Template, -int64(req.Count))
		remain = v.Quantity
	}
	if e != nil {
		return 0, false, e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO cube_contract_consumption VALUES(?,?,?,?) ON CONFLICT(character_id) DO UPDATE SET selection=excluded.selection,run=excluded.run,last_ms=excluded.last_ms", role, st.Selection, run, ms); e != nil {
		return 0, false, e
	}
	if e = cubeSave(ctx, tx, role, key, req.Body, remain); e != nil {
		return 0, false, e
	}
	return remain, false, tx.Commit()
}
