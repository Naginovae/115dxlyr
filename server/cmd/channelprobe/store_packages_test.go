package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func cnStorePackages(t *testing.T, src selectionSource) map[uint32]catalog.CeraShopProduct {
	t.Helper()
	shop, err := catalog.LoadCeraShop(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "cerashop.json"), src.tickets.Source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	products := map[uint32]catalog.CeraShopProduct{}
	for _, row := range shop.Products {
		switch row.Kind {
		case "[booster]", avatarCeraPackage, usableCeraPackage, "[booster selection]":
			if previous, ok := products[row.ItemID]; !ok || row.CommodityID < previous.CommodityID {
				products[row.ItemID] = row
			}
		}
	}
	if len(products) != 27 {
		t.Fatalf("CN package catalog changed (%d), recheck new products", len(products))
	}
	return products
}

func TestStoreWeddingPackage510(t *testing.T) {
	src := testSelectionSource(t)
	testItemLifetimeMode(t, true)
	ctx := t.Context()
	starter, err := catalog.LoadStarter(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "starter.json"), src.tickets.Source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	var sets int
	for id, row := range cnStorePackages(t, src) {
		if row.Kind != avatarCeraPackage {
			continue
		}
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			box, ok := src.tickets.StackableDef(id)
			if !ok {
				t.Fatal("box not found")
			}
			var good, bad *catalog.Profession
			for i := range starter.Professions {
				p := &starter.Professions[i]
				if packageMatchesJob(box.Source, "[suitable job]", p.Job) {
					good = p
				} else {
					bad = p
				}
			}
			if good == nil || bad == nil {
				t.Fatal("invalid job requirements")
			}
			s, err := characters.Open(filepath.Join(t.TempDir(), "wedding.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			for _, init := range []func() error{
				func() error { return s.OpenGameplay(ctx) },
				func() error { return s.OpenQuests(ctx) },
				func() error { return s.EnsureCeraWallet(ctx) },
			} {
				if err = init(); err != nil {
					t.Fatal(err)
				}
			}
			role, err := s.Create(ctx, "Wedding", good.ID, make([]byte, 12))
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.Cera(ctx, role.ID, row.CeraPrice); err != nil {
				t.Fatal(err)
			}
			lo, hi, _ := catalog.StackableSlotRange(row.Kind)
			balance, pkg, err := s.PurchaseWithCera(ctx, role.ID, row.CeraPrice, "shop", characters.ItemPlacement{Template: id, Stackable: true, StackLimit: row.StackLimit, SlotMin: lo, SlotMax: hi}, row.Count)
			if err != nil || balance != 0 {
				t.Fatalf("purchase: %v balance=%d", err, balance)
			}
			rewards, err := ceraPackageEntries(ctx, src.index, id)
			if err != nil || len(rewards) != 10 {
				t.Fatal("not ten pieces", err)
			}
			p := make([]byte, 56)
			binary.LittleEndian.PutUint16(p, pkg.Slot)
			p[2] = 10
			for i, r := range rewards {
				item, ok := src.equipment.Item(r.Template)
				if !ok {
					t.Fatal("missing piece", r.Template)
				}
				opts, err := src.equipment.AvatarOptions(item)
				if err != nil || len(opts) == 0 {
					t.Fatalf("unresolved options for %d: %v", item.ID, err)
				}
				binary.LittleEndian.PutUint32(p[3+5*i:], item.ID)
				p[7+5*i] = byte(opts[len(opts)-1])
			}
			source := avatarPackageSource{src, starter, role}
			var gate package510Gate
			open := func(b []byte) (package510Result, error) {
				return gate.use(s, role.ID, b, true, src.tickets.StackableDef, nil, source)
			}
			source.role.Profession = bad.ID
			if _, e := open(p); e != errAvatarPackageJob {
				t.Fatal("job check", e)
			}
			source.role.Profession = good.ID
			for _, at := range []int{2, 3, 7, 53} {
				malformed := bytes.Clone(p)
				malformed[at] ^= 255
				if _, e := open(malformed); e == nil {
					t.Fatal("accepted modified byte", at)
				}
			}
			before, e := s.Items(ctx, role.ID)
			if e != nil || len(before) != 1 || before[0].Template != id {
				t.Fatal("changed before opening", before, e)
			}
			result, e := open(p)
			if e != nil || len(result.grants) != 10 {
				t.Fatal("open package", e)
			}
			packets, e := result.notifications(s, role.ID, nil)
			if e != nil || len(packets) != 5 || packets[0].ID != 160 || packets[0].Body[0] != 1 ||
				packets[3].ID != 13 || packets[3].Body[0] != 1 {
				t.Fatal("missing avatar refresh", e)
			}
			stored, e := s.Items(ctx, role.ID)
			if e != nil || len(stored) != 10 {
				t.Fatal("invalid inventory", e)
			}
			for i, r := range rewards {
				got, ok := findSlotItem(stored, 1, result.grants[i].Slot)
				if !ok || got.Template != r.Template || got.Durability != uint16(p[7+5*i]) {
					t.Fatal("wrong stored item", got)
				}
			}
			if _, e := open(p); e != errPackage510Duplicate {
				t.Fatal("duplicate", e)
			}
		})
		sets++
	}
	if sets != 18 {
		t.Fatal("missing sets", sets)
	}
	t.Logf("wedding packages=%d items=%d", sets, sets*10)
}

