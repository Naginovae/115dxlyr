package characters

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"sync/atomic"
	"testing"
)

const (
	titleTestBead = 490719070
	titleTestGear = 400330846
)

func titleEnchantFixture(t *testing.T, count uint32) (*Store, int64, Item, []byte) {
	t.Helper()
	s, role := dungeonEntryStore(t, 156)
	gear, err := s.Collect(t.Context(), role, "title", titleTestGear, 42)
	if err != nil {
		t.Fatal(err)
	}
	stacks, err := s.CollectStackableCount(t.Context(), role, "bead", titleTestBead, count, 100)
	if err != nil || len(stacks) != 1 || stacks[0].Slot != 65 || gear.Slot != 9 {
		t.Fatal(stacks, gear, err)
	}
	body := make([]byte, 16)
	body[1], body[4] = 65, 9
	return s, role, gear, body
}

func TestTitleEnchantReplaysOriginalRollAfterRerollAndLastBead(t *testing.T) {
	s, role, gear, body := titleEnchantFixture(t, 2)
	ctx := t.Context()
	calls := 0
	roll := func(bead, title uint32) (uint16, byte, error) {
		if bead != titleTestBead || title != titleTestGear {
			t.Fatal("wrong resolved items", bead, title)
		}
		calls++
		return 30007, byte(8 + calls), nil
	}
	for _, step := range []struct {
		key       string
		index     byte
		replay    bool
		remaining int
	}{
		{"first", 9, false, 1}, {"first", 9, true, 1}, {"again", 10, false, 0}, {"first", 9, true, 0},
	} {
		pool, index, replay, err := s.EnchantTitle(ctx, role, step.key, body, 65, 0, 9, roll)
		if err != nil || pool != 30007 || index != step.index || replay != step.replay {
			t.Fatal(step, pool, index, replay, err)
		}
		items, err := s.Items(ctx, role)
		if err != nil || len(items) != step.remaining+1 || items[0].ID != gear.ID || len(items[0].State) != 212 {
			t.Fatal(items, err)
		}
		if step.remaining > 0 && items[1].Quantity != 1 {
			t.Fatal(items[1])
		}
		b := items[0].State
		if binary.LittleEndian.Uint16(b) != 9 || binary.LittleEndian.Uint32(b[2:]) != gear.Template ||
			binary.LittleEndian.Uint16(b[11:]) != gear.Durability || !bytes.Equal(b[97:101], []byte{55, 117, byte(8 + calls), 0}) {
			t.Fatal(b)
		}
	}
	hash := sha256.Sum256(body)
	if payload, found, err := s.LookupItemUseReplay(ctx, role, "title-enchant:first", hash[:]); err != nil || !found || !bytes.Equal(payload, []byte{55, 117, 9}) {
		t.Fatal(payload, found, err)
	}
	other := bytes.Clone(body)
	other[1] = 66
	if _, _, _, err := s.EnchantTitle(ctx, role, "first", other, 66, 0, 9, roll); err == nil {
		t.Fatal("same key with different body")
	}
	if _, _, _, err := s.EnchantTitle(ctx, role, "empty", body, 65, 0, 9, roll); err == nil || calls != 2 {
		t.Fatal("rerolled without beads", calls, err)
	}
	if _, err := s.db.Exec("UPDATE characters SET account='deleted:test' WHERE id=?", role); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.EnchantTitle(ctx, role, "first", body, 65, 0, 9, roll); err == nil {
		t.Fatal("deleted role replayed")
	}
}

func TestTitleEnchantWornPreservesGrowth(t *testing.T) {
	s, role, gear, body := titleEnchantFixture(t, 1)
	ctx := t.Context()
	if _, err := s.MoveItem(ctx, role, 0, 9, 3, 13, gear.Template); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE stackable_items SET slot=3 WHERE character_id=?", role); err != nil {
		t.Fatal(err)
	}
	before := bytes.Repeat([]byte{0x49}, 212)
	binary.LittleEndian.PutUint16(before, 9) // Gear may retain its previous position in the growth row.
	binary.LittleEndian.PutUint32(before[2:], gear.Template)
	clear(before[6:10])
	before[13], before[19], before[96], before[109], before[148] = 0, 4, 0, 0, 207
	if _, err := s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,'old')", gear.ID, role, before); err != nil {
		t.Fatal(err)
	}
	body[1], body[3], body[4] = 3, 3, 13
	pool, index, replayed, err := s.EnchantTitle(ctx, role, "worn", body, 3, 3, 13, func(uint32, uint32) (uint16, byte, error) { return 30018, 2, nil })
	if err != nil || pool != 30018 || index != 2 || replayed {
		t.Fatal(pool, index, replayed, err)
	}
	items, err := s.Items(ctx, role)
	copy(before[97:101], []byte{66, 117, 2, 0})
	if err != nil || len(items) != 1 || items[0].Space != 3 || items[0].Slot != 13 || !bytes.Equal(items[0].State, before) {
		t.Fatal(items, err)
	}
}

