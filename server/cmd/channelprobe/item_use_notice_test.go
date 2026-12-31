package main

import (
	"database/sql"
	"dnflocal/internal/characters"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMissingMaterialNoticeUsesPVFNameAndBatchDeficit(t *testing.T) {
	path := "../../../data/catalog/admin-items-v114.sqlite"
	if dir := os.Getenv("DNF_TEST_CATALOG_DIR"); dir != "" {
		path = filepath.Join(dir, "items.db")
	}
	db, e := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?mode=ro")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	text := itemUseRefusal(fmt.Errorf("open: %w", &characters.MissingMaterialError{Template: 490708135, Have: 3, Need: 10}), db)
	for _, want := range []string{"圣者遗物箱", "需要10个", "现有3个", "还差7个", "未消耗"} {
		if !strings.Contains(text, want) {
			t.Fatal(text, want)
		}
	}
	text = itemUseRefusal(fmt.Errorf("not a plain weighted-box request"), db)
	if !strings.Contains(text, "尚未适配") || !strings.Contains(text, "并非材料不足") {
		t.Fatal(text)
	}
}
