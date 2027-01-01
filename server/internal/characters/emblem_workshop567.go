package characters

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"sort"
	"time"
)

// Raw PVF current 56.7.15 CTP source hashes:
// disjointemblem 456e0c4a3e81befefd57698f9b5380455273884ea8fecf79b152a2bd2b422357
// emblemgroup ac77842ea4abe963d0b340e2d975ef759f45faeb6a43da7e9030ee886eb573f8
// emblemupgradesystem 29751abe9a5d135d4eb8e34720d8cd1f1a6d5a4e1f818399c2fdafb757d7b3de
//go:embed emblem_upgrade_567_groups.json
var emblemGroupsRaw567 []byte

type EmblemWorkshopSource struct {
	Slot        uint16
	Item, Count uint32
}
type EmblemWorkshopReward struct{ Item, Count uint32 }
type EmblemWorkshopUpgrade struct {
	Mode                    byte
	First, Second, Material EmblemWorkshopSource
}
type EmblemWorkshopResult struct {
	Rewards       []EmblemWorkshopReward
	Slots         []uint16
	Grade, Points int
}
type emblemRoll567 func(int, int) (int, error)

func realEmblemRoll567(min, max int) (int, error) {
	if min >= max {
		return 0, fmt.Errorf("invalid range")
	}
	v, e := rand.Int(rand.Reader, big.NewInt(int64(max-min)))
	if e != nil {
		return 0, e
	}
	return min + int(v.Int64()), nil
}
func emblemRollBound567(r emblemRoll567, lo, hi int) (int, error) {
	if r == nil {
		r = realEmblemRoll567
	}
	n, e := r(lo, hi)
	if e != nil || n < lo || n >= hi {
		return 0, fmt.Errorf("invalid emblem roll")
	}
	return n, nil
}

type emblemDisjointRule567 struct {
	Item      uint32
	Low, High int
}

var emblemDisjointRules567 = map[int]emblemDisjointRule567{1: {490706607, 1, 3}, 2: {490718835, 3, 7}, 3: {490718835, 15, 25}, 4: {490718835, 35, 45}, 5: {490718835, 25, 35}, 6: {490718835, 25, 35}}

type emblemUpgradeRule567 struct {
	Cost            uint32
	Alternate       uint32
	Rates           [][2]int
	Next, Low, High int
}

var emblemUpgradeNormal567 = map[int]emblemUpgradeRule567{2: {15, 0, [][2]int{{2, 7000}, {3, 2700}, {7, 250}, {8, 50}}, 3, 15, 25}, 3: {45, 0, [][2]int{{3, 8500}, {7, 1300}, {8, 200}}, 7, 10, 20}, 7: {150, 0, [][2]int{{7, 9000}, {8, 1000}}, 8, 5, 10}}
var emblemUpgradeSpecial567 = map[int]emblemUpgradeRule567{3: {200, 490706394, [][2]int{{7, 10000}}, 0, 0, 0}, 7: {750, 0, [][2]int{{8, 10000}}, 0, 0, 0}}