func TestTitleEnchantInvalidSourceTargetAndOwnership(t *testing.T) {
	s, role, gear, body := titleEnchantFixture(t, 1)
	ctx := t.Context()
	reject := func(id int64, b []byte, src uint16, space byte, slot uint16) {
		t.Helper()
		if _, _, _, err := s.EnchantTitle(ctx, id, "bad", b, src, space, slot, func(uint32, uint32) (uint16, byte, error) {
			t.Fatal("invalid request reached random pool")
			return 30007, 9, nil
		}); err == nil {
			t.Fatal("accepted invalid request", id, b, src, space, slot)
		}
	}
	reject(role, body[:6], 65, 0, 9)
	reject(role, body, 66, 0, 9)
	reject(role, body, 65, 0, 10)
	reject(role, body, 65, 3, 13)
	for _, v := range [][2]byte{{0, 1}, {1, 1}, {1, 9}, {1, 121}, {3, 7}, {4, 65}, {6, 1}, {15, 1}} {
		b := bytes.Clone(body)
		b[v[0]] = v[1]
		reject(role, b, uint16(b[1]), b[3], uint16(b[4]))
	}
	alt, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	reject(alt.ID, body, 65, 0, 9)
	for _, v := range [][2]byte{{13, 1}, {19, 5}, {96, 1}, {109, 2}, {2, 0}} {
		b := make([]byte, 212)
		binary.LittleEndian.PutUint32(b[2:], gear.Template)
		b[v[0]] = v[1]
		if _, err := s.db.Exec("INSERT OR REPLACE INTO item_growth VALUES(?,?,?,'old')", gear.ID, role, b); err != nil {
			t.Fatal(err)
		}
		reject(role, body, 65, 0, 9)
	}
	state := make([]byte, 212)
	binary.LittleEndian.PutUint32(state[2:], gear.Template)
	if _, err := s.db.Exec("UPDATE item_growth SET character_id=?,state=?", alt.ID, state); err != nil {
		t.Fatal(err)
	}
	reject(role, body, 65, 0, 9)
	if _, err := s.db.Exec("DELETE FROM item_growth; UPDATE stackable_items SET quantity=0"); err != nil {
		t.Fatal(err)
	}
	reject(role, body, 65, 0, 9)
	if _, err := s.db.Exec("UPDATE stackable_items SET quantity=1; INSERT INTO stackable_items VALUES(?,9,123,1)", role); err != nil {
		t.Fatal(err)
	}
	reject(role, body, 65, 0, 9)
	if _, err := s.db.Exec("DELETE FROM stackable_items WHERE slot=9; UPDATE characters SET account='other' WHERE id=?", role); err != nil {
		t.Fatal(err)
	}
	reject(role, body, 65, 0, 9)
	var count int
	if err := s.db.QueryRow("SELECT count(*) FROM item_use_replay").Scan(&count); err != nil || count != 0 {
		t.Fatal(count, err)
	}
}

func TestTitleEnchantRulesAndRollback(t *testing.T) {
	s, role, _, body := titleEnchantFixture(t, 1)
	attempt := func(pool uint16, index byte, ruleErr error) {
		t.Helper()
		p, i, r, err := s.EnchantTitle(t.Context(), role, "retry", body, 65, 0, 9, func(uint32, uint32) (uint16, byte, error) { return pool, index, ruleErr })
		if err == nil || p != 0 || i != 0 || r || (ruleErr != nil && !errors.Is(err, ruleErr)) {
			t.Fatal(p, i, r, err)
		}
		items, err := s.Items(t.Context(), role)
		if err != nil || len(items) != 2 || len(items[0].State) != 0 || items[1].Quantity != 1 {
			t.Fatal(items, err)
		}
	}
	attempt(0, 0, errors.New("title outside bead whitelist"))
	attempt(0, 1, nil)
	attempt(30007, 0, nil)
	if _, err := s.db.Exec(`CREATE TRIGGER reject_title_result BEFORE UPDATE ON item_use_replay
		BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	attempt(30007, 9, nil)
	if _, err := s.db.Exec("DROP TRIGGER reject_title_result"); err != nil {
		t.Fatal(err)
	}
	if _, _, replayed, err := s.EnchantTitle(t.Context(), role, "retry", body, 65, 0, 9, func(uint32, uint32) (uint16, byte, error) { return 30007, 9, nil }); err != nil || replayed {
		t.Fatal(replayed, err)
	}
}

func TestTitleEnchantConcurrentReplay(t *testing.T) {
	s, role, _, body := titleEnchantFixture(t, 1)
	var calls atomic.Int32
	roll := func(uint32, uint32) (uint16, byte, error) {
		calls.Add(1)
		return 30007, 9, nil
	}
	const workers = 12
	results := make(chan bool, workers)
	for range workers {
		go func() {
			p, i, replay, err := s.EnchantTitle(t.Context(), role, "shared", body, 65, 0, 9, roll)
			if err != nil || p != 30007 || i != 9 {
				t.Error(p, i, replay, err)
			}
			results <- replay
		}()
	}
	replays := 0
	for range workers {
		if <-results {
			replays++
		}
	}
	if calls.Load() != 1 || replays != workers-1 {
		t.Fatal(calls.Load(), replays)
	}
}
