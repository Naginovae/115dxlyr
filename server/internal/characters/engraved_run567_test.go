package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestEngravedRunPersistence567(t *testing.T) {
	f := os.Getenv("DNF_TEST_ENGRAVED_CACHE")
	if f == "" {
		t.Skip("original engraved CTP required")
	}
	a, e := pvf.OpenScriptCache(f)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.LoadEngravedRules567(a)
	if e != nil {
		t.Fatal(e)
	}
	st, id := dungeonEntryStore(t, 156)
	ctx := t.Context()
	if e = st.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 31, 3, 0, 0, 0, time.UTC)
	const src = "fixture-source"
	if e = st.BeginEngraved567(ctx, id, "r", rules, 100005274, src, now); e == nil {
		t.Fatal("accepted low level")
	}
	if _, e = st.db.Exec("UPDATE characters SET level=115 WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	if e = st.BeginEngraved567(ctx, id, "r", rules, 100005274, src, now); e == nil {
		t.Fatal("accepted missing prerequisite")
	}
	for _, q := range []int{22600, 23170, 26604} {
		stat := "completed"
		n := 0
		if q == 26604 {
			stat = "accepted"
			n = 1
		}
		if _, e = st.db.Exec("INSERT INTO quests(character_id,quest_id,source,status,remaining) VALUES(?,?,?,?,?)", id, q, src, stat, n); e != nil {
			t.Fatal(e)
		}
	}
	if e = st.BeginEngraved567(ctx, id, "r", rules, 100004531, src, now); e == nil {
		t.Fatal("accepted old nightmare")
	}
	if e = st.BeginEngraved567(ctx, id, "r", rules, 100005274, src, now); e != nil {
		t.Fatal(e)
	}
	if e = st.BeginEngraved567(ctx, id, "r", rules, 100005274, src, now); e != nil {
		t.Fatal("identical replay", e)
	}
	if e = st.BeginEngraved567(ctx, id, "r", rules, 100005273, src, now); e == nil {
		t.Fatal("changed replay")
	}
	if e = st.BeginEngraved567(ctx, id, "r2", rules, 100005273, src, now); e == nil {
		t.Fatal("separate variant bypassed weekly cap")
	}
	if e = st.EnterEngravedMap567(ctx, id, "r", rules, 100017791, now); e == nil {
		t.Fatal("skipped trial")
	}
	if e = st.EnterEngravedMap567(ctx, id, "r", rules, 100017790, now); e != nil {
		t.Fatal(e)
	}
	if _, e = st.FinishEngravedBoss567(ctx, id, "r", rules, 100005274, 100017790, 109019855, now); e == nil {
		t.Fatal("trial was counted as final")
	}
	if e = st.FinishEngravedTrial567(ctx, id, "r", rules, 109019855, now); e == nil {
		t.Fatal("premature trial completed")
	}
	if _, e = st.EarnEngravedTrial567(ctx, id, "r", rules, 109019854, 20, now); e == nil {
		t.Fatal("wrong monster rewarded")
	}
	if _, e = st.EarnEngravedTrial567(ctx, id, "r", rules, 109019855, 40, now); e != nil {
		t.Fatal(e)
	}
	if items, e := st.EarnEngravedTrial567(ctx, id, "r", rules, 109019855, 40, now); e != nil || len(items) != 0 {
		t.Fatal("replayed threshold", items, e)
	}
	if _, e = st.EarnEngravedTrial567(ctx, id, "r", rules, 109019855, 100, now); e != nil {
		t.Fatal(e)
	}
	if e = st.FinishEngravedTrial567(ctx, id, "r", rules, 109019855, now); e != nil {
		t.Fatal(e)
	}
	if e = st.EnterEngravedMap567(ctx, id, "r", rules, 100017791, now); e != nil {
		t.Fatal(e)
	}
	if e = st.EnterEngravedMap567(ctx, id, "r", rules, 100017792, now); e == nil {
		t.Fatal("auxiliary death world used as final")
	}
	if _, e = st.FinishEngravedBoss567(ctx, id, "r", rules, 100005274, 100017791, 109019855, now); e == nil {
		t.Fatal("wrong final boss accepted")
	}
	if yes, e := st.FinishEngravedBoss567(ctx, id, "r", rules, 100005274, 100017791, 109019854, now); e != nil || !yes {
		t.Fatal("actual final quest not settled", yes, e)
	}
	if yes, e := st.FinishEngravedBoss567(ctx, id, "r", rules, 100005274, 100017791, 109019854, now); e != nil || yes {
		t.Fatal("duplicate settlement")
	}
	var n uint32
	if e = st.db.QueryRow("SELECT remaining FROM quests WHERE character_id=? AND quest_id=26604", id).Scan(&n); e != nil || n != 0 {
		t.Fatal("quest receipt", n, e)
	}
	if e = st.db.QueryRow("SELECT sum(quantity) FROM stackable_items WHERE character_id=? AND template=10428266", id).Scan(&n); e != nil || n != 100 {
		t.Fatal("phase material count", n, e)
	}
	if e = st.BeginEngraved567(ctx, id, "next", rules, 100005273, src, now.Add(7*24*time.Hour)); e != nil {
		t.Fatal("next week denied", e)
	}
	if _, e = st.db.Exec("INSERT INTO stackable_items VALUES(?,65,10429026,1)", id); e != nil {
		t.Fatal(e)
	}
	if _, _, e = st.OpenEngravedBox567(ctx, id, 65, rules, [2]uint32{10429028, 10429028}); e == nil {
		t.Fatal("duplicate item choice")
	}
	if _, g, e := st.OpenEngravedBox567(ctx, id, 65, rules, [2]uint32{10429028, 100333546}); e != nil || len(g) != 2 {
		t.Fatal("mixed reward box", g, e)
	}
	if _, _, e = st.OpenEngravedBox567(ctx, id, 65, rules, [2]uint32{10429028, 100333546}); e == nil {
		t.Fatal("duplicate box open")
	}
}
