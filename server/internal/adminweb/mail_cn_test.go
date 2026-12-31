package adminweb

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"dnflocal/internal/characters"
)

func TestCNMailGMOptionalDelivery(t *testing.T) {
	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "gm.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err = store.OpenMail(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := store.Create(ctx, "Gift", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	backups := 0
	s := &Server{Store: store, Index: adminCatalogFixture(t, true), PermanentItems: true, Direct: true, Host: "127.0.0.1:18088", Token: "test", Backup: func(context.Context) (string, error) { backups++; return "ok", nil }}
	call := func(key string, item, count uint32, extra string, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"Key":"gm-mail-request-%s","Role":%d,"Item":%d,"Count":%d,"Body":"请领取附件。"%s}`, key, role.ID, item, count, extra)
		req := httptest.NewRequest("POST", "http://"+s.Host+"/api/mail", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != want || !json.Valid(w.Body.Bytes()) && want != 404 {
			t.Fatalf("item %d returned %d, expected %d, %s", item, w.Code, want, w.Body.String())
		}
	}
	call("off", 7, 2, "", 404)
	s.CNMail = true
	if p := catalogResults(t, s, "mailable=1&delivery=mail&mode=avatar"); len(p.Items) != 0 {
		t.Fatal("avatar in CN mail list")
	}
	if p := catalogResults(t, s, "mailable=1&mode=avatar"); len(p.Items) != 1 {
		t.Fatal("avatar excluded from direct grants")
	}
	call("empty", 0, 0, "", 400)
	call("avatar", 6, 1, "", 400)
	call("pet", 3, 1, "", 400)
	call("multi", 10000541, 2, "", 400)
	call("stack", 7, 51, "", 400)
	call("over-limit", 10000541, 1, `,"Reinforcement":32`, 400)
	call("growth-on-stack", 7, 1, `,"Reinforcement":1`, 400)
	if backups != 0 {
		t.Fatal("invalid request attempted a mutation")
	}
	call("sword", 10000541, 1, "", 200)
	call("sword", 10000541, 1, "", 200)
	call("material", 7, 50, "", 200)
	mails, err := store.PendingCNMail(ctx, role.ID, true)
	if err != nil || backups != 3 || len(mails) != 2 || mails[0].Attachment.Durability != 50 || mails[1].Attachment.Count != 50 {
		t.Fatal(backups, mails, err)
	}
	checkHistory := func(claimed bool) {
		t.Helper()
		req := httptest.NewRequest("GET", fmt.Sprintf("http://%s/api/mails?role=%d", s.Host, role.ID), nil)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != 401 {
			t.Fatalf("GM mail history requires authorization: %d", w.Code)
		}
		req.Header.Set("Authorization", "Bearer "+s.Token)
		w = httptest.NewRecorder()
		s.ServeHTTP(w, req)
		var got []mailView
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got) != 2 || got[0].Quantity != 50 || got[1].Template != 10000541 || got[1].Name != "测试长剑" || got[0].Claimed != claimed || got[1].Claimed != claimed {
			t.Fatalf("mail history %d: %s", w.Code, w.Body.String())
		}
	}
	checkHistory(false)
	if err = store.ClaimCNMail(ctx, role.ID, []uint64{mails[0].ID, mails[1].ID}, true); err != nil {
		t.Fatal(err)
	}
	checkHistory(true)
	if pending, err := store.PendingCNMail(ctx, role.ID, true); err != nil || len(pending) != 0 {
		t.Fatal(pending, err)
	}
}
