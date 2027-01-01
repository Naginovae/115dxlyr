package adminweb

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGMAvatarActualMailAndDirect567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("actual item index")
	}
	index, e := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro&immutable=1")
	if e != nil {
		t.Fatal(e)
	}
	defer index.Close()
	cache, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer cache.Close()
	gear, e := catalog.NewPVFEquipmentLookup(cache)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "gm-avatar.sqlite")
	ctx := t.Context()
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	for _, open := range []func(context.Context) error{s.OpenGameplay, s.OpenMail, s.OpenAdmin, s.OpenQuestsAndWallets} {
		if e = open(ctx); e != nil {
			t.Fatal(e)
		}
	}
	role, e := s.Create(ctx, "GMFixture", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("CREATE TABLE character_initial_state(character_id INTEGER PRIMARY KEY);INSERT INTO character_initial_state VALUES(1)"); e != nil {
		db.Close()
		t.Fatal(e)
	}
	db.Close()
	s, e = characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	web := &Server{Store: s, Index: index, AvatarEquipment: gear, Direct: true, CNMail: true, PermanentItems: true, Host: "127.0.0.1:18088", Token: "fixture"}
	const item uint32 = 401560131
	def, ok := gear.Item(item)
	if !ok {
		t.Fatal("avatar definition missing")
	}
	opt, e := gear.DefaultAvatarOption(def)
	if e != nil {
		t.Fatal(e)
	}
	v, e := web.item(ctx, item)
	if e != nil || !v.CNMail {
		t.Fatal(v.CNMail, e)
	}
	post := func(op, key, fields string) {
		body := fmt.Sprintf(`{"Key":"%s","Role":%d,%s}`, key, role.ID, fields)
		req := httptest.NewRequest("POST", "http://"+web.Host+"/api/"+op, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+web.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		web.ServeHTTP(w, req)
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	post("mail", "avatar-http-mail", fmt.Sprintf(`"Item":%d,"Count":1,"Body":"GM"`, item))
	post("grant", "avatar-http-grant", fmt.Sprintf(`"Items":[{"Item":%d,"Count":1}]`, item))
	m, e := s.PendingCNMail(ctx, role.ID, true)
	if e != nil || len(m) != 1 || m[0].Attachment.Durability != opt || !m[0].Attachment.IsAvatarAttachment() {
		t.Fatal(m, e)
	}
	if e = s.ClaimCNMail(ctx, role.ID, []uint64{m[0].ID}, true); e != nil {
		t.Fatal(e)
	}
	rows, e := s.Items(ctx, role.ID)
	if e != nil || len(rows) != 2 {
		t.Fatal(e, len(rows))
	}
	for _, row := range rows {
		if row.Space != 1 || row.Template != item || len(row.State) != 212 || binary.LittleEndian.Uint16(row.State[11:]) != opt {
			t.Fatal("bad native direct/mail state")
		}
	}
}
