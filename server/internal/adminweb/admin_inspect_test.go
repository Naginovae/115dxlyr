package adminweb

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestAdminInspectLoadout(t *testing.T) {
	ctx := t.Context()
	tmp := filepath.Join(t.TempDir(), "gm.sqlite")
	store, err := characters.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err = store.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := store.Create(ctx, "Test", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	index, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	index.SetMaxOpenConns(1)
	_, err = index.Exec(`CREATE TABLE meta(key TEXT,value TEXT);
		INSERT INTO meta VALUES('source','catalog');
		CREATE TABLE items(id INTEGER PRIMARY KEY,name TEXT,kind TEXT);
		INSERT INTO items VALUES(123,'短剑','[weapon]')`)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Store: store, Index: index, QuestNames: map[uint32]string{33: "史诗 · 通关地图"}, Host: "127.0.0.1:18088", Token: "test-only"}
	v, err := s.inspect(ctx, role.ID)
	if err != nil || v.(roleInspection).Items == nil || v.(roleInspection).Quests == nil {
		t.Fatalf("expected empty lists, got %+v %v", v, err)
	}
	item, err := store.Collect(ctx, role.ID, "drop:test", 123, 42)
	if err != nil {
		t.Fatal(err)
	}
	state := gamewire.InventoryStateRecord(item)
	if err := state.ApplyGrowth(gamewire.GrowthState{Reinforcement: 11, AmplifyType: 2, AmplifyValue: 55, Card: 87, CardLevel: 1}); err != nil {
		t.Fatal(err)
	}
	state[87] = 8
	db, err := sql.Open("sqlite", tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("INSERT INTO item_growth VALUES (?,?,?,'now')", item.ID, role.ID, state[:]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO stackable_items VALUES (?,80,456,7)", role.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.AcceptQuest(ctx, role.ID, 33, "catalog", 2); err != nil {
		t.Fatal(err)
	}
	get := func(id, token string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", "http://"+s.Host+"/api/inspect?role="+id, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w
	}
	id := strconv.FormatInt(role.ID, 10)
	if get(id, "").Code != 401 || get("bad", s.Token).Code != 400 || get("9999", s.Token).Code != 400 {
		t.Fatal("invalid GM session or role accepted")
	}
	result := get(id, s.Token)
	var out roleInspection
	if err := json.Unmarshal(result.Body.Bytes(), &out); err != nil || result.Code != 200 || out.Role != role.ID {
		t.Fatalf("invalid inspection response %d %v", result.Code, err)
	}
	if len(out.Items) != 2 || len(out.Quests) != 1 || out.Quests[0].Name != s.QuestNames[33] || out.Quests[0].Remaining != 2 {
		t.Fatalf("unexpected view %+v", out)
	}
	gear, stack := out.Items[0], out.Items[1]
	if gear.Name != "短剑" || gear.Kind != "[weapon]" || gear.Stackable || gear.Durability != 42 || gear.Reinforcement != 11 ||
		gear.AmplifyType != 2 || gear.AmplifyValue != 55 || gear.Forge != 8 || gear.Card != 87 || gear.CardLevel != 1 {
		t.Fatalf("invalid gear %+v", gear)
	}
	if stack.Template != 456 || !stack.Stackable || stack.Quantity != 7 || stack.Name != "" {
		t.Fatalf("unknown stack was hidden or mislabeled %+v", stack)
	}
}

// Exercise an optional private checkpoint on a temporary copy only.
func TestAdminInspectCNCopy(t *testing.T) {
	path, dir := os.Getenv("DNF_TEST_CHECKPOINT"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if path == "" || dir == "" {
		t.Skip("set DNF_TEST_CHECKPOINT and DNF_TEST_CATALOG_DIR for integration")
	}
	save, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	copyPath := filepath.Join(t.TempDir(), "copy.sqlite")
	if err := os.WriteFile(copyPath, save, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := characters.Open(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	index, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	var hash string
	if err := index.QueryRow("SELECT value FROM meta WHERE key='source'").Scan(&hash); err != nil {
		t.Fatal(err)
	}
	names, err := LoadInspectQuests(filepath.Join(dir, "quests.json"), hash)
	if err != nil || names[3149] != "史诗 · 通关地图" {
		t.Fatalf("invalid quest summary %q %v", names[3149], err)
	}
	s := &Server{Store: store, Index: index, QuestNames: names}
	roles, err := store.AdminRoles(t.Context())
	if err != nil || len(roles) == 0 {
		t.Fatal("no roles", err)
	}
	for _, r := range roles {
		got, err := s.inspect(t.Context(), r.ID)
		if err != nil {
			t.Fatal(err)
		}
		v := got.(roleInspection)
		t.Logf("items=%d active=%d completed=%d", len(v.Items), len(v.Quests), v.Completed)
		for _, item := range v.Items {
			if item.Template == 490720278 && item.Name != "森林流浪乐团礼包" {
				t.Fatalf("invalid package name %q", item.Name)
			}
		}
	}
}

// Regression for two saves with the same character IDs. Only a disposable
// private copy may receive these grants.
func TestGM567GiftCopy(t *testing.T) {
	path, dir := os.Getenv("DNF_TEST_AVATAR_567"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if path == "" || dir == "" {
		t.Skip("requires a private 56.7 checkpoint")
	}
	save, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(t.TempDir(), "copy.sqlite")
	if err = os.WriteFile(tmp, save, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := characters.Open(tmp)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.OpenMail(t.Context()); err != nil {
		t.Fatal(err)
	}
	index, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer index.Close()
	s := &Server{Host: "127.0.0.1:18088", Token: "test", SavePath: tmp, SaveName: "cn-567-test", Build: "56.7.15.0", Store: store, Index: index, Direct: true, CNMail: true, PermanentItems: true}
	post := func(route, body string, code int) {
		t.Helper()
		req := httptest.NewRequest("POST", "http://"+s.Host+"/api/"+route, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != code {
			t.Fatalf("%s %d: %s", route, w.Code, w.Body.String())
		}
	}
	grant := `{"Key":"gm-copy-567-grant-1234","Role":3,"Items":[{"Item":490708161,"Count":1},{"Item":490709636,"Count":1},{"Item":490039045,"Count":1}]}`
	mail := `{"Key":"gm-copy-567-mail-1234","Role":3,"Item":490039045,"Count":1,"Body":"测试"}`
	s.CheckTarget = func() error { return errors.New("server changed") }
	post("grant", grant, 400)
	post("mail", mail, 400)
	s.CheckTarget = func() error { return nil }
	post("grant", grant, 200)
	post("mail", mail, 200)
	post("grant", grant, 200)
	post("mail", mail, 200)
	var n int
	q, err := sql.Open("sqlite", "file:"+filepath.ToSlash(tmp)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err = q.QueryRow("SELECT count(*) FROM admin_operations_v114 WHERE request_key LIKE 'gm-copy-567-%'").Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
}
