package characters

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
)

func creatureFixture(t *testing.T) (*Store, Role, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pet.sqlite")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err = s.OpenGameplay(t.Context()); err != nil {
		t.Fatal(err)
	}
	r, err := s.Create(t.Context(), "试宠", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	return s, r, path
}

func grantPetSample(ctx context.Context, s *Store, id int64, template uint32, key string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = grantCreatureTx(ctx, tx, id, template, creatureTemplates[template].kind, 12, key); err != nil {
		return err
	}
	return tx.Commit()
}
func petSampleLookup(id uint32) (catalog.Item, bool) {
	d, ok := creatureTemplates[id]
	return catalog.Item{ID: id, Kind: d.kind, MinimumLevel: 1}, ok
}

func TestCreatureInventoryMoveAndReopen(t *testing.T) {
	ctx := t.Context()
	s, r, path := creatureFixture(t)
	// Legacy GM stores do not have item_creature before their first grant.
	if _, err := s.db.Exec("DROP TABLE item_creature"); err != nil {
		t.Fatal(err)
	}
	for n, id := range []uint32{400991307, 400991371, 400990817, 400991307, 400950045, 400960049, 400970050} {
		if err := grantPetSample(ctx, s, r.ID, id, fmt.Sprintf("gift:%d", n)); err != nil {
			t.Fatal(err)
		}
	}
	read := func() []Item {
		t.Helper()
		list, err := s.Items(ctx, r.ID)
		if err != nil || len(list) != 7 {
			t.Fatal(list, err)
		}
		return list
	}
	initial := read()
	seen := map[uint32]bool{}
	for k, it := range initial {
		if it.Space != 7 || it.Durability != 12 {
			t.Fatal(it)
		}
		if k >= 4 {
			if it.Slot != uint16(k+316) || it.Creature != nil {
				t.Fatal(it)
			}
			continue
		}
		pet := it.Creature
		if it.Slot != uint16(k) || pet == nil || pet.Name != creatureTemplates[it.Template].name || pet.Experience != 0 || pet.Satiety != 100 || pet.Level != 1 || pet.Key == 0 || seen[pet.Key] {
			t.Fatal(it, pet)
		}
		seen[pet.Key] = true
	}
	if _, err := s.db.Exec("UPDATE item_creature SET name='小宁芙',experience=456,satiety=63,level=3 WHERE item_id=?", initial[0].ID); err != nil {
		t.Fatal(err)
	}
	for _, m := range []BagMove{
		{FromSpace: 3, FromSlot: 26, ToSpace: 7, ToSlot: 0, ToID: 400991307, Amount: 1},
		{FromSpace: 7, FromSlot: 1, FromID: 400991371, ToSpace: 3, ToSlot: 26, ToID: 400991307},
		{FromSpace: 7, FromSlot: 1, FromID: 400991307, ToSpace: 7, ToSlot: 319},
		{FromSpace: 7, FromSlot: 320, FromID: 400950045, ToSpace: 7, ToSlot: 375},
		{FromSpace: 7, FromSlot: 375, FromID: 400950045, ToSpace: 3, ToSlot: 27},
		{FromSpace: 7, FromSlot: 321, FromID: 400960049, ToSpace: 3, ToSlot: 28},
		{FromSpace: 7, FromSlot: 322, FromID: 400970050, ToSpace: 3, ToSlot: 29},
		{FromSpace: 3, FromSlot: 26, FromID: 400991371, ToSpace: 7, ToSlot: 1},
	} {
		if err := s.MoveCreature(ctx, r.ID, m, petSampleLookup); err != nil {
			t.Fatal(m, err)
		}
	}
	cosmetic := BagMove{FromSpace: 7, FromSlot: 2, FromID: 400990817, ToSpace: 3, ToSlot: 33}
	if err := s.MoveCreature(ctx, r.ID, cosmetic, petSampleLookup); err == nil {
		t.Fatal("locked appearance")
	}
	if _, err := s.EquipmentSlotFlags(ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO character_equipment_slots VALUES(?,?)", r.ID, SlotCreatureAppearance); err != nil {
		t.Fatal(err)
	}
	if err := s.MoveCreature(ctx, r.ID, cosmetic, petSampleLookup); err != nil {
		t.Fatal(err)
	}
	final := read()
	for n, slot := range []uint16{27, 28, 29, 33, 1, 3, 319} {
		if final[n].Slot != slot || (final[n].Space == 3) != (n < 4) {
			t.Fatal(final)
		}
	}
	pet := final[6].Creature
	if final[6].ID != initial[0].ID || pet.Key != initial[0].Creature.Key || pet.Name != "小宁芙" || pet.Experience != 456 || pet.Satiety != 63 || pet.Level != 3 {
		t.Fatal(pet)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	var err error
	s, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(read(), final) {
		t.Fatal("pet identity changed after reopen")
	}
}

func TestCreatureRejectWrongEndpointAndReplay(t *testing.T) {
	ctx := t.Context()
	s, r, _ := creatureFixture(t)
	if err := grantPetSample(ctx, s, r.ID, 400991307, "pet"); err != nil {
		t.Fatal(err)
	}
	if err := grantPetSample(ctx, s, r.ID, 400950045, "red"); err != nil {
		t.Fatal(err)
	}
	before, err := s.Items(ctx, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err = grantPetSample(ctx, s, r.ID, 400991307, "pet"); err == nil {
		t.Fatal("reused origin")
	}
	if err = grantPetSample(ctx, s, r.ID+1, 400991307, "other"); err == nil {
		t.Fatal("missing owner")
	}
	if err = grantPetSample(ctx, s, r.ID, 400000001, "unknown"); err == nil {
		t.Fatal("unsupported creature")
	}
	for _, m := range []BagMove{
		{FromSpace: 7, FromID: 400991307, ToSpace: 0, ToSlot: 9},
		{FromSpace: 7, FromID: 400991307, ToSpace: 3, ToSlot: 27},
		{FromSpace: 7, FromID: 400991307, ToSpace: 7, ToSlot: 321},
		{FromSpace: 7, FromID: 400991307, ToSpace: 7, ToSlot: 0},
		{FromSpace: 7, FromSlot: 320, FromID: 400950045, ToSpace: 3, ToSlot: 28},
		{FromSpace: 7, FromSlot: 320, FromID: 400950045, ToSpace: 7, ToSlot: 376},
		{FromSpace: 7, FromSlot: 320, FromID: 400950045, ToSpace: 7, ToID: 400991307},
		{FromSpace: 7, FromID: 400991371, ToSpace: 3, ToSlot: 26},
		{FromSpace: 7, FromID: 400991307, ToSpace: 3, ToSlot: 26, ToID: 400990817},
		{FromSpace: 7, FromID: 400991307, ToSpace: 3, ToSlot: 26, Amount: 2},
	} {
		if err = s.MoveCreature(ctx, r.ID, m, petSampleLookup); err == nil {
			t.Fatalf("allowed %+v", m)
		}
	}
	req := BagMove{FromSpace: 7, FromID: 400991307, ToSpace: 3, ToSlot: 26}
	if err = s.MoveCreature(ctx, r.ID, req, func(id uint32) (catalog.Item, bool) {
		def, ok := petSampleLookup(id)
		def.MinimumLevel = 2
		return def, ok
	}); err == nil {
		t.Fatal("level gate")
	}
	if _, err = s.SwapEquipmentSlotsCN(ctx, r.ID, 7, 0, 0, 9, 400991307, 0); err == nil {
		t.Fatal("generic CN move accepted")
	}
	if _, err = s.SwapEquipmentSlots(ctx, r.ID, 7, 0, 0, 9, 400991307, 0); err == nil {
		t.Fatal("generic equipment move accepted")
	}
	if _, err = s.MoveItem(ctx, r.ID, 7, 0, 0, 9, 400991307); err == nil {
		t.Fatal("generic inventory move accepted")
	}
	if after, err := s.Items(ctx, r.ID); err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("partial move", after, err)
	}
	if err = s.MoveCreature(ctx, r.ID, req, petSampleLookup); err != nil {
		t.Fatal(err)
	}
	if err = s.MoveCreature(ctx, r.ID, req, petSampleLookup); err == nil {
		t.Fatal("repeated equip")
	}
	// Incompatible return path: the source artifact fits the requested slot,
	// but the destination artifact must not move to another color's body slot.
	if err = grantPetSample(ctx, s, r.ID, 400960049, "blue"); err != nil {
		t.Fatal(err)
	}
	if err = s.MoveCreature(ctx, r.ID, BagMove{FromSpace: 7, FromSlot: 320, FromID: 400950045, ToSpace: 3, ToSlot: 27}, petSampleLookup); err != nil {
		t.Fatal(err)
	}
	if err = s.MoveCreature(ctx, r.ID, BagMove{FromSpace: 3, FromSlot: 27, FromID: 400950045, ToSpace: 7, ToSlot: 321, ToID: 400960049}, petSampleLookup); err == nil {
		t.Fatal("blue artifact returned to red slot")
	}
	if err = s.MoveCreature(ctx, r.ID, BagMove{FromSpace: 3, FromSlot: 27, FromID: 400950045, ToSpace: 7, ToSlot: 321}, petSampleLookup); err == nil {
		t.Fatal("false empty destination")
	}
}
func TestCreatureInventoryCapacity(t *testing.T) {
	ctx := t.Context()
	s, r, _ := creatureFixture(t)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for n := 0; n < 376; n++ {
		id := uint32(400991307)
		if n >= 320 {
			id = 400950045
		}
		if err = grantCreatureTx(ctx, tx, r.ID, id, creatureTemplates[id].kind, 0, fmt.Sprint(n)); err != nil {
			t.Fatal(n, err)
		}
	}
	for _, id := range []uint32{400991307, 400950045} {
		if err = grantCreatureTx(ctx, tx, r.ID, id, creatureTemplates[id].kind, 0, "overflow"); err == nil {
			t.Fatal("overflow", id)
		}
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if list, err := s.Items(ctx, r.ID); err != nil || len(list) != 0 {
		t.Fatal(list, err)
	}
}