func emblemWorkshopReplay(ctx context.Context, tx *sql.Tx, role int64, key string, hash []byte) (EmblemWorkshopResult, bool, error) {
	var v EmblemWorkshopResult
	var h, b []byte
	e := tx.QueryRowContext(ctx, "SELECT request_hash,response FROM item_use_replay WHERE character_id=? AND operation_key=?", role, key).Scan(&h, &b)
	if e == sql.ErrNoRows {
		return v, false, nil
	}
	if e != nil {
		return v, false, e
	}
	if !bytes.Equal(h, hash) {
		return v, false, fmt.Errorf("emblem operation conflict")
	}
	e = json.Unmarshal(b, &v)
	return v, true, e
}
func emblemWorkshopCommit(ctx context.Context, tx *sql.Tx, role int64, key string, hash []byte, v EmblemWorkshopResult) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, "INSERT INTO item_use_replay VALUES(?,?,?,?,?)", role, key, hash, b, time.Now().UTC().Format(time.RFC3339Nano)); e != nil {
		return e
	}
	return tx.Commit()
}
func emblemWorkshopOwned(ctx context.Context, tx *sql.Tx, role int64, x EmblemWorkshopSource, emblem bool, lookup func(uint32) (catalog.Item, bool)) (catalog.Item, error) {
	def, ok := lookup(x.Item)
	if !ok || !def.Stackable || x.Item == 0 || x.Count == 0 || x.Count > catalog.EffectiveStackLimit(def.StackLimit) {
		return def, fmt.Errorf("invalid emblem material")
	}
	if !emblem && commonItem45(def) {
		account, e := explorerAccount(ctx, tx, role)
		if e != nil {
			return def, e
		}
		var n uint32
		if e = tx.QueryRowContext(ctx, "SELECT quantity FROM account_common_567 WHERE account=? AND slot=? AND template=?", account, x.Slot, x.Item).Scan(&n); e != nil || n < x.Count {
			return def, fmt.Errorf("account common material unavailable")
		}
		return def, nil
	}
	if emblem && (x.Slot < 289 || x.Slot > 360 || def.Kind != "[avatar emblem]") {
		return def, fmt.Errorf("invalid emblem slot")
	}
	var n uint32
	if e := tx.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=? AND template=?", role, x.Slot, x.Item).Scan(&n); e != nil || n < x.Count {
		return def, fmt.Errorf("owned emblem or material unavailable")
	}
	return def, nil
}
func emblemWorkshopDebit(ctx context.Context, tx *sql.Tx, role int64, x EmblemWorkshopSource) error {
	return consumeMarriageStack(ctx, tx, role, x.Slot, x.Item, x.Count)
}
func emblemWorkshopReward(ctx context.Context, tx *sql.Tx, role int64, x EmblemWorkshopReward, lookup func(uint32) (catalog.Item, bool)) error {
	def, ok := lookup(x.Item)
	if !ok || !def.Stackable {
		return fmt.Errorf("emblem reward source absent")
	}
	if commonItem45(def) {
		return creditAccountCommon567(ctx, tx, role, x.Item, x.Count, catalog.EffectiveStackLimit(def.StackLimit))
	}
	lo, hi, ok := StackableSlotRange(def.Kind)
	if !ok {
		return fmt.Errorf("reward bag absent")
	}
	used, e := usedBagSlots(ctx, tx, role)
	if e != nil {
		return e
	}
	_, e = placeStackable(ctx, tx, role, x.Item, x.Count, def.StackLimit, lo, hi, used)
	return e
}
func emblemWorkshopRewardPlacement(ctx context.Context, tx *sql.Tx, role int64, x EmblemWorkshopReward, lookup func(uint32) (catalog.Item, bool)) (uint16, error) {
	def, ok := lookup(x.Item)
	if !ok || def.Kind != "[avatar emblem]" || !def.Stackable {
		return 0, fmt.Errorf("invalid emblem placement")
	}
	lo, hi, ok := StackableSlotRange(def.Kind)
	if !ok {
		return 0, fmt.Errorf("emblem bag unavailable")
	}
	used, e := usedBagSlots(ctx, tx, role)
	if e != nil {
		return 0, e
	}
	v, e := placeStackable(ctx, tx, role, x.Item, x.Count, def.StackLimit, lo, hi, used)
	if e != nil {
		return 0, e
	}
	if v.Slot < lo || v.Slot > hi {
		return 0, fmt.Errorf("invalid emblem result slot")
	}
	return v.Slot, nil
}
func (s *Store) EmblemProgress567(ctx context.Context, role int64) (map[uint32]uint32, error) {
	out := map[uint32]uint32{2: 0, 3: 0, 7: 0}
	if _, e := s.db.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS emblem_upgrade_567(character_id INTEGER NOT NULL,grade INTEGER NOT NULL,points INTEGER NOT NULL CHECK(points BETWEEN 0 AND 100),PRIMARY KEY(character_id,grade))"); e != nil {
		return nil, e
	}
	rows, e := s.db.QueryContext(ctx, "SELECT grade,points FROM emblem_upgrade_567 WHERE character_id=?", role)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var g, v uint32
		if e = rows.Scan(&g, &v); e != nil {
			return nil, e
		}
		if _, ok := out[g]; !ok || v > 100 {
			return nil, fmt.Errorf("invalid emblem progress")
		}
		out[g] = v
	}
	return out, rows.Err()
}

