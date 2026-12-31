package characters

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"sync/atomic"
	"testing"
)

const (
	lotusBead   = 2600295
	lotusCard   = 3601
	lotusWeapon = 2680077
)

func equipmentEnchantFixture(t *testing.T, worn bool, count uint32) (*Store, int64, Item, []byte) {
	t.Helper()
	s, role := dungeonEntryStore(t, 156)
	w, err := s.Collect(t.Context(), role, "weapon", lotusWeapon, 53)
	if err != nil {
		t.Fatal(err)
	}
	stacks, err := s.CollectStackableCount(t.Context(), role, "lotus", lotusBead, count, 100)
	if err != nil || len(stacks) != 1 || stacks[0].Slot != 65 || w.Slot != 9 {
		t.Fatal(stacks, w, err)
	}
	if worn {
		if _, err := s.MoveItem(t.Context(), role, 0, w.Slot, 3, 12, w.Template); err != nil {
			t.Fatal(err)
		}
		w.Space, w.Slot = 3, 12
	}
	p := make([]byte, 16)
	p[1], p[3], p[4] = 65, w.Space, byte(w.Slot)
	return s, role, w, p
}

func TestEquipmentEnchantPreservesWornState(t *testing.T) {
	s, role, w, p := equipmentEnchantFixture(t, true, 1)
	ctx := t.Context()
	state := make([]byte, 212)
	binary.LittleEndian.PutUint16(state, 9) // Original slot before equipping.
	binary.LittleEndian.PutUint32(state[2:], w.Template)
	binary.LittleEndian.PutUint16(state[11:], w.Durability)
	state[10], state[19], state[20], state[87], state[121] = 0xe9, 3, 72, 8, 7
	copy(state[97:101], []byte{7, 8, 9, 10})
	binary.LittleEndian.PutUint32(state[14:], 3603)
	state[18] = 2
	if _, err := s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,'old')", w.ID, role, state); err != nil {
		t.Fatal(err)
	}
	calls := 0
	card := EnchantResult{Card: lotusCard}
	got, replay, err := s.EnchantEquipment(ctx, role, "worn", p, 65, 3, 12, func(bead, target uint32, tier byte) (EnchantResult, error) {
		calls++
		if bead != lotusBead || target != lotusWeapon || tier != 0 {
			t.Fatal("wrong resolved items", bead, target, tier)
		}
		return card, nil
	})
	if err != nil || replay || got != card || calls != 1 {
		t.Fatal(got, replay, err, calls)
	}
	binary.LittleEndian.PutUint32(state[14:], lotusCard)
	state[18] = 0
	items, err := s.Items(ctx, role)
	if err != nil || len(items) != 1 || items[0].ID != w.ID || items[0].Space != 3 || items[0].Slot != 12 || !bytes.Equal(items[0].State, state) {
		t.Fatal(items, err)
	}
	if _, err := s.MoveItem(ctx, role, 3, 12, 0, 9, w.Template); err != nil {
		t.Fatal(err)
	}
	if saved, again, err := s.EnchantEquipment(ctx, role, "worn", p, 65, 3, 12, nil); err != nil || !again || saved != card {
		t.Fatal(saved, again, err)
	}
	p[3], p[4] = 0, 9
	if _, _, err := s.EnchantEquipment(ctx, role, "worn", p, 65, 0, 9, nil); err == nil {
		t.Fatal("receipt replayed at a different slot")
	}
}

func TestEquipmentEnchantTitleCompatibility(t *testing.T) {
	s, role, gear, p := titleEnchantFixture(t, 1)
	ctx := t.Context()
	legacy := func(bead, target uint32) (uint16, byte, error) { return 30007, 9, nil }
	if _, _, _, err := s.EnchantTitle(ctx, role, "old", p, 65, 0, 9, legacy); err != nil {
		t.Fatal(err)
	}
	const slimeBead = 2600384
	if _, err := s.CollectStackableCount(ctx, role, "slime", slimeBead, 1, 100); err != nil {
		t.Fatal(err)
	}
	// Slot 65 now contains a different kind of bead. The older request must
	// still answer from the original three-byte receipt without a new roll.
	if got, again, err := s.EnchantEquipment(ctx, role, "old", p, 65, 0, 9, nil); err != nil || !again || got != (EnchantResult{Pool: 30007, Index: 9}) {
		t.Fatal(got, again, err)
	}
	card := EnchantResult{Card: 3697, Title: true}
	got, again, err := s.EnchantEquipment(ctx, role, "card", p, 65, 0, 9, func(bead, target uint32, tier byte) (EnchantResult, error) {
		if bead != slimeBead || target != gear.Template || tier != 0 {
			t.Fatal("wrong resolved items", bead, target, tier)
		}
		return card, nil
	})
	if err != nil || again || got != card {
		t.Fatal(got, again, err)
	}
	items, err := s.Items(ctx, role)
	if err != nil || len(items) != 1 || binary.LittleEndian.Uint32(items[0].State[14:]) != card.Card || !bytes.Equal(items[0].State[97:101], make([]byte, 4)) {
		t.Fatal(items, err)
	}
	if _, err := s.CollectStackableCount(ctx, role, "again", titleTestBead, 1, 100); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := s.EnchantTitle(ctx, role, "new", p, 65, 0, 9, legacy); err != nil {
		t.Fatal(err)
	}
	if saved, replayed, err := s.EnchantEquipment(ctx, role, "card", p, 65, 0, 9, nil); err != nil || !replayed || saved != card {
		t.Fatal(saved, replayed, err)
	}
	if _, _, _, err := s.EnchantTitle(ctx, role, "card", p, 65, 0, 9, legacy); err == nil {
		t.Fatal("ordinary receipt accepted by title-only caller")
	}
	items, err = s.Items(ctx, role)
	if err != nil || len(items) != 1 || binary.LittleEndian.Uint32(items[0].State[14:]) != card.Card || !bytes.Equal(items[0].State[97:101], []byte{55, 117, 9, 0}) {
		t.Fatal(items, err)
	}
}