func TestStoreWeddingRequiresPermanentItems(t *testing.T) {
	const id = 2683326
	store, role, slot := ceraPackageBuyer(t, id)
	testItemLifetimeMode(t, false)
	lookup := func(template uint32) (catalog.Item, bool) {
		return catalog.Item{ID: template, Stackable: true, Kind: avatarCeraPackage}, template == id
	}
	var gate package510Gate
	var p [8]byte
	binary.LittleEndian.PutUint16(p[:], slot)
	source := avatarPackageSource{role: characters.Role{ID: role}}
	result, err := gate.use(store, role, p[:], true, lookup, nil, source)
	if err != errPackage510Item || result.avatar || len(result.grants) != 0 {
		t.Fatal("legacy lifetime mode entered permanent handler", result, err)
	}
	packets, e := result.notifications(store, role, err)
	if e != nil || len(packets) != 1 || packets[0].ID != 12 {
		t.Fatal("legacy rejection notification", e)
	}
	items, e := store.Items(t.Context(), role)
	if e != nil || len(items) != 1 || items[0].Template != id || items[0].Quantity != 1 {
		t.Fatal("legacy box consumed", items, e)
	}
}

func TestStoreBoosterCatalog(t *testing.T) {
	src := testSelectionSource(t)
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	archive, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	contracts, err := catalog.ImportShopContracts(archive)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	var roots, entries int
	var ids []uint32
	for id, row := range cnStorePackages(t, src) {
		if row.Kind == "[booster]" {
			ids = append(ids, id)
			roots++
		}
	}
	if roots != 7 {
		t.Fatal("missing shop boosters", roots)
	}
	ids = append(ids, 490710173, 490710174, 490710175, 490714046, 490714047, 490714048)
	for _, id := range ids {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			store, role, slot := ceraPackageBuyer(t, id)
			if err := store.OpenShopContracts(ctx, contracts); err != nil {
				t.Fatal(err)
			}
			s, err := src.tickets.StackableScript(id)
			if err != nil {
				t.Fatal(err)
			}
			dungeon := packageMatchesJob(s, "[action usable place]", "[dungeon]")
			if dungeon != storeBoosterAllowsDungeon(id) || selectionExcludesRaid(s) != storeBoosterExcludesRaid(id) {
				t.Fatal("place restriction mismatch")
			}
			groups, err := catalog.StoreBoosterGroups(s)
			if err != nil {
				t.Fatal(err)
			}
			for _, group := range groups {
				for _, entry := range group {
					r, e := storeBoosterReward(src.tickets, id, entry)
					if e != nil || r.Count != entry.Count || r.Template != entry.Template || !r.Stackable {
						t.Fatal("invalid reward", entry, e)
					}
					entries++
				}
			}
			open := func(count uint32) (characters.Item, []characters.BoosterGranted, error) {
				return openStoreBooster(store, characters.Role{ID: role, Level: 115}, slot, id, count, src.tickets)
			}
			if _, _, err = open(2); err == nil {
				t.Fatal("opened too many")
			}
			used, grants, err := open(1)
			if err != nil || used.Quantity != 0 || len(grants) != len(groups) {
				t.Fatalf("open %d: %+v %v", id, grants, err)
			}
			stored, err := store.Items(ctx, role)
			if err != nil {
				t.Fatal(err)
			}
			for i, g := range grants {
				var found bool
				for _, r := range groups[i] {
					found = found || r.Template == g.Template && r.Count == g.Count && r.Weight > 0
				}
				if !found {
					t.Fatal("unsourced reward", g)
				}
				if store.IsShopContract(g.Template) {
					continue
				}
				actual, ok := findSlotItem(stored, 0, g.Slot)
				if !ok || actual.Template != g.Template || actual.Quantity != g.Count {
					t.Fatal("missing drop", g, actual)
				}
			}
			switch id {
			case 490710157:
				if len(grants) != 2 || grants[0].Template != 490710173 {
					t.Fatal("lost guaranteed emblem reward", grants)
				}
			case 490706836, 490714046, 490714047, 490714048:
				active, err := store.ShopContracts(ctx, role)
				if err != nil || len(active) != 4 || len(stored) != 0 || len(grants) != 4 {
					t.Fatal("contract activation", grants, active, stored, err)
				}
			}
			if _, _, err = open(1); err == nil {
				t.Fatal("depleted box replayed")
			}
		})
	}
	t.Logf("shop boosters=%d nested=%d weighted entries=%d", roots, len(ids)-roots, entries)
}

