package characters

import (
	"maps"
	"testing"
)

func TestReviveCoinNormalizeAndReceipts(t *testing.T) {
	ctx := t.Context()
	s, role := dungeonEntryStore(t, 156)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	other, err := s.Create(ctx, "Other", 0, make([]byte, 10))
	must(err)
	must(s.ensureVaultTables(ctx, s.db))
	_, err = s.db.Exec("INSERT INTO vault_stackables VALUES(?,0,1,82)", role)
	must(err)
	_, err = s.db.Exec(`INSERT INTO stackable_items VALUES
		(?,65,1,51),(?,3,8474,1),(?,2,1,19),(?,66,1,4),(?,65,1,8)`, role, role, role, role, other.ID)
	must(err)
	_, err = s.db.Exec("INSERT INTO stackable_pickups VALUES('drop',?,65,1)", role)
	must(err)
	old, err := s.SpendReviveCoin(ctx, role, "old", 1)
	must(err)
	if old.Item.Slot != 65 || old.Remaining != 54 {
		t.Fatal(old)
	}
	_, err = s.db.Exec("INSERT INTO stackable_items VALUES(?,1,1,3)", role)
	must(err)
	for range 2 {
		n, err := s.NormalizeReviveCoins(ctx, role)
		must(err)
		if n != 57 {
			t.Fatalf("balance %d", n)
		}
	}
	pickup, err := s.CollectStackable(ctx, role, "drop", 1, 1)
	must(err)
	retry, err := s.SpendReviveCoin(ctx, role, "old", 1)
	must(err)
	if retry.Charged || retry.Item.Slot != 1 || retry.Item.Quantity != 57 || pickup.Slot != 1 || pickup.Quantity != 57 {
		t.Fatalf("stale receipts: %+v %+v", pickup, retry)
	}
	got, err := s.SpendReviveCoin(ctx, role, "new", 1)
	must(err)
	if !got.Charged || got.Item.Slot != 1 || got.Remaining != 56 {
		t.Fatal(got)
	}
	var vault int
	must(s.db.QueryRow("SELECT quantity FROM vault_stackables WHERE character_id=? AND template=1", role).Scan(&vault))
	want := map[uint16][2]uint32{1: {1, 56}, 2: {1, 19}, 3: {8474, 1}}
	if vault != 82 || !maps.Equal(stackSlots(t, s, role), want) || stackSlots(t, s, other.ID)[65] != [2]uint32{1, 8} {
		t.Fatal("changed other inventory or currency")
	}
}

func TestReviveCoinDeliveryAndMoves(t *testing.T) {
	ctx := t.Context()
	s, role := dungeonEntryStore(t, 156)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.OpenQuestsAndWallets(ctx))
	must(s.OpenAdmin(ctx))
	_, err := s.db.Exec("CREATE TABLE character_initial_state(character_id INTEGER PRIMARY KEY)")
	must(err)
	_, err = s.db.Exec("INSERT INTO character_initial_state VALUES(?)", role)
	must(err)
	_, err = s.Cera(ctx, role, 500)
	must(err)
	empty, err := s.NormalizeReviveCoins(ctx, role)
	must(err)
	if empty != 0 || len(stackSlots(t, s, role)) != 0 {
		t.Fatal("normalization created coins")
	}
	_, err = s.db.Exec("INSERT INTO stackable_items VALUES(?,65,1,50)", role)
	must(err)
	placement := ItemPlacement{Stackable: true, Template: 1, SlotMin: 65, SlotMax: 120}
	after, bought, err := s.PurchaseWithCera(ctx, role, 100, "100004", placement, 1)
	must(err)
	if after != 400 || bought.Slot != 1 || bought.Quantity != 51 {
		t.Fatalf("purchase %d %+v", after, bought)
	}
	for range 2 {
		_, err = s.AdminGrant(ctx, "revive-wallet-repeat", role, []AdminGift{{Template: 1, Count: 2, Stackable: true, Kind: "[material]"}})
		must(err)
		_, err = s.CollectStackable(ctx, role, "pickup", 1, 1)
		must(err)
		_, err = s.TutorialReward(ctx, role, "start", 1, 1, 3, 3)
		must(err)
	}
	tx, err := s.db.BeginTx(ctx, nil)
	must(err)
	defer tx.Rollback()
	items, err := grantQuestStack(ctx, tx, role, 1, 4, 1)
	must(err)
	must(tx.Commit())
	if len(items) != 1 || items[0].Slot != 1 || items[0].Quantity != 61 {
		t.Fatalf("quest %+v", items)
	}
	p := identitySortPermutation()
	p[1], p[65] = 65, 1
	if _, err = s.SortStackableByPermutation(ctx, role, p); err == nil {
		t.Fatal("sorted wallet to consumable bag")
	}
	if _, err = s.MoveBagSlotsWith(ctx, role, 1, 65, 1, 0, 1, nil); err == nil {
		t.Fatal("moved wallet to consumable bag")
	}
	if got := stackSlots(t, s, role); len(got) != 1 || got[1] != [2]uint32{1, 61} {
		t.Fatal(got)
	}
	if _, _, err = s.PurchaseWithCera(ctx, role, 100, "over", placement, 2147483647); err == nil {
		t.Fatal("overfilled wallet")
	}
	balance, err := s.StoredCera(ctx, role)
	must(err)
	if balance != 400 || stackSlots(t, s, role)[1] != [2]uint32{1, 61} {
		t.Fatal("rejected purchase changed cash or coins")
	}
}

func TestReviveCoinNormalizeRollback(t *testing.T) {
	for kind, setup := range map[string]string{
		"occupied":  "INSERT INTO stackable_items VALUES(?,1,42,9)",
		"equipment": "INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,1,901,5,'other')",
		"overflow":  "INSERT INTO stackable_items VALUES(?,1,1,2147483647)",
	} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			s, role := dungeonEntryStore(t, 156)
			if _, err := s.db.Exec(setup, role); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec("INSERT INTO stackable_items VALUES(?,65,1,51)", role); err != nil {
				t.Fatal(err)
			}
			before := stackSlots(t, s, role)
			if _, err := s.NormalizeReviveCoins(ctx, role); err == nil {
				t.Fatal("accepted invalid wallet")
			}
			if !maps.Equal(before, stackSlots(t, s, role)) {
				t.Fatal("lost existing slot or balance")
			}
		})
	}
}
