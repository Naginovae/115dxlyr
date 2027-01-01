package characters

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLegacyAttendanceAndCashActualSnapshot(t *testing.T) {
	p, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if p == "" || db == "" {
		t.Skip("actual source and old snapshot")
	}
	u := func(path string) string {
		return (&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(path), RawQuery: "mode=ro&immutable=1"}).String()
	}
	cache, e := sql.Open("sqlite", u(p))
	if e != nil {
		t.Fatal(e)
	}
	defer cache.Close()
	idx, e := sql.Open("sqlite", u(filepath.Join(filepath.Dir(p), "items.db")))
	if e != nil {
		t.Fatal(e)
	}
	defer idx.Close()
	var raw []byte
	if e = cache.QueryRow("SELECT payload FROM artifacts WHERE name='cn115-catalog-v2:activity-events-v2'").Scan(&raw); e != nil {
		t.Fatal(e)
	}
	attendance, e := DecodeLocalAttendance(raw, idx)
	if e != nil || !attendance.LegacyMatching {
		t.Fatal(e)
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	limits, e := catalog.ImportCashLimitRules(a)
	if e != nil {
		t.Fatal(e)
	}
	rule := limits[101307]
	if len(limits) != 77 || rule.AccountWide || rule.Maximum != 1 || rule.Period != 0 || !rule.Supported {
		t.Fatal(rule)
	}
	src, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	clone := filepath.Join(t.TempDir(), "snapshot.sqlite")
	if e = os.WriteFile(clone, src, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(clone)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	if e = s.OpenLocalAttendance(ctx); e != nil {
		t.Fatal(e)
	}
	var before int
	if e = s.db.QueryRow("SELECT count(*) FROM mail_text_v106").Scan(&before); e != nil {
		t.Fatal(e)
	}
	now := time.Unix(1798643418+1, 0)
	state, e := s.UpdateLocalAttendance(ctx, attendance, 1, now.Unix(), now.Unix(), LocalAttendanceAction{})
	if e != nil || state.Daily.Days != 7 || state.Daily.Claimed != 127 || state.Honey.Today != 3600 || state.Honey.Period != 25200 || state.Honey.DailyMask != 15 || state.Weekly.Week != 11 || state.Weekly.Reached != 2 {
		t.Fatal("wrong preserved attendance", state, e)
	}
	if _, e = s.UpdateLocalAttendance(ctx, attendance, 1, now.Unix(), now.Unix(), LocalAttendanceAction{Event: 331, Group: 0}); e != nil {
		t.Fatal(e)
	}
	var after int
	if e = s.db.QueryRow("SELECT count(*) FROM mail_text_v106").Scan(&after); e != nil || before != after {
		t.Fatal("historic reward reissued", before, after, e)
	}
	if e = s.RestoreLegacyCashLimits(ctx, 1, limits); e != nil {
		t.Fatal(e)
	}
	if e = s.RestoreLegacyCashLimits(ctx, 2, limits); e != nil {
		t.Fatal(e)
	}
	q := NativeCashQuota{Commodity: 101307, Maximum: 1, Packs: 1, Window: "once"}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = q.reserve(ctx, tx, 1); e == nil {
		t.Fatal("old role got another once-limited purchase")
	}
	tx.Rollback()
	tx, e = s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = q.reserve(ctx, tx, 2); e != nil {
		t.Fatal("other role incorrectly blocked", e)
	}
	tx.Rollback()
	var count int
	if e = s.db.QueryRow("SELECT quantity FROM cash_native_limit WHERE scope_character=1 AND commodity=101307 AND window_key='once'").Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
	t.Log("same source 331/313/387 preserved without reissued rewards; legacy commodity 101307 retained per-role once quota")
}
func TestNativeCashQuotaPurchaseReplayAndRollback(t *testing.T) {
	s, role := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if e := s.OpenQuestsAndWallets(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Cera(ctx, role, 5000); e != nil {
		t.Fatal(e)
	}
	q := &NativeCashQuota{Commodity: 101307, Maximum: 1, Packs: 1, Window: "once"}
	def := ItemPlacement{Template: 490708135, Stackable: true, StackLimit: 100, SlotMin: 121, SlotMax: 176, NativeQuota: q}
	if _, _, e := s.PurchaseShopProduct(ctx, role, 100, 0, "cash-quota-bad", def, 1, ShopBonus{Template: 490711262, Count: 0, Kind: "[material]"}); e == nil {
		t.Fatal("invalid grant succeeded")
	}
	if after, _, e := s.PurchaseShopProduct(ctx, role, 100, 0, "cash-quota-good", def, 1); e != nil || after != 4900 {
		t.Fatal(after, e)
	}
	if after, _, e := s.PurchaseShopProduct(ctx, role, 100, 0, "cash-quota-good", def, 1); e != nil || after != 4900 {
		t.Fatal("replay", after, e)
	}
	if _, _, e := s.PurchaseShopProduct(ctx, role, 100, 0, "cash-quota-new", def, 1); e == nil {
		t.Fatal("over limit")
	}
	if _, _, e := s.PurchaseShopProduct(ctx, role, 101, 0, "cash-quota-good", def, 1); e == nil {
		t.Fatal("changed replay")
	}
	after, e := s.StoredCera(ctx, role)
	if e != nil || after != 4900 {
		t.Fatal(after, e)
	}
	var count uint32
	if e = s.db.QueryRow("SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=490708135", role).Scan(&count); e != nil || count != 1 {
		t.Fatal(count, e)
	}
}
