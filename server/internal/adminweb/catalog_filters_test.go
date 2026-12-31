package adminweb

import (
	"database/sql"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAdminEquipmentFilters(t *testing.T) {
	s := &Server{Index: adminCatalogFixture(t, true), Direct: true, PermanentItems: true, CNMail: true}
	_, err := s.Index.Exec(`INSERT INTO items VALUES
		(501,'万物之失衡','[weapon]','equipment/character/swordman/weapon/katana/a.equ','hash',0,0,50,'',''),
		(502,'万物之失衡','[weapon]','equipment\character\swordman\weapon\HSWORD\b.equ','hash',0,0,50,'',''),
		(503,'星光','[coat]','equipment/character/common/jacket/plate/c.equ','hash',0,0,50,'',''),
		(504,'星光','[pants]','equipment/character/common/pants/plate/d.equ','hash',0,0,50,'',''),
		(505,'星光','[coat avatar]','avatar/coat/e.equ','hash',0,0,0,'',''),
		(506,'星光','[coat]','equipment/character/common/jacket/cloth/f.equ','hash',0,0,50,'',''),
		(507,'星光','[magic stone]','common/magicstone/g.equ','hash',0,0,0,'',''),
		(508,'星光','[wrist]','common/wrist/h.equ','hash',0,0,0,'','');
		INSERT INTO item SELECT id,'equipment',kind,4,115,NULL,name,'','[swordman]',NULL,stack_limit,0
		FROM items WHERE id BETWEEN 501 AND 508;`)
	if err != nil {
		t.Fatal(err)
	}
	for query, want := range map[string]struct {
		id    uint32
		label string
	}{
		"mode=weapon&part=katana&job=swordman&rarity=4&level=115": {501, "太刀"},
		"mode=weapon&q=太刀":                  {501, "太刀"},
		"mode=equipment&part=hsword":        {502, "巨剑"},
		"mode=armor&part=coat&fabric=plate": {503, "板甲 · 上衣"},
		"mode=armor&part=pants":             {504, "板甲 · 下装"},
		"mode=avatar&part=coat+avatar":      {505, "装扮 · 上衣"},
		"mode=armor&fabric=cloth&q=星光":      {506, "布甲 · 上衣"},
		"mode=special&part=magic+stone":     {507, "魔法石"},
		"mode=jewelry&part=wrist":           {508, "手镯"},
	} {
		p := catalogResults(t, s, query)
		if len(p.Items) != 1 || p.Next != want.id || p.Items[0].Detail != want.label ||
			p.Items[0].CanGrow != (want.id != 505) || p.Items[0].CanAmplify {
			t.Errorf("query %q returned %+v", query, p)
		}
	}
	if p := catalogResults(t, s, "mode=weapon&part=katana&job=at+swordman"); len(p.Items) != 0 {
		t.Errorf("job must match a complete tag, got %+v", p)
	}
	for _, query := range []string{"mode=weapon&part=coat", "part=unknown", "mode=armor&fabric=unknown", "mode=weapon&fabric=plate", "job=unknown"} {
		if _, err := s.search(t.Context(), httptest.NewRequest("GET", "/api/items?"+query, nil)); err == nil {
			t.Errorf("accepted invalid filters %q", query)
		}
	}
}

func TestAdminWeaponFamiliesCNIndex(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to a merged CN index")
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT source FROM items WHERE kind='[weapon]' AND stackable=0")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	counts := make(map[string]int)
	total := 0
	for rows.Next() {
		v := Item{Kind: "[weapon]"}
		if err := rows.Scan(&v.Source); err != nil {
			t.Fatal(err)
		}
		label := partLabel(v)
		if label == "" {
			t.Fatalf("missing weapon family for %q", v.Source)
		}
		counts[label]++
		total++
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d weapons in %d families", total, len(counts))
	s := &Server{Index: db, Direct: true, PermanentItems: true}
	for query, want := range map[string]string{
		"mode=weapon&part=ssword&q=27001":                        "短剑",
		"mode=weapon&part=katana&level=115&rarity=8&q=101011319": "太刀",
	} {
		p := catalogResults(t, s, query)
		if len(p.Items) != 1 || p.Items[0].Detail != want || !p.Items[0].CanGrow {
			t.Errorf("query %q returned %+v", query, p)
		}
	}
}