func TestEquipmentEnchantRejectsInvalidResultAndRollsBack(t *testing.T) {
	s, role, _, p := equipmentEnchantFixture(t, true, 1)
	for _, bad := range [][2]byte{{3, 24}, {3, 0}, {7, 12}, {0, 8}, {0, 65}} {
		req := bytes.Clone(p)
		req[3], req[4] = bad[0], bad[1]
		if _, _, err := s.EnchantEquipment(t.Context(), role, "reject", req, 65, bad[0], uint16(bad[1]), func(uint32, uint32, byte) (EnchantResult, error) {
			t.Fatal("invalid address reached roll", bad)
			return EnchantResult{}, nil
		}); err == nil {
			t.Fatal("invalid address", bad)
		}
	}
	attempt := func(r EnchantResult, err error) error {
		_, _, e := s.EnchantEquipment(t.Context(), role, "retry", p, 65, 3, 12, func(uint32, uint32, byte) (EnchantResult, error) { return r, err })
		return e
	}
	for _, bad := range []EnchantResult{{}, {Card: math.MaxUint32}, {Card: lotusCard, Tier: 1}, {Card: lotusCard, Title: true}, {Card: lotusCard, Index: 1}, {Pool: 30007, Index: 9}, {Pool: 30007, Index: 9, Card: lotusCard}} {
		if attempt(bad, nil) == nil {
			t.Fatal("invalid roll", bad)
		}
	}
	card := EnchantResult{Card: lotusCard}
	denied := errors.New("target rejected by catalog")
	if err := attempt(card, denied); !errors.Is(err, denied) {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("CREATE TRIGGER reject_receipt BEFORE UPDATE ON item_use_replay BEGIN SELECT RAISE(ABORT,'test'); END"); err != nil {
		t.Fatal(err)
	}
	if attempt(card, nil) == nil {
		t.Fatal("expected write error")
	}
	var receipts, growth, quantity int
	if err := s.db.QueryRow("SELECT (SELECT count(*) FROM item_use_replay),(SELECT count(*) FROM item_growth),quantity FROM stackable_items WHERE character_id=? AND slot=65", role).Scan(&receipts, &growth, &quantity); err != nil || receipts != 0 || growth != 0 || quantity != 1 {
		t.Fatal(receipts, growth, quantity, err)
	}
	if _, err := s.db.Exec("DROP TRIGGER reject_receipt"); err != nil {
		t.Fatal(err)
	}
	if err := attempt(card, nil); err != nil {
		t.Fatal(err)
	}
}

func TestEquipmentEnchantConcurrentReplay(t *testing.T) {
	s, role, _, p := equipmentEnchantFixture(t, false, 2)
	var calls atomic.Int32
	roll := func(uint32, uint32, byte) (EnchantResult, error) {
		calls.Add(1)
		return EnchantResult{Card: lotusCard}, nil
	}
	const workers = 8
	done := make(chan bool, workers)
	for range workers {
		go func() {
			r, replayed, err := s.EnchantEquipment(t.Context(), role, "same", p, 65, 0, 9, roll)
			if err != nil || r.Card != lotusCard {
				t.Error(r, err)
			}
			done <- replayed
		}()
	}
	replays := 0
	for range workers {
		if <-done {
			replays++
		}
	}
	items, err := s.Items(t.Context(), role)
	if err != nil || len(items) != 2 || items[1].Quantity != 1 || calls.Load() != 1 || replays != workers-1 {
		t.Fatal(calls.Load(), replays, items, err)
	}
}