// Only a validated transport adapter may call the workshop. 567 packet
// layouts 2408/2409 are not proven, so these remain isolated backend methods.
func (s *Store) DisjointEmblems567(ctx context.Context, role int64, src []EmblemWorkshopSource, key string, lookup func(uint32) (catalog.Item, bool), roll emblemRoll567, transportReady bool) (EmblemWorkshopResult, error) {
	var out EmblemWorkshopResult
	if !transportReady || key == "" || len(key) > 140 || len(src) == 0 || len(src) > 56 || lookup == nil {
		return out, fmt.Errorf("emblem disjoint transport unavailable")
	}
	if e := s.RestoreAccountCommon567(ctx, role, lookup); e != nil {
		return out, e
	}

	key = "emblem-disjoint:" + key
	data, _ := json.Marshal(src)
	h := sha256.Sum256(data)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = explorerAccount(ctx, tx, role); e != nil {
		return out, e
	}
	if v, ok, e := emblemWorkshopReplay(ctx, tx, role, key, h[:]); e != nil || ok {
		return v, e
	}
	seen := map[uint16]bool{}
	totals := map[uint32]uint64{}
	for _, x := range src {
		if seen[x.Slot] || x.Count > 10000 {
			return out, fmt.Errorf("duplicate or excessive source")
		}
		seen[x.Slot] = true
		def, e := emblemWorkshopOwned(ctx, tx, role, x, true, lookup)
		if e != nil {
			return out, e
		}
		rarity := catalog.SectionTokens(def.Source, "[rarity]")
		if len(rarity) != 1 || rarity[0].Type != 0 {
			return out, fmt.Errorf("emblem rarity absent")
		}
		rule, ok := emblemDisjointRules567[int(rarity[0].Value)]
		if !ok {
			return out, fmt.Errorf("no disjoint rule")
		}
		for i := uint32(0); i < x.Count; i++ {
			v, e := emblemRollBound567(roll, rule.Low, rule.High+1)
			if e != nil {
				return out, e
			}
			totals[rule.Item] += uint64(v)
		}
		if e = emblemWorkshopDebit(ctx, tx, role, x); e != nil {
			return out, e
		}
	}
	for item, count := range totals {
		if count > math.MaxUint32 {
			return out, fmt.Errorf("reward overflow")
		}
		out.Rewards = append(out.Rewards, EmblemWorkshopReward{item, uint32(count)})
	}
	sort.Slice(out.Rewards, func(i, j int) bool { return out.Rewards[i].Item < out.Rewards[j].Item })
	for _, v := range out.Rewards {
		if e = emblemWorkshopReward(ctx, tx, role, v, lookup); e != nil {
			return EmblemWorkshopResult{}, e
		}
	}
	return out, emblemWorkshopCommit(ctx, tx, role, key, h[:], out)
}
func emblemGroup567(id uint32) (map[int][]uint32, int, error) {
	var g []map[int][]uint32
	if e := json.Unmarshal(emblemGroupsRaw567, &g); e != nil {
		return nil, 0, e
	}
	for _, v := range g {
		for grade, ids := range v {
			for _, n := range ids {
				if n == id {
					return v, grade, nil
				}
			}
		}
	}
	return nil, 0, fmt.Errorf("emblem absent from upgrade pool")
}
func (s *Store) UpgradeEmblem567(ctx context.Context, role int64, r EmblemWorkshopUpgrade, key string, lookup func(uint32) (catalog.Item, bool), roll emblemRoll567, transportReady bool) (EmblemWorkshopResult, error) {
	var out EmblemWorkshopResult
	if !transportReady || key == "" || len(key) > 140 || r.Mode > 1 || r.First.Count != 1 || lookup == nil {
		return out, fmt.Errorf("emblem upgrade transport unavailable")
	}
	if e := s.RestoreAccountCommon567(ctx, role, lookup); e != nil {
		return out, e
	}

	key = "emblem-upgrade:" + key
	data, _ := json.Marshal(r)
	h := sha256.Sum256(data)
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return out, e
	}
	defer tx.Rollback()
	if _, e = explorerAccount(ctx, tx, role); e != nil {
		return out, e
	}
	if v, ok, e := emblemWorkshopReplay(ctx, tx, role, key, h[:]); e != nil || ok {
		return v, e
	}
	if _, e = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS emblem_upgrade_567(character_id INTEGER NOT NULL,grade INTEGER NOT NULL,points INTEGER NOT NULL CHECK(points BETWEEN 0 AND 100),PRIMARY KEY(character_id,grade))"); e != nil {
		return out, e
	}
	if _, e = emblemWorkshopOwned(ctx, tx, role, r.First, true, lookup); e != nil {
		return out, e
	}
	group, grade, e := emblemGroup567(r.First.Item)
	if e != nil {
		return out, e
	}
	rules := emblemUpgradeNormal567
	if r.Mode == 1 {
		rules = emblemUpgradeSpecial567
	}
	u, ok := rules[grade]
	if !ok {
		return out, fmt.Errorf("upgrade grade absent")
	}
	if r.Mode == 1 {
		if r.Second.Count != 1 {
			return out, fmt.Errorf("second emblem required")
		}
		if _, e = emblemWorkshopOwned(ctx, tx, role, r.Second, true, lookup); e != nil {
			return out, e
		}
		found := false
		for _, v := range group[grade] {
			if v == r.Second.Item {
				found = true
			}
		}
		if !found {
			return out, fmt.Errorf("second emblem group mismatch")
		}
		if r.First.Slot == r.Second.Slot && r.First.Item != r.Second.Item {
			return out, fmt.Errorf("same slot mismatch")
		}
	} else if r.Second != (EmblemWorkshopSource{}) {
		return out, fmt.Errorf("unexpected second emblem")
	}
	if r.Material.Slot == r.First.Slot || r.Mode == 1 && r.Material.Slot == r.Second.Slot {
		return out, fmt.Errorf("material overlaps emblem")
	}
	if r.Material.Item == 490718835 {
		r.Material.Count = u.Cost
	} else if u.Alternate != 0 && r.Material.Item == u.Alternate {
		r.Material.Count = 1
	} else {
		return out, fmt.Errorf("material invalid")
	}
	// Known local stack path only: never substitute another account/material slot.
	if _, e = emblemWorkshopOwned(ctx, tx, role, r.Material, false, lookup); e != nil {
		return out, e
	}
	var points int
	e = tx.QueryRowContext(ctx, "SELECT points FROM emblem_upgrade_567 WHERE character_id=? AND grade=?", role, grade).Scan(&points)
	if e != nil && e != sql.ErrNoRows {
		return out, e
	}
	result := grade
	if r.Mode == 0 && points >= 100 {
		result = u.Next
	} else {
		v, e := emblemRollBound567(roll, 0, 10000)
		if e != nil {
			return out, e
		}
		for _, p := range u.Rates {
			if v < p[1] {
				result = p[0]
				break
			}
			v -= p[1]
		}
	}
	if result < grade || r.Mode == 1 && result == grade {
		return out, fmt.Errorf("invalid outcome")
	}
	if e = debitEmblemWorkshopMaterial(ctx, tx, role, r.Material, lookup); e != nil {
		return out, e
	}
	if result > grade {
		if len(group[result]) == 0 {
			return out, fmt.Errorf("result pool absent")
		}
		if r.Mode == 1 && r.First.Slot == r.Second.Slot {
			r.First.Count = 2
		}
		if e = emblemWorkshopDebit(ctx, tx, role, r.First); e != nil {
			return out, e
		}
		if r.Mode == 1 && r.First.Slot != r.Second.Slot {
			if e = emblemWorkshopDebit(ctx, tx, role, r.Second); e != nil {
				return out, e
			}
		}
		out.Rewards = []EmblemWorkshopReward{{group[result][0], 1}}
		if e = emblemWorkshopReward(ctx, tx, role, out.Rewards[0], lookup); e != nil {
			return EmblemWorkshopResult{}, e
		}
	}
	if r.Mode == 0 {
		if result > grade {
			points = 0
		} else {
			v, e := emblemRollBound567(roll, u.Low, u.High+1)
			if e != nil {
				return out, e
			}
			points = min(100, points+v)
		}
		if _, e = tx.ExecContext(ctx, "INSERT INTO emblem_upgrade_567 VALUES(?,?,?) ON CONFLICT(character_id,grade) DO UPDATE SET points=excluded.points", role, grade, points); e != nil {
			return out, e
		}
	}
	out.Grade, out.Points = result, points
	return out, emblemWorkshopCommit(ctx, tx, role, key, h[:], out)
}
