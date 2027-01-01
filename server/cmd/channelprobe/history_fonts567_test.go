package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"slices"
	"time"
)

func TestHistoryFonts567(t *testing.T) {
	tickets := frameFontActualTickets(t)
	products, err := catalog.LoadHistoryShop567(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "history-shop-56715.json"), tickets)
	if err != nil {
		t.Fatal(err)
	}
	fonts, err := loadHistoryFonts567(products, tickets)
	if err != nil {
		t.Fatal(err)
	}
	const template, skin = 490037529, 400000064
	if len(fonts.items) != 32 || fonts.items[template].SkinID != skin || !fonts.items[template].ExcludeRaid {
		t.Fatalf("unexpected historical fonts %v", fonts.items)
	}
	for _, id := range []uint32{490041142, 490718545, 490718546, 490718551, 490718552} {
		if fonts.items[id].SkinID == 0 {
			t.Fatalf("font box reward %d not supported", id)
		}
	}
	store, roleID, slot := ceraPackageBuyer(t, template)
	if err = store.OpenQuestsAndWallets(t.Context()); err != nil {
		t.Fatal(err)
	}
	role := characters.Role{ID: roleID}
	extra, err := store.GrantBagItem(t.Context(), roleID, "extra", template, 1, 0, "[waste]")
	if err != nil || extra.Slot != slot || extra.Quantity != 2 {
		t.Fatalf("prepare two copies: %+v %v", extra, err)
	}
	if p, err := fonts.snapshot(store, roleID); err != nil || len(p) != 0 {
		t.Fatalf("empty login: %v %v", p, err)
	}
	le := binary.LittleEndian
	use := make([]byte, 80)
	le.PutUint16(use, slot)
	use[63] = 1
	if _, handled, _ := fonts.handle(store, role, 507, use, true, false); handled {
		t.Fatal("unrelated C507 intercepted")
	}
	le.PutUint32(use[7:], 198)
	checkReject := func(r characters.Role, op uint16, p []byte, town, raid bool) {
		t.Helper()
		got, handled, err := fonts.handle(store, r, op, p, town, raid)
		if !handled || err == nil || len(got) != 1 || got[0].ID != op || got[0].Kind != 1 || got[0].Body[0] != 0 {
			t.Fatalf("accepted invalid C%d: %v %v", op, got, err)
		}
	}
	checkReject(role, 507, use, false, false)
	checkReject(role, 507, use, true, true)
	checkReject(role, 507, use[:79], true, false)
	for _, i := range []int{2, 3, 11, 15, 62, 63, 67, 79} {
		bad := bytes.Clone(use)
		bad[i]++
		checkReject(role, 507, bad, true, false)
	}
	sel := make([]byte, 88)
	le.PutUint32(sel, 2)
	le.PutUint32(sel[8:], skin)
	checkReject(role, 1565, sel, true, false)
	le.PutUint32(use[7:], 198)
	got, handled, err := fonts.handle(store, role, 507, use, true, false)
	if !handled || err != nil || len(got) != 3 || got[0].ID != 1545 || got[1].ID != 507 || got[1].Body[0] != 1 || got[1].Body[8] != 1 || got[2].ID != 13 {
		t.Fatalf("registration %v %v", got, err)
	}
	page := got[0].Body
	if page[0] != 2 || len(page) != 40 || le.Uint16(page[1:]) != 3 || le.Uint32(page[19:]) != skin {
		t.Fatalf("bad page %x", page)
	}
	le.PutUint32(use[7:], 169)
	checkReject(role, 507, use, true, false)
	items, err := store.Items(t.Context(), roleID)
	if err != nil || len(items) != 1 || items[0].Template != template || items[0].Quantity != 1 {
		t.Fatal(items, err)
	}
	for _, i := range []int{4, 12, 87} {
		bad := bytes.Clone(sel)
		bad[i] = 1
		checkReject(role, 1565, bad, true, false)
	}
	for _, category := range []uint32{2, 6, 6} {
		le.PutUint32(sel, category)
		got, handled, err := fonts.handle(store, role, 1565, sel, true, false)
		if !handled || err != nil || len(got) != 2 || got[0].ID != 1546 || len(got[0].Body) != 16 || got[0].Body[0] != byte(category) || le.Uint32(got[0].Body[1:]) != skin || got[1].ID != 1565 || len(got[1].Body) != 96 || got[1].Body[0] != 1 || !bytes.Equal(got[1].Body[1:89], sel) {
			t.Fatalf("select %d: %+v %v", category, got, err)
		}
	}
	other, err := store.Create(t.Context(), "Other", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	checkReject(other, 1565, sel, true, false)
	if p, err := fonts.snapshot(store, other.ID); err != nil || len(p) != 0 {
		t.Fatalf("ownership leaked: %v %v", p, err)
	}
	if p, err := fonts.snapshot(store, roleID); err != nil || len(p) != 3 || le.Uint32(p[1].Body[1:]) != skin || le.Uint32(p[2].Body[1:]) != skin {
		t.Fatalf("relogin: %v %v", p, err)
	}
	le.PutUint32(sel[8:], catalog.CumulativeFont567)
	if _, handled, err := fonts.handle(store, role, 1565, sel, true, false); !handled || err != nil {
		t.Fatalf("restore default: %v", err)
	}
	if p, err := fonts.snapshot(store, roleID); err != nil || len(p) != 3 || le.Uint32(p[1].Body[1:]) != skin || le.Uint32(p[2].Body[1:]) != catalog.CumulativeFont567 {
		t.Fatalf("default reset: %v %v", p, err)
	}
}

