package characters

import (
	"dnflocal/internal/catalog"
	"fmt"
	"math"
	"sort"
)

// Actual star-board items only; all ordinary sockets count, and the two
// strongest platinum sockets count once as in the reference native rule.
// Current items are validated by the current PVF target type, not names.
func EmblemBoardFame567(board EmblemBoard567, lookup func(uint32) (catalog.Item, bool), value func(catalog.Item) (uint32, error)) (uint32, []uint32) {
	if lookup == nil || value == nil {
		return 0, nil
	}
	var sum uint64
	var platinum, missing []uint32
	for group, row := range board {
		for slot, id := range row {
			if slot >= EmblemSlots567(group) || id == 0 {
				continue
			}
			def, ok := lookup(id)
			if !ok || def.ID != id || !allowsEmblem567(def, group) {
				missing = append(missing, id)
				continue
			}
			v, e := value(def)
			if e != nil {
				missing = append(missing, id)
				continue
			}
			if group >= 5 {
				platinum = append(platinum, v)
			} else {
				sum += uint64(v)
			}
		}
	}
	sort.Slice(platinum, func(i, j int) bool { return platinum[i] > platinum[j] })
	for i, v := range platinum {
		if i >= 2 {
			break
		}
		sum += uint64(v)
	}
	return uint32(min(sum, uint64(math.MaxUint32))), missing
}

// The account season progress store is scoped to local-stage1. Validate a
// role on refresh before assigning its account-wide season contribution.
func (s *Store) OwnsLocalRoleForFame567(role int64) (bool, error) {
	var count int
	e := s.db.QueryRow("SELECT count(*) FROM characters WHERE id=? AND account='local-stage1'", role).Scan(&count)
	if e != nil {
		return false, e
	}
	if count > 1 {
		return false, fmt.Errorf("ambiguous fame role")
	}
	return count == 1, nil
}
