package adminweb

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/characters"
)

func TestGMCreatureDirectOnly(t *testing.T) {
	ctx := t.Context()
	catalogDir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if catalogDir == "" {
		t.Skip("requires the CN item index")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(catalogDir, "items.db"))+"?mode=ro&immutable=1")
	check(err)
	defer db.Close()
	path := filepath.Join(t.TempDir(), "characters.sqlite")
	store, err := characters.Open(path)
	check(err)
	defer store.Close()
	for _, open := range []func(context.Context) error{store.OpenGameplay, store.OpenAdmin, store.OpenQuestsAndWallets} {
		check(open(ctx))
	}
	role, err := store.Create(ctx, "宠物测试", 0, make([]byte, 12))
	check(err)
	initDB, err := sql.Open("sqlite", path)
	check(err)
	_, err = initDB.Exec("CREATE TABLE character_initial_state(character_id INTEGER PRIMARY KEY);INSERT INTO character_initial_state VALUES(1);DROP TABLE item_creature")
	check(err)
	check(initDB.Close())
	srv := &Server{Index: db, Store: store, Direct: true, PermanentItems: true, CNMail: true}
	var req grantRequest
	check(json.Unmarshal([]byte(`{"Key":"gm-pet-grant-123456","Items":[{"Item":400991307,"Count":1},{"Item":400991371,"Count":1},{"Item":400990817,"Count":1},{"Item":400970050,"Count":1},{"Item":400960049,"Count":1},{"Item":400950045,"Count":1}]}`), &req))
	req.Role = role.ID
	for _, row := range req.Items {
		v, e := srv.item(ctx, row.Item)
		check(e)
		if v.CNMail || v.MailReason != "" || v.MaxCount < 1 {
			t.Fatal(v)
		}
		srv.Direct = false
		v, e = srv.item(ctx, row.Item)
		check(e)
		if v.MailReason == "" {
			t.Fatal("legacy mail unexpectedly enabled", v)
		}
		srv.Direct = true
	}
	_, err = srv.grant(ctx, req)
	check(err)
	_, err = srv.grant(ctx, req)
	check(err)
	req.Key += "bad"
	req.Items[1].Reinforcement = 1
	if _, e := srv.grant(ctx, req); e == nil {
		t.Fatal("reinforced pet accepted")
	}
	items, e := store.Items(ctx, role.ID)
	check(e)
	if len(items) != 6 {
		t.Fatalf("expected six items after repeated grant and rollback, got %d", len(items))
	}
	for i, item := range items {
		if item.Space != characters.CreatureSpace || (i < 3) != (item.Creature != nil) {
			t.Fatal(item)
		}
	}
}
