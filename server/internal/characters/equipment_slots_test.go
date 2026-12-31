package characters

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestEquipmentSlotExpansionAtomicAndPersistent(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "slots.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	first, err := store.Create(ctx, "One", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.Create(ctx, "Two", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	read := func(role int64, want byte) {
		t.Helper()
		flags, err := store.EquipmentSlotFlags(ctx, role)
		if err != nil || flags != want {
			t.Fatalf("role %d got flags %02x, want %02x, err %v", role, flags, want, err)
		}
	}
	read(first.ID, 0)
	for _, step := range []struct {
		expansion int
		rollback  bool
		want      byte
	}{
		{0, true, 0},
		{2, false, 16},
		{2, false, 16},
		{0, false, 17},
		{1, true, 17},
		{1, false, 19},
	} {
		tx, err := store.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := UnlockEquipmentSlotTx(ctx, tx, first.ID, step.expansion); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if step.rollback {
			err = tx.Rollback()
		} else {
			err = tx.Commit()
		}
		if err != nil {
			t.Fatal(err)
		}
		read(first.ID, step.want)
		read(second.ID, 0)
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if UnlockEquipmentSlotTx(ctx, tx, second.ID, -1) == nil ||
		UnlockEquipmentSlotTx(ctx, tx, second.ID, 3) == nil ||
		UnlockEquipmentSlotTx(ctx, tx, 9999, 0) == nil {
		tx.Rollback()
		t.Fatal("invalid character or expansion accepted")
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	store.Close()
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	store = reopened
	read(first.ID, 19)
	read(second.ID, 0)
}

func TestEquipmentSlotExpansionBodyMapping(t *testing.T) {
	for _, tc := range []struct {
		kind string
		bit  byte
	}{
		{"[support]", 1}, {"[magic stone]", 2}, {"[earring]", 16},
	} {
		slot := BodySlots[tc.kind]
		if EquipmentSlotUnlocked(0, slot) || EquipmentSlotUnlocked(19^tc.bit, slot) ||
			!EquipmentSlotUnlocked(tc.bit, slot) || !EquipmentSlotUnlocked(19, slot) {
			t.Fatalf("unexpected gating for %s slot %d", tc.kind, slot)
		}
	}
	for _, slot := range []uint16{12, 21, 24, 38, 49} {
		if !EquipmentSlotUnlocked(0, slot) {
			t.Fatalf("quest gate affected unrelated slot %d", slot)
		}
	}
}

func TestEquipmentSlotSwapCNChecksRealEndpoints(t *testing.T) {
	for expansion, tc := range []struct {
		kind string
		id   uint32
	}{
		{"[support]", 100341663}, {"[magic stone]", 100350730}, {"[earring]", 100390006},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			ctx := t.Context()
			s, err := Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err = s.OpenGameplay(ctx); err != nil {
				t.Fatal(err)
			}
			r, err := s.Create(ctx, "Swap", 0, make([]byte, 12))
			if err != nil {
				t.Fatal(err)
			}
			slot := BodySlots[tc.kind]
			a, err := s.Collect(ctx, r.ID, "first", tc.id, 0)
			if err != nil {
				t.Fatal(err)
			}
			b, err := s.Collect(ctx, r.ID, "second", tc.id, 0)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.SwapEquipmentSlotsCN(ctx, r.ID, 0, a.Slot, 3, slot, a.Template, 0); err == nil {
				t.Fatal("wore an item in a locked slot")
			}
			// A save imported before slot locks may already have gear on.
			if _, err = s.MoveItem(ctx, r.ID, 0, a.Slot, 3, slot, a.Template); err != nil {
				t.Fatal(err)
			}
			before, err := s.Items(ctx, r.ID)
			if err != nil {
				t.Fatal(err)
			}
			for _, destination := range []uint32{0, tc.id} {
				if _, err = s.SwapEquipmentSlotsCN(ctx, r.ID, 3, slot, 0, b.Slot, a.Template, destination); err == nil {
					t.Fatal("replaced a worn item while the slot was locked")
				}
			}
			after, err := s.Items(ctx, r.ID)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatal("rejected exchange changed items", err)
			}
			removed, err := s.SwapEquipmentSlotsCN(ctx, r.ID, 3, slot, 0, a.Slot, a.Template, 0)
			if err != nil || removed.SourceMoved.ID != a.ID || removed.DestinationHad {
				t.Fatal("could not take off legacy equipment", err)
			}
			tx, err := s.db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = UnlockEquipmentSlotTx(ctx, tx, r.ID, expansion); err != nil {
				tx.Rollback()
				t.Fatal(err)
			}
			if err = tx.Commit(); err != nil {
				t.Fatal(err)
			}
			if _, err = s.SwapEquipmentSlotsCN(ctx, r.ID, 0, a.Slot, 3, slot, a.Template, 0); err != nil {
				t.Fatal("could not use unlocked slot", err)
			}
			result, err := s.SwapEquipmentSlotsCN(ctx, r.ID, 3, slot, 0, b.Slot, a.Template, 0)
			if err != nil || !result.DestinationHad || result.DestinationMoved.ID != b.ID ||
				result.DestinationMoved.Space != 3 || result.DestinationMoved.Slot != slot || result.SourceMoved.ID != a.ID {
				t.Fatalf("unlocked exchange failed: %+v %v", result, err)
			}
		})
	}
}
