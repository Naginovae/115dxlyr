package adminweb

import (
	"bytes"
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/json"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestNativeGMHTTPPreviewConfirm(t *testing.T) {
	p := os.Getenv("DNF_TEST_BUFF_PVF")
	if p == "" {
		t.Skip("source required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	cat, e := catalog.ImportGMPackages(a)
	if e != nil {
		t.Fatal(e)
	}
	db, e := characters.Open(filepath.Join(t.TempDir(), "gm.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	for _, f := range []func(context.Context) error{db.OpenGameplay, db.OpenQuestsAndWallets, db.OpenMail, db.OpenAdmin} {
		if e = f(ctx); e != nil {
			t.Fatal(e)
		}
	}
	opts := make([]byte, 12)
	opts[4], opts[6] = 255, 1
	r, e := db.Create(ctx, "PackageDPS", 0, opts)
	if e != nil {
		t.Fatal(e)
	}
	q, e := db.Create(ctx, "PackageBuffer", 4, opts)
	if e != nil {
		t.Fatal(e)
	}
	s := &Server{Store: db, Token: "gm-test-token", Host: "127.0.0.1:18088", Direct: true, CNMail: true, Build: "56.7.15.0", SpecialPackages: cat}
	call := func(path string, data any, auth, origin string) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(data)
		req := httptest.NewRequest("POST", "http://"+s.Host+"/api/"+path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w
	}
	req := nativePackageRequest{Kind: "both", All: true}
	if w := call("native-preview", req, "", ""); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := call("native-preview", req, s.Token, "http://evil.test"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := call("native-preview", map[string]any{"Kind": "both", "All": true, "Raw": "bad"}, s.Token, ""); w.Code == 200 {
		t.Fatal("arbitrary raw accepted")
	}
	w := call("native-preview", req, s.Token, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var plan nativePackagePreview
	if e = json.Unmarshal(w.Body.Bytes(), &plan); e != nil || plan.Items != 6 || len(plan.Plan.Roles) != 2 {
		t.Fatal(plan, e)
	}
	req.Key = "test-native-http-0001"
	req.Digest = "wrong"
	if w = call("native-send", req, s.Token, ""); w.Code == 200 {
		t.Fatal("missing confirmation digest")
	}
	for _, id := range []int64{r.ID, q.ID} {
		m, e := db.PendingCNMail(ctx, id, true)
		if e != nil || len(m) != 0 {
			t.Fatal("preview mutated", len(m), e)
		}
	}
	req.Digest = plan.Digest
	if w = call("native-send", req, s.Token, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w = call("native-send", req, s.Token, ""); w.Code != 200 {
		t.Fatal("replay", w.Code, w.Body.String())
	}
	for i, id := range []int64{r.ID, q.ID} {
		m, e := db.PendingCNMail(ctx, id, true)
		if e != nil || len(m) != 2+2*i {
			t.Fatal("wrong mail count", len(m), e)
		}
	}
}

func TestNativeGMMigratedRolesReadOnly(t *testing.T) {
	p, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if p == "" || db == "" {
		t.Skip("read-only source and snapshot required")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	cat, e := catalog.ImportGMPackages(a)
	if e != nil {
		t.Fatal(e)
	}
	u := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(db), RawQuery: "mode=ro&immutable=1"}
	c, e := sql.Open("sqlite", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer c.Close()
	rows, e := c.Query("SELECT profession,options FROM characters WHERE account='local-stage1' ORDER BY id")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	n, items, doubles := 0, 0, 0
	for rows.Next() {
		var job byte
		var opts []byte
		if e = rows.Scan(&job, &opts); e != nil {
			t.Fatal(e)
		}
		g := characters.CreationGrowth(opts)
		v, e := cat.Plan(job, g, "both")
		if e != nil {
			t.Fatal("unsupported migrated branch", job, g, e)
		}
		n++
		items += len(v)
		if len(v) == 4 {
			doubles++
		}
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	if n != 71 || items != 152 || doubles != 5 {
		t.Fatal(n, items, doubles)
	}
	t.Logf("read-only migration snapshot: %d roles, %d native items, %d support double packages", n, items, doubles)
}
