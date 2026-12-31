package adminweb

import (
	"database/sql"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func adminCatalogFixture(t *testing.T, cn bool) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	exec(`CREATE TABLE items(
		id INTEGER PRIMARY KEY, name TEXT NOT NULL, kind TEXT NOT NULL, source TEXT NOT NULL,
		sha TEXT NOT NULL, stackable INTEGER NOT NULL, stack_limit INTEGER NOT NULL,
		durability INTEGER NOT NULL, expires TEXT NOT NULL, mail_reason TEXT NOT NULL);
		INSERT INTO items VALUES
		(2,'特殊货币','[etc]','test.stk','hash',1,0,0,'',''),
		(3,'宠物','[creature]','test.equ','hash',0,0,0,'',''),
		(4,'徽章','[avatar emblem]','test.stk','hash',1,10,0,'',''),
		(5,'森林礼包','[usable cera package]','test.stk','hash',1,0,0,'2026-12-10 06:00:00','限时'),
		(6,'测试武器装扮','[weapon avatar]','test.equ','hash',0,0,0,'',''),
		(7,'概率 100%','[material]','test.stk','hash',1,50,0,'',''),
		(10000541,'测试长剑','[weapon]','test.equ','hash',0,0,50,'','');
		WITH RECURSIVE series(x) AS (VALUES(10) UNION ALL SELECT x+1 FROM series WHERE x<60)
		INSERT INTO items SELECT x,'材料'||x,'[material]','test.stk','hash',1,0,0,'','' FROM series;`)
	if cn {
		exec(`CREATE TABLE item(
			id INTEGER PRIMARY KEY, kind TEXT NOT NULL, type TEXT NOT NULL, rarity INTEGER,
			level INTEGER NOT NULL, grade INTEGER, name TEXT NOT NULL, reference TEXT NOT NULL,
			jobs TEXT NOT NULL, set_index INTEGER, stack_limit INTEGER, import_script INTEGER NOT NULL);
			INSERT INTO item SELECT id,CASE WHEN stackable THEN 'stackable' ELSE 'equipment' END,
				kind,NULL,1,NULL,name,'','[all]',NULL,stack_limit,1 FROM items;
			UPDATE item SET level=115, rarity=4,jobs='[swordman]' WHERE id=10000541;
			UPDATE items SET mail_reason='只读物品索引，未校验邮件发放条件', expires='';`)
	}
	return db
}

type catalogPage struct {
	Items []Item
	More  bool
	Next  uint32
}

func catalogResults(t *testing.T, s *Server, params string) catalogPage {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/items?"+params, nil)
	resp, err := s.search(t.Context(), r)
	if err != nil {
		t.Fatal(params, err)
	}
	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var out catalogPage
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAdminCatalogSearchAndMailEligibility(t *testing.T) {
	s := &Server{Index: adminCatalogFixture(t, true), PermanentItems: true}
	for params, want := range map[string]uint32{
		"q=森林&mode=package":                 5,
		"mode=avatar":                       6,
		"q=时装":                              6,
		"mode=equipment&level=115&rarity=4": 10000541,
		"mode=weapon&q=WeApOn":              10000541,
		"mode=material&q=%25":               7,
		"mode=pet":                          3,
		"mode=stackable&q=5&mailable=1":     5,
		"mode=consumable&q=礼包":              5,
	} {
		result := catalogResults(t, s, params)
		if len(result.Items) != 1 || result.Next != want || result.More {
			t.Fatalf("query %q returned unexpected page %+v", params, result)
		}
	}
	if p := catalogResults(t, s, "mode=pet&mailable=1"); len(p.Items) != 0 || p.More {
		t.Fatalf("unsupported pet reported as mailable: %+v", p)
	}
	first := catalogResults(t, s, "mode=mail")
	if len(first.Items) != 50 || first.Items[0].ID != 5 || first.Next != 56 || !first.More {
		t.Fatalf("bad first page length=%d last=%d more=%v", len(first.Items), first.Next, first.More)
	}
	last := catalogResults(t, s, "mode=mail&after=56")
	if len(last.Items) != 5 || last.Items[0].ID != 57 || last.Next != 10000541 || last.More {
		t.Fatalf("bad second page %+v", last)
	}
	for _, id := range []uint32{2, 3, 4, 5, 6, 7, 10000541} {
		item, err := s.item(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		want := map[uint32]uint32{5: 1_000_000, 6: 100, 7: 50, 10000541: 56}[id]
		if item.MaxCount != want || (item.MailReason != "") != (want == 0) {
			t.Errorf("id=%d wanted max=%d, got %+v", id, want, item)
		}
	}
	v := last.Items[len(last.Items)-1]
	if v.Rarity == nil || *v.Rarity != 4 || v.Jobs != "[swordman]" || v.Level != 115 || first.Items[0].Rarity != nil {
		t.Fatalf("detail fields lost: %+v", v)
	}
	s.PermanentItems = false
	if p := catalogResults(t, s, "mode=mail"); len(p.Items) != 0 {
		t.Fatal("unverified expiry information accepted")
	}
}

func TestAdminCatalogLegacyAndMalformedQueries(t *testing.T) {
	s := &Server{Index: adminCatalogFixture(t, false)}
	p := catalogResults(t, s, "mode=mail")
	if p.Items[0].ID != 6 || p.Items[0].Level != -1 || p.Items[0].Rarity != nil {
		t.Fatalf("legacy catalog did not preserve expiry and unknown detail fields: %+v", p.Items[0])
	}
	for _, params := range []string{"level=115", "level=116", "rarity=11", "after=-1", "mode=other"} {
		if _, err := s.search(t.Context(), httptest.NewRequest("GET", "/api/items?"+params, nil)); err == nil {
			t.Errorf("accepted %s", params)
		}
	}
	if p := catalogResults(t, s, "q="+url.QueryEscape("' OR 1=1 --")); len(p.Items) > 0 {
		t.Fatal("expected a literal keyword search")
	}
}

func TestAdminCatalogCNIndex(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to a merged CN index")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	s := &Server{Index: db, PermanentItems: true}
	start := time.Now()
	p := catalogResults(t, s, "mode=package&mailable=1&q=森林流浪乐团礼包")
	t.Logf("CN lookup: %d matching packages in %s", len(p.Items), time.Since(start))
	for _, v := range p.Items {
		if v.ID == 490720278 && v.MailReason == "" && v.MaxCount == 1_000_000 && v.Kind == "[usable cera package]" {
			w := catalogResults(t, s, "q=101001156&mode=weapon&level=115&rarity=8")
			if len(w.Items) != 1 || w.Items[0].Durability == 0 || w.Items[0].MailReason != "" {
				t.Fatalf("expected a CN 115 weapon, got %+v", w)
			}
			return
		}
	}
	t.Fatal("CN package lookup failed")
}
