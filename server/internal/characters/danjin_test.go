package characters

import (
	"errors"
	"maps"
	"testing"

	"dnflocal/internal/catalog"
)

func TestDanjinSealUsesSpecifiedStacksAndReplays(t *testing.T) {
	ctx := t.Context()
	s, role := boosterStore(t)
	if _, err := s.db.Exec(`INSERT INTO stackable_items VALUES
		(?,65,490711261,101),(?,121,490711262,100),(?,122,490711262,1),(?,66,490711263,7)`,
		role, role, role, role); err != nil {
		t.Fatal(err)
	}
	before := stackSlots(t, s, role)
	for _, bad := range []struct {
		slot, keySlot uint16
		count         uint32
	}{{65, 121, 0}, {65, 121, 101}, {66, 121, 1}, {65, 123, 1}, {121, 65, 1}, {3, 3, 1}} {
		if _, _, err := s.UseDanjinSeal(ctx, role, "session:1", bad.slot, bad.keySlot, bad.count); err == nil {
			t.Fatalf("accepted invalid input %+v", bad)
		}
	}
	if _, _, err := s.UseDanjinSeal(ctx, role, "session:1", 65, 122, 2); !errors.Is(err, ErrInsufficientStack) {
		t.Fatalf("charged a different stack of keys: %v", err)
	}
	if got := stackSlots(t, s, role); !maps.Equal(got, before) {
		t.Fatalf("failed recipe changed inventory: %v", got)
	}
	for _, retry := range []bool{false, true} {
		it, replay, err := s.UseDanjinSeal(ctx, role, "session:1", 65, 121, 100)
		if err != nil || replay != retry || it.Template != 490711263 || it.Slot != 66 || it.Quantity != 107 {
			t.Fatalf("result %+v replay %t err %v", it, replay, err)
		}
	}
	if _, _, err := s.UseDanjinSeal(ctx, role, "session:1", 65, 122, 1); err == nil {
		t.Fatal("operation key accepted with different parameters")
	}
	want := map[uint16][2]uint32{65: {490711261, 1}, 66: {490711263, 107}, 122: {490711262, 1}}
	if got := stackSlots(t, s, role); !maps.Equal(got, want) {
		t.Fatalf("stacks after replay: %v", got)
	}
}

func TestDanjinSealFullBagRollsBackAndCanRetry(t *testing.T) {
	ctx := t.Context()
	s, role := boosterStore(t)
	if _, err := s.db.Exec("INSERT INTO stackable_items VALUES(?,3,490711261,1),(?,8,490711262,1)", role, role); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`WITH RECURSIVE fill(n) AS (SELECT 0 UNION ALL SELECT n+1 FROM fill WHERE n<31)
		INSERT INTO stackable_items SELECT ?,65+n,500+n,1 FROM fill`, role); err != nil {
		t.Fatal(err)
	}
	before := stackSlots(t, s, role)
	if _, _, err := s.UseDanjinSeal(ctx, role, "session:2", 3, 8, 1); err == nil {
		t.Fatal("granted in a locked slot")
	}
	if got := stackSlots(t, s, role); !maps.Equal(got, before) {
		t.Fatalf("lost source stacks: %v", got)
	}
	if _, err := s.db.Exec("DELETE FROM stackable_items WHERE character_id=? AND slot=74", role); err != nil {
		t.Fatal(err)
	}
	it, replay, err := s.UseDanjinSeal(ctx, role, "session:2", 3, 8, 1)
	if err != nil || replay || it.Slot != 74 || it.Template != 490711263 || it.Quantity != 1 {
		t.Fatalf("retry failed: %+v replay %t err %v", it, replay, err)
	}
}

func TestDanjinJarBatchContractAndBonusJarAreAtomic(t *testing.T) {
	ctx := t.Context()
	s, role := boosterStore(t)
	if err := s.OpenShopContracts(ctx, catalog.ShopContracts{ByItem: map[uint32]catalog.ShopContract{
		30: {Type: catalog.ContractSkill, Seconds: 3600},
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO stackable_items VALUES(?,65,490711263,11)", role); err != nil {
		t.Fatal(err)
	}
	req := BoosterUse{Role: role, Origin: "test:jar", Slot: 65, Template: 490711263, Count: 10,
		Rewards: []BoosterReward{
			{Template: 490711263, Count: 1, Stackable: true, SlotMin: 65, SlotMax: 120},
			{Template: 30, Count: 1, Stackable: true},
		}}
	for range 8 {
		req.Rewards = append(req.Rewards, BoosterReward{Template: 490720274, Count: 1, Stackable: true, StackLimit: 4, SlotMin: 65, SlotMax: 120})
	}
	req.Rewards[9].Count = 5
	if _, _, err := s.UseBooster(ctx, req); err == nil {
		t.Fatal("accepted oversized reward")
	}
	if got := stackSlots(t, s, role); len(got) != 1 || got[65] != [2]uint32{490711263, 11} {
		t.Fatalf("failed opening changed stacks: %v", got)
	}
	if active, err := s.ShopContracts(ctx, role); err != nil || len(active) != 0 {
		t.Fatalf("failed opening awarded a contract: %+v %v", active, err)
	}
	req.Rewards[9].Count = 1
	_, grants, err := s.UseBooster(ctx, req)
	if err != nil || len(grants) != 10 {
		t.Fatalf("grants %+v err %v", grants, err)
	}
	want := map[uint16][2]uint32{65: {490711263, 2}, 66: {490720274, 4}, 67: {490720274, 4}}
	if got := stackSlots(t, s, role); !maps.Equal(got, want) {
		t.Fatalf("opened jar stacks: %v", got)
	}
	if active, err := s.ShopContracts(ctx, role); err != nil || len(active) != 1 || active[0].Type != catalog.ContractSkill {
		t.Fatalf("active contracts %+v err %v", active, err)
	}
}
