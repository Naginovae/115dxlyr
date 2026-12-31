package adminweb

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSecurityAndBoundedSearch(t *testing.T) {
	db := adminCatalogFixture(t, false)
	s := &Server{Index: db, Token: "test-secret", Host: "127.0.0.1:18088"}
	call := func(path, token, origin, host string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "http://"+host+path, nil)
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	for path, mime := range map[string]string{"/v18/": "text/html", "/v18/gm.js": "text/javascript", "/v18/gm.css": "text/css"} {
		w := call(path, "", "", s.Host)
		if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), mime) || w.Body.Len() == 0 || w.Header().Get("Content-Security-Policy") == "" || strings.Contains(w.Body.String(), s.Token) {
			t.Fatal("V1.8 UI", path, w.Code)
		}
	}
	if w := call("/api/items", "", "", s.Host); w.Code != 401 {
		t.Fatal(w.Code)
	}
	if w := call("/api/items", s.Token, "http://evil.test", s.Host); w.Code != 403 {
		t.Fatal(w.Code)
	}
	if w := call("/api/items", s.Token, "", "evil.test"); w.Code != 403 {
		t.Fatal(w.Code)
	}
	w := call("/api/items", s.Token, "", s.Host)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var p struct {
		Items []Item
		More  bool
		Next  uint32
	}
	if e := json.Unmarshal(w.Body.Bytes(), &p); e != nil {
		t.Fatal(e)
	}
	if len(p.Items) != 50 || !p.More {
		t.Fatal(len(p.Items), p.More)
	}
	w = call("/api/items?q=10000541", s.Token, "", s.Host)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "10000541") {
		t.Fatal(w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "测试长剑") {
		t.Fatal("Chinese source name missing")
	}
}
