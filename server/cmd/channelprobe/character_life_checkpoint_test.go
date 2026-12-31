package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func TestCharacterLifeCheckpoint(t *testing.T) {
	save := os.Getenv("DNF_TEST_LIFE_SAVE")
	if save == "" {
		t.Skip("requires the level 115 character 214 checkpoint")
	}
	dir, a, ds := orderCatalogFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	file := func(name string) string { return filepath.Join(dir, name) }
	gameplay, err := catalog.LoadGameplay(file("gameplay.json"), ds.Source.Checksum)
	check(err)
	kept, pending, err := gameplay.ImportDungeonGameplay(a, ds)
	check(err)
	if len(kept.Dungeons) != 6 || len(pending) > 0 {
		t.Fatalf("missing order dungeons: %v", pending)
	}
	wc, err := catalog.LoadWorld(file("world.json"))
	check(err)
	qc, err := catalog.LoadQuests(file("quests.json"))
	check(err)
	options, err := catalog.LoadRandomOptions(file("random-options.json"), ds.Source.Checksum)
	check(err)
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	oldPermanent, oldFame := permanentItems, fameByTemplate
	permanentItems = true
	fameByTemplate = func(id uint32) (uint32, error) { return gameplay.EquipmentFame(id, lookup) }
	defer func() { permanentItems, fameByTemplate = oldPermanent, oldFame }()
	names, err := sql.Open("sqlite", "file:"+filepath.ToSlash(file("items.db"))+"?mode=ro&immutable=1")
	check(err)
	defer names.Close()

	// This checkpoint already paid for the original run. Replay one new
	// entry and all subsequent operations on a private, disposable copy.
	original, err := os.ReadFile(save)
	check(err)
	path := filepath.Join(t.TempDir(), "life.sqlite")
	check(os.WriteFile(path, original, 0600))
	db, err := characters.Open(path)
	check(err)
	defer db.Close()
	check(db.OpenGameplay(ctx))
	check(db.OpenWorld(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	roles, err := db.List(ctx)
	check(err)
	i := slices.IndexFunc(roles, func(r characters.Role) bool { return r.ID == 2 })
	if i < 0 || roles[i].Name != "214" || roles[i].Level != 115 {
		t.Fatal("missing level 115 character 214 (actor 2)")
	}
	role := roles[i]
	pos, err := db.LoadPosition(ctx, role.ID, wc.Source.Checksum, characters.Position{})
	check(err)
	town := &world.Session{Position: pos, Store: db, Role: role, Catalog: &wc}
	q := &quest.Session{Store: db, Role: role, Catalog: &qc, Gameplay: &gameplay, World: town}
	body, err := hex.DecodeString(orderEndkeeperRequest)
	check(err)
	d, err := selectOrderDungeon(db, role.ID, kept, body, town, role.Level)
	check(err)
	if d.ID != 100005014 {
		t.Fatalf("selected dungeon %d", d.ID)
	}
	s, err := tutorial.NewQuestDungeon(d, uint16(role.ID))
	check(err)
	s.Store, s.Role, s.Gameplay, s.RandomOptions = db, role.ID, &gameplay, &options
	s.Run, s.OnClear, s.EntryCosts = "life-checkpoint", q.ClearMap, orderEntryCosts(d, names)
	s.FatigueUsed, s.FatigueLimit, err = db.FatigueState(ctx, role.ID)
	check(err)

	// Compare the entire inventory so an update to another slot cannot
	// hide behind a correct total for template 1.
	legacy, err := db.Items(ctx, role.ID)
	check(err)
	if !slices.ContainsFunc(legacy, func(it characters.Item) bool {
		return it.Space == 0 && it.Slot == 65 && it.Template == 1 && it.Quantity == 50
	}) {
		t.Fatal("checkpoint requires 50 legacy coins in slot 65")
	}
	n, err := db.NormalizeReviveCoins(ctx, role.ID)
	check(err)
	expected, err := db.Items(ctx, role.ID)
	check(err)
	coin := slices.IndexFunc(expected, func(it characters.Item) bool { return it.Space == 0 && it.Slot == 1 })
	stone := slices.IndexFunc(expected, func(it characters.Item) bool { return it.Template == 10362429 })
	if n != 50 || coin < 0 || expected[coin].Template != 1 || expected[coin].Quantity != n ||
		stone < 0 || expected[stone].Quantity <= 49 || s.FatigueUsed != 30 {
		t.Fatal("missing coin wallet, entry materials or original fatigue")
	}
	verifyWallet := func(want uint32) {
		t.Helper()
		items, err := db.Items(ctx, role.ID)
		check(err)
		b := gamewire.MainInventorySnapshot(items, 1071)
		count := 0
		for row := b[5:]; len(row) > 0; row = row[212:] {
			if binary.LittleEndian.Uint32(row[2:]) == 1 {
				count++
				if binary.LittleEndian.Uint16(row) != 1 || binary.LittleEndian.Uint32(row[6:]) != want {
					t.Fatalf("wallet row %x", row[:10])
				}
			}
		}
		if count != 1 {
			t.Fatal("wallet rows", count)
		}
	}
	verifyWallet(50)
	type balance struct {
		gold, cera uint32
		xp         uint64
	}
	balances := func() balance {
		t.Helper()
		gold, err := db.Gold(ctx, role.ID)
		check(err)
		cera, err := db.StoredCera(ctx, role.ID)
		check(err)
		xp, err := db.TotalExperience(ctx, role.ID)
		check(err)
		return balance{gold, cera, xp}
	}
	before := balances()
	verifyCharge := func() {
		t.Helper()
		items, err := db.Items(ctx, role.ID)
		check(err)
		used, _, err := db.FatigueState(ctx, role.ID)
		check(err)
		if used != 38 || !reflect.DeepEqual(items, expected) || balances() != before {
			t.Fatalf("unexpected charge or reward, want 38 fatigue used, %d stones and %d coins", expected[stone].Quantity, expected[coin].Quantity)
		}
	}
	type reply struct {
		kind byte
		id   uint16
		body []byte
	}
	expect := func(got []tutorial.Packet, want ...reply) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("got %d replies, want %d", len(got), len(want))
		}
		for i, w := range want {
			p := got[i]
			if p.Kind != w.kind || p.ID != w.id || (w.body != nil && !bytes.Equal(p.Body, w.body)) {
				t.Fatalf("reply %d = %d/%d %x, want %d/%d %x", i, p.Kind, p.ID, p.Body, w.kind, w.id, w.body)
			}
		}
	}
	packets, err := s.Handle(16, body)
	check(err)
	fatigue := reply{0, 36, gamewire.FatigueState(38, s.FatigueLimit)}
	expect(packets, reply{1, 16, []byte{1}}, reply{0, 14, nil}, fatigue, reply{0, 28, nil}, reply{0, 29, nil})
	expected[stone].Quantity -= 49
	verifyCharge()
	packets, err = s.Handle(37, make([]byte, 16))
	check(err)
	expect(packets, reply{1, 37, []byte{1}}, reply{0, 3, nil}, reply{0, 30, nil})
	room := s.Room.ID
	death, err := hex.DecodeString("cb08f500000000000000000000000000")
	check(err)
	revive := []byte{2, 0, 0, 0, 0, 0, 0, 0}
	dead := reply{0, 32, []byte{2, 0, 0, 0, 0xcb, 8, 0xf5, 0}}
	alive := reply{0, 32, []byte{2, 0, 1, 0, 0xcb, 8, 0xf5, 0}}
	ack := reply{1, 41, []byte{1, 2, 0, 0, 0, 0, 0, 0}}
	life := func(cmd, seq uint16, request []byte, wantDead bool, want ...reply) {
		t.Helper()
		packets, err := s.HandleLife(cmd, seq, request)
		check(err)
		expect(packets, want...)
		if !s.Active || !s.Loaded || s.Room.ID != room || s.PlayerDead() != wantDead || s.Completed {
			t.Fatalf("CMD%d seq %d changed room or failed to set dead=%t", cmd, seq, wantDead)
		}
		verifyCharge()
	}
	// Session at 17:25:22. No CMD41 or CMD42 followed this purchase.
	report, err := hex.DecodeString("4007dc00000000000000000000000000")
	check(err)
	life(40, 63, report, true, reply{0, 32, []byte{2, 0, 0, 0, 0x40, 7, 0xdc, 0}})
	buy, err := hex.DecodeString("00000100000000a48601000100000000000000000000000000ffff0000000002000000ffff0000000031000000ffff000000000c000000ffff00000000000000")
	check(err)
	purchase, err := characters.DecodeCeraPurchase(buy)
	check(err)
	shop, err := catalog.LoadCeraShop(file("cerashop.json"), ds.Source.Checksum)
	check(err)
	product, ok := shop.Product(purchase.Items[0].CommodityID)
	if !ok || product.CeraPrice != 100 {
		t.Fatal("missing single coin")
	}
	ok, err = deathShopRequest(s, role.ID, product, 64)
	check(err)
	if !ok {
		t.Fatal("death purchase was not recognized")
	}
	lo, hi, _ := characters.StackableSlotRange(product.Kind)
	after, grant, err := db.PurchaseWithCera(ctx, role.ID, product.CeraPrice, "life-checkout", characters.ItemPlacement{
		Template: product.ItemID, Stackable: product.Stackable, StackLimit: product.StackLimit, SlotMin: lo, SlotMax: hi,
	}, product.Count)
	check(err)
	if grant.Slot != 1 || grant.Quantity != 51 || after != before.cera-100 {
		t.Fatal("incorrect checkout", grant, after)
	}
	verifyWallet(51)
	before.cera -= 100
	now := time.Now()
	s.PurchasedRevival(64, now)
	if _, err := deathShopRequest(s, role.ID, product, 64); err == nil {
		t.Fatal("accepted a second charge")
	}
	packets, leave, err := s.RecoverDeath(now.Add(2 * time.Second))
	check(err)
	expect(packets, reply{0, 32, []byte{2, 0, 1, 0, 0x40, 7, 0xdc, 0}}, reply{0, 14, gamewire.ReviveCoinUpdate(50)})
	if leave || s.PlayerDead() || !s.DeathDeadline().IsZero() {
		t.Fatal("death not recovered after confirmed purchase")
	}
	verifyWallet(50)
	if _, err := deathShopRequest(s, role.ID, product, 64); err == nil {
		t.Fatal("replayed purchase after revival would charge twice")
	}
	life(41, 65, revive, false, ack)
	life(40, 123, death, true, dead)
	s.Drops = map[uint32]tutorial.Drop{8192: {Map: room, Gold: 1}}
	pickup := make([]byte, 32)
	binary.LittleEndian.PutUint32(pickup, 8192)
	packets, err = s.Handle(43, pickup)
	check(err)
	expect(packets, reply{1, 43, []byte{0, 21, 0, 0, 0, 0, 0, 0}})
	move := make([]byte, 128)
	move[0], move[1] = s.Room.X+1, s.Room.Y
	packets, err = s.Handle(45, move)
	check(err)
	expect(packets)
	if s.Drops[8192].Collected || !s.PlayerDead() || s.Room.ID != room || !s.Loaded {
		t.Fatal("dead actor picked up gold or changed rooms")
	}
	verifyCharge()

	expected[coin].Quantity--
	update := gamewire.ReviveCoinUpdate(expected[coin].Quantity)
	life(41, 124, revive, false, alive, ack, reply{0, 14, update})
	life(41, 124, revive, false, alive, ack)
	life(40, 123, death, false)
	life(40, 125, death, true, dead)
	life(41, 124, revive, true, reply{1, 41, []byte{0, 22, 0, 0, 0, 0, 0, 0}})

	deadline := soloDeathDeadline(s, town, &role)
	packets, leave, err = s.RecoverDeath(deadline)
	check(err)
	if deadline.IsZero() || !leave || len(packets) != 0 {
		t.Fatal("silent client was stranded")
	}
	out, err := normalReturnPackets(s, town)
	check(err)
	packets = nil
	for _, p := range out {
		packets = append(packets, tutorial.Packet(p))
	}
	expect(packets, fatigue, reply{1, 42, []byte{1}},
		reply{0, 23, gamewire.UserArea(s.Actor, pos.Town, pos.Area, pos.X, pos.Y)},
		reply{0, 24, gamewire.AreaUsers(s.Actor, pos.Town, pos.Area, pos.X, pos.Y)},
		reply{0, 3, []byte{1, 2, 0, 0}})
	if s.Active || s.Loaded || s.PlayerDead() || s.Completed || town.Position != pos {
		t.Fatal("abandonment did not restore the original town and close the dungeon")
	}
	if _, err := s.HandleLife(41, 126, revive); err == nil {
		t.Fatal("accepted revival after returning to town")
	}
	verifyCharge()
}
