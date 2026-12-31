package characters

import (
	"context"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"testing"
)

func TestAdminGrantBatchReplayAndFullBag(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	store, err := Open(filepath.Join(t.TempDir(), "test.sqlite"))
	must(err)
	defer store.Close()
	for _, open := range []func(context.Context) error{store.OpenGameplay, store.OpenAdmin, store.OpenQuestsAndWallets} {
		must(open(ctx))
	}
	role, err := store.Create(ctx, "发放测试", 0, make([]byte, 10))
	must(err)
	_, err = store.db.Exec("CREATE TABLE character_initial_state(character_id INTEGER PRIMARY KEY)")
	must(err)
	first := AdminGift{Template: 61001, Count: 4, Stackable: true, StackLimit: 10, Kind: "[material]"}
	gear := AdminGift{Template: 71001, Count: 2, Kind: "[weapon]", Reinforcement: 12, Durability: 53}
	batch := []AdminGift{first, gear}
	const key = "repeatable-grant-1234"
	if _, err = store.AdminGrant(ctx, key, role.ID, batch); err == nil {
		t.Fatal("uninitialized character accepted")
	}
	_, err = store.db.Exec("INSERT INTO character_initial_state VALUES(?)", role.ID)
	must(err)
	// Exercise store validation independently of HTTP. A bad second row
	// must roll back the first item's growth as well as the item itself.
	red := gear
	red.Count, red.Reinforcement, red.AmplifyType, red.AmplifyValue = 1, 31, 3, 5
	for i, bad := range []AdminGift{
		{Kind: "[material]", Stackable: true, Reinforcement: 31},
		{Kind: "[coat]", Reinforcement: 32},
		{Kind: "[coat]", AmplifyType: 5, AmplifyValue: 5},
		{Kind: "[coat]", AmplifyType: 3},
		{Kind: "[coat]", AmplifyValue: 5},
	} {
		bad.Template, bad.Count = 71002, 1
		if _, err = store.AdminGrant(ctx, fmt.Sprintf("%s-invalid-%d", key, i), role.ID, []AdminGift{red, bad}); err == nil {
			t.Fatal("invalid growth accepted", bad)
		}
	}
	var pending int
	must(store.db.QueryRow("SELECT count(*) FROM item_growth WHERE character_id=?", role.ID).Scan(&pending))
	if pending != 0 {
		t.Fatalf("retained growth from failed transaction: %d", pending)
	}
	result, err := store.AdminGrant(ctx, key, role.ID, batch)
	must(err)
	same, err := store.AdminGrant(ctx, key, role.ID, batch)
	must(err)
	if result != same {
		t.Fatal("different replay")
	}
	if _, err = store.AdminGrant(ctx, key, role.ID, batch[:1]); err == nil {
		t.Fatal("conflicting replay")
	}
	inventory, err := store.Items(ctx, role.ID)
	must(err)
	if len(inventory) != 3 {
		t.Fatalf("count=%d", len(inventory))
	}
	for _, i := range inventory {
		if i.Template == first.Template && i.Quantity == 4 {
			continue
		}
		if i.Template != gear.Template || len(i.State) != 212 || i.State[10] != 12 || binary.LittleEndian.Uint16(i.State[:]) != i.Slot || binary.LittleEndian.Uint16(i.State[11:]) != 53 || binary.LittleEndian.Uint32(i.State[56:]) != 0 {
			t.Fatalf("bad gear %+v", i)
		}
	}
	for slot := 11; slot <= 63; slot++ {
		_, err = store.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,?,71000,12,?)", role.ID, slot, fmt.Sprint("full-", slot))
		must(err)
	}
	if _, err = store.AdminGrant(ctx, key+"-full", role.ID, batch); err == nil {
		t.Fatal("partly full batch accepted")
	}
	var n, qty int
	must(store.db.QueryRow("SELECT count(*) FROM items WHERE character_id=?", role.ID).Scan(&n))
	must(store.db.QueryRow("SELECT quantity FROM stackable_items WHERE template=?", first.Template).Scan(&qty))
	if n != 55 || qty != 4 {
		t.Fatalf("partial grant count=%d qty=%d", n, qty)
	}
	log, err := store.AdminHistory(ctx)
	must(err)
	if len(log) != 1 {
		t.Fatal(log)
	}
}
