package characters

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
)

// All three V5 creatures start at level 1 and stop at level 50. The first
// PVF threshold unlocks level 2. The last caps experience at level 50.
type creatureLevels [50]uint32

// SetCreatureThresholds installs a private copy of creature/exptable.tbl.
// Without the catalog (older servers, GM tools) no experience is fabricated.
func (s *Store) SetCreatureThresholds(levels []uint32) error {
	var thresholds creatureLevels
	if len(levels) < len(thresholds) || len(levels) > 255 {
		return fmt.Errorf("invalid creature experience table length %d", len(levels))
	}
	for i, n := range levels {
		if n == 0 || i > 0 && levels[i-1] >= n {
			return fmt.Errorf("invalid creature experience at row %d", i+1)
		}
	}
	copy(thresholds[:], levels)
	s.creatureThresholds.Store(&thresholds)
	return nil
}

// One point of spent fatigue gives one experience point to the active
// creature only. The fatigue transaction owns the replay key and rollback.
func (s *Store) grantCreatureExperienceTx(ctx context.Context, tx *sql.Tx, role int64, spent uint16) error {
	levels := s.creatureThresholds.Load()
	if spent == 0 || levels == nil {
		return nil
	}
	var id int64
	var template, xp uint32
	maximum := levels[len(levels)-1]
	err := tx.QueryRowContext(ctx, `SELECT i.id,i.template,p.experience
  FROM items i JOIN item_creature p ON p.item_id=i.id
  WHERE i.character_id=? AND i.space=3 AND i.slot=26 AND p.satiety>0 AND p.experience<?`, role, maximum).Scan(&id, &template, &xp)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if !SupportedCreature(template, "[creature]") {
		return nil
	}
	capLevel := len(levels)
	if petEnabled567 && petCaps567[template] > 0 {
		capLevel = int(petCaps567[template])
		maximum = levels[capLevel-1]
	}
	if xp >= maximum {
		return nil
	}
	xp += min(uint32(spent), maximum-xp)
	level := 1 + sort.Search(capLevel-1, func(i int) bool { return levels[i] > xp })
	_, err = tx.ExecContext(ctx, `UPDATE item_creature SET experience=?,level=? WHERE item_id=?`, xp, level, id)
	return err
}