func TestStoreNestedSelections(t *testing.T) {
	src := testSelectionSource(t)
	testItemLifetimeMode(t, true)
	ctx := t.Context()
	var forest, emblems int
	for _, id := range []uint32{490710176, 490710177, 490720281, 490720282, 490720283, 490720284, 490720285, 490720286} {
		plan, err := src.load(ctx, id, 115)
		if err != nil {
			t.Fatal(id, err)
		}
		for i, group := range plan.groups {
			for j := range group.Rows {
				if _, err = src.reward(ctx, id, plan, i, j); err != nil {
					t.Fatal(id, i, j, err)
				}
				if id > 490710177 {
					forest++
				} else {
					emblems++
				}
			}
		}
		if id > 490710177 {
			continue // forest packets already replayed in single_selection_test
		}
		item, ok := src.tickets.StackableDef(id)
		if !ok || !selectionExcludesRaid(item.Source) {
			t.Fatalf("unexpected raid permission on %d", id)
		}
		store, role, slot := ceraPackageBuyer(t, id)
		p := make([]byte, 16)
		binary.LittleEndian.PutUint16(p, slot)
		p[2] = 1
		binary.LittleEndian.PutUint32(p[8:], uint32(plan.groups[0].Rows[0][0]))
		_, grants, err := openSingleSelection(store, characters.Role{ID: role, Level: 115}, id, p, src.index, src.tickets, src.equipment)
		if err != nil || len(grants) != 1 || grants[0].Slot < 289 || grants[0].Slot > 360 {
			t.Fatalf("bad emblem grant %d %+v %v", id, grants, err)
		}
	}
	t.Logf("verified %d forest choices and %d emblem choices", forest, emblems)
}

func TestStoreForestOutfits(t *testing.T) {
	src := testSelectionSource(t)
	c, err := catalog.LoadAvatarBoxes(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "avatar-boxes.json"), src.tickets.Source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	var groups, pieces int
	for _, id := range []uint32{490720279, 490720280} {
		box, ok := c.Boxes[id]
		if !ok {
			t.Fatalf("avatar box %d missing: %v", id, c.Pending[id])
		}
		var store *characters.Store
		var role int64
		var slot uint16
		for i, group := range box.Categories {
			// Use a new temporary inventory before reaching the avatar capacity.
			if i%24 == 0 {
				store, role, slot = ceraPackageBuyer(t, id)
			} else {
				grant, err := store.GrantBagItem(t.Context(), role, fmt.Sprint(i), id, 1, 1, "[booster selection]")
				if err != nil {
					t.Fatal(err)
				}
				slot = grant.Slot
			}
			n := len(group.Rows)
			p := make([]byte, (11+9*n+7)&^7)
			binary.LittleEndian.PutUint16(p, slot)
			p[2], p[6], p[7], p[8+4*n] = 1, group.Category, group.Subcategory, byte(n)
			for j, r := range group.Rows {
				item := uint32(r[0])
				opts := c.Items[item].Options
				if len(opts) == 0 {
					t.Fatal("missing options for", item)
				}
				binary.LittleEndian.PutUint32(p[8+4*j:], item)
				at := 9 + 4*n + 5*j
				binary.LittleEndian.PutUint32(p[at:], item)
				p[at+4] = byte(opts[0])
			}
			_, grants, err := openAvatarBox(store, characters.Role{ID: role, Level: 115}, id, p, c)
			if err != nil || len(grants) != n {
				t.Fatalf("outfit %d/%d: %v, %d/%d", id, i, err, len(grants), n)
			}
			groups++
			pieces += n
		}
	}
	if groups != 90 || pieces != 792 {
		t.Fatal("unexpected forest outfit counts", groups, pieces)
	}
	t.Logf("forest outfits=%d parts=%d", groups, pieces)
}

func TestStoreBoosterAtomicRollback(t *testing.T) {
	src := testSelectionSource(t)
	ctx := t.Context()
	const packageID = 490710157
	s, role, slot := ceraPackageBuyer(t, packageID)
	// Both draws require a consumable slot. Only one can fit after
	// removing the bag, so neither the bag nor either drop may change.
	for i := 0; i < 31; i++ {
		if _, err := s.GrantBagItem(ctx, role, fmt.Sprint(i), 800000+uint32(i), 1, 1, "[waste]"); err != nil {
			t.Fatal(err)
		}
	}
	if _, grants, err := openStoreBooster(s, characters.Role{ID: role, Level: 115}, slot, packageID, 1, src.tickets); err == nil || len(grants) != 0 {
		t.Fatal("partial grant", grants, err)
	}
	items, err := s.Items(ctx, role)
	if err != nil || len(items) != 32 {
		t.Fatal(len(items), err)
	}
	box, ok := findSlotItem(items, 0, slot)
	if !ok || box.Template != packageID || box.Quantity != 1 {
		t.Fatal("bag lost", box)
	}
}