func frameFontActualTickets(t *testing.T) *catalog.UpgradeTicketCatalog {
	t.Helper()
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("actual catalog required")
	}
	p := filepath.Join(dir, "scripts-conquest.db")
	if _, e := os.Stat(p); e != nil {
		p = filepath.Join(dir, "scripts.db")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.Close() })
	a.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	return tickets
}
func TestFrameFontLegacyActual567(t *testing.T) {
	path := os.Getenv("DNF_TEST_NATIVE_ROLES")
	if path == "" {
		t.Skip("actual checkpoint required")
	}
	tickets := frameFontActualTickets(t)
	products, e := catalog.LoadHistoryShop567(filepath.Join(os.Getenv("DNF_TEST_CATALOG_DIR"), "history-shop-56715.json"), tickets)
	if e != nil {
		t.Fatal(e)
	}
	f, e := loadHistoryFonts567(products, tickets)
	if e != nil {
		t.Fatal(e)
	}
	if len(f.skins) != 190 {
		t.Fatal("actual font count", len(f.skins))
	}
	if _, ok := f.frames.Family(20072); !ok {
		t.Fatal("missing real nabel frame")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	copyPath := filepath.Join(t.TempDir(), "roles.sqlite")
	if e = os.WriteFile(copyPath, data, 0600); e != nil {
		t.Fatal(e)
	}
	store, e := characters.Open(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	roles, e := store.List(t.Context())
	if e != nil || len(roles) != 71 {
		t.Fatal(len(roles), e)
	}
	for _, r := range roles {
		state, e := store.HistoryFonts567(t.Context(), r.ID, f.valid)
		if e != nil {
			t.Fatal(r.ID, e)
		}
		packets, e := f.snapshot(store, r.ID)
		if e != nil || len(packets) != 3 {
			t.Fatal(r.ID, e, len(packets))
		}
		b := packets[0].Body
		if b[0] != 2 || binary.LittleEndian.Uint16(b[1:]) != 2 || binary.LittleEndian.Uint16(b[19:]) != 131 || len(state.Account) != 133 || len(state.Owned) != 0 {
			t.Fatal(r.ID, len(state.Account), len(state.Owned), len(b))
		}
		if r.ID == 1 && (state.Normal != 400000065 || binary.LittleEndian.Uint32(packets[1].Body[1:]) != 400000065) {
			t.Fatal(state)
		}
	}
	role := roles[0]
	for _, r := range roles {
		if r.ID == 1 {
			role = r
		}
	}
	state, e := store.FrameSkins567(t.Context(), role.ID, f.frames.Defaults, f.frames.RaidDefault, f.frames.Family)
	if e != nil || !slices.Contains(state.Account, 20072) {
		t.Fatal(state, e)
	}
	if state.Selected != [3]uint32{420000040, 50000, 60000} || !slices.Contains(state.Raid, 470000000) {
		t.Fatal(state)
	}
	// An actual owned legacy font can now be selected independently on both pages and persists.
	sel := make([]byte, 88)
	le := binary.LittleEndian
	le.PutUint32(sel, 6)
	le.PutUint32(sel[8:], 400000065)
	if got, handled, e := f.handle(store, role, 1565, sel, true, false); !handled || e != nil || len(got) != 2 {
		t.Fatal(got, handled, e)
	}
	if s, e := store.HistoryFonts567(t.Context(), role.ID, f.valid); e != nil || s.Normal != 400000065 || s.Cumulative != 400000065 {
		t.Fatal(s, e)
	}
	// Fresh character and account-scoped real PVF coupon is tested in separate database.
	fresh, e := characters.Open(filepath.Join(t.TempDir(), "fresh.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer fresh.Close()
	if e = fresh.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	if e = fresh.OpenQuestsAndWallets(t.Context()); e != nil {
		t.Fatal(e)
	}
	newRole, e := fresh.Create(t.Context(), "New", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	other, e := fresh.Create(t.Context(), "Other", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	const frameItem = 490716414
	const frame = 440000007
	def, ok, e := tickets.FrameFontUnlock567(frameItem, f.frames, f.skins)
	if !ok || e != nil || !def.Account || def.Page != 0 || !slices.Equal(def.IDs, []uint32{frame}) {
		t.Fatal(def, ok, e)
	}
	it, e := fresh.GrantBagItem(t.Context(), newRole.ID, "frame", frameItem, 1, 0, "[waste]")
	if e != nil {
		t.Fatal(e)
	}
	use := make([]byte, 80)
	le.PutUint16(use, it.Slot)
	le.PutUint32(use[7:], 198)
	use[63] = 1
	got, handled, e := f.handle(fresh, newRole, 507, use, true, false)
	if !handled || e != nil || len(got) != 3 || got[0].ID != 1545 || got[0].Body[0] != 0 || got[1].ID != 507 || got[2].ID != 13 {
		t.Fatal(got, handled, e)
	}
	shared, e := fresh.FrameSkins567(t.Context(), other.ID, f.frames.Defaults, f.frames.RaidDefault, f.frames.Family)
	if e != nil || !slices.Contains(shared.Account, frame) {
		t.Fatal(shared, e)
	}
	// Original Odyssey separate unlock is truly retained by merged page, but
	// never replaces account-owned frames. Existing selection precedence holds.
	const odysseyItem = 10420562
	oldItem, e := fresh.GrantBagItem(t.Context(), other.ID, "old-odyssey", odysseyItem, 1, 0, "[waste]")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = fresh.UseOdysseyKeepsake(t.Context(), other.ID, oldItem.Slot, odysseyItem, time.Now()); e != nil {
		t.Fatal(e)
	}
	if e = fresh.SelectOdysseyFrame(t.Context(), other.ID, true); e != nil {
		t.Fatal(e)
	}
	old, e := fresh.FrameSkins567(t.Context(), other.ID, f.frames.Defaults, f.frames.RaidDefault, f.frames.Family)
	if e != nil || old.Selected[0] != 20078 || !slices.Contains(old.Character, 20078) || !slices.Contains(old.Account, frame) {
		t.Fatal(old, e)
	}
	var ids [20]uint32
	copy(ids[:], f.frames.Defaults[:])
	latest, e := fresh.SelectFrameSkins567(t.Context(), other.ID, f.frames.Defaults, f.frames.RaidDefault, f.frames.Family, 0, ids)
	if e != nil || latest.Selected != f.frames.Defaults {
		t.Fatal(latest, e)
	}
	if owned, sel, e := fresh.OdysseyFrame(t.Context(), other.ID); e != nil || !owned || sel {
		t.Fatal(owned, sel, e)
	}
	// Actual C44 fallback registers through the same state, publishes all
	// account and char frames, and never emits the old four-row subset.
	coin, e := fresh.GrantBagItem(t.Context(), newRole.ID, "new-odyssey", odysseyItem, 1, 0, "[waste]")
	if e != nil {
		t.Fatal(e)
	}
	use44 := make([]byte, 16)
	le.PutUint16(use44, coin.Slot)
	le.PutUint32(use44[7:], odysseyItem)
	current, e := fresh.List(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range current {
		if r.ID == newRole.ID {
			newRole = r
		}
	}
	p44, handled, e := handleOdysseyItem(fresh, newRole, 44, use44, true, tickets, f.frames)
	if !handled || e != nil || len(p44) != 3 || p44[0].ID != 44 || p44[1].ID != 1545 || p44[2].ID != 13 {
		t.Fatal(p44, handled, e)
	}
	after, e := fresh.FrameSkins567(t.Context(), newRole.ID, f.frames.Defaults, f.frames.RaidDefault, f.frames.Family)
	if e != nil || !slices.Contains(after.Character, 20078) || !slices.Contains(after.Account, frame) || after.Selected != f.frames.Defaults {
		t.Fatal(after, e)
	}

}
