package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dnflocal/internal/characters"
)

func testApp(t *testing.T) *app {
	t.Helper()
	a := &app{path: filepath.Join(t.TempDir(), "测试 空格 &号", "characters.sqlite")}
	if err := a.presets(); err != nil {
		t.Fatal(err)
	}
	return a
}
func TestPresetsAndRequests(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	kinds, pets, direct, amps := 0, 0, 0, 0
	for i, j := range a.jobs {
		if j.ID != i+1 {
			t.Fatal("job order")
		}
		if j.Physical {
			kinds++
		}
		for _, name := range j.Names {
			if !characters.ValidName(name) {
				t.Fatalf("invalid name %s", name)
			}
		}
	}
	for _, g := range a.gifts {
		if g.Pet {
			pets++
		}
		if g.Direct {
			direct++
		}
		if g.Amp {
			amps++
		}
	}
	if kinds != 41 || pets != 6 || direct != 7 || amps != 22 {
		t.Fatal(kinds, pets, direct, amps)
	}
	for _, q := range []request{
		{Action: "create"}, {Action: "repair", IDs: []int64{1}},
		{Action: "pets", IDs: []int64{1}, Amp: 13, WithGift: true},
		{Action: "create", Create: []choice{{1, "TeSt"}, {2, "Test"}}},
		{Action: "create", Create: []choice{{70, "测试"}}},
		{Action: "create", Create: []choice{{1, "太长太长太长太长太长太长太长太长"}}},
		{Action: "create", Create: []choice{{1, "ok"}}, Amp: 32},
	} {
		if _, e := a.preview(ctx, q); e == nil {
			t.Fatalf("accepted %+v", q)
		}
	}
	if _, e := os.Stat(filepath.Dir(a.path)); !os.IsNotExist(e) {
		t.Fatal("inspection touched save directory")
	}
	h := a.handler("127.0.0.1:1111", "test")
	for _, test := range []struct {
		origin, token, body string
		status              int
	}{
		{"http://example.invalid", "test", "{}", 403}, {"", "", "{}", 403}, {"", "test", "{}{}", 400}, {"", "test", "{}", 200},
	} {
		r := httptest.NewRequest("POST", "http://127.0.0.1:1111/api/state", strings.NewReader(test.body))
		r.Header.Set("Origin", test.origin)
		r.Header.Set("X-Session", test.token)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.status {
			t.Fatal(w.Code, test.status)
		}
	}
}
func seedDB(t *testing.T, a *app) {
	t.Helper()
	s, e := characters.Open(a.path)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
}
func TestSnapshotGuards(t *testing.T) {
	a := testApp(t)
	seedDB(t, a)
	ctx := context.Background()
	p, e := a.preview(ctx, request{Action: "create", Create: []choice{{1, "test"}}})
	if e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(a.path)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.Create(ctx, "other", 0, make([]byte, 12)); e != nil {
		t.Fatal(e)
	}
	if runtime.GOOS == "windows" {
		view, _, e := a.inspect(ctx)
		if e != nil || !view.Online {
			t.Fatal("open store not blocked", e)
		}
	}
	if e = s.Close(); e != nil {
		t.Fatal(e)
	}
	if _, e = a.apply(ctx, p.Ticket); !errors.Is(e, errChanged) {
		t.Fatal("accepted stale preview", e)
	}
	if _, e = a.apply(ctx, p.Ticket); e == nil {
		t.Fatal("reused ticket")
	}
	rows, _, e := a.inspect(ctx)
	if e != nil || len(rows.Roles) != 1 || rows.Roles[0].Name != "other" {
		t.Fatal(rows.Roles, e)
	}
}
func TestV5AllJobsAndMail(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("full catalogs not set")
	}
	ctx := context.Background()
	a := testApp(t)
	a.catalog = dir
	a.policy = characters.Policy{InitialFatigue: 156, InitialVaultSlots: 8}
	q := request{Action: "create", WithGift: true, Amp: 13}
	for _, j := range a.jobs {
		q.Create = append(q.Create, choice{j.ID, j.Names[3]})
	}
	run := func(req request) result {
		t.Helper()
		p, e := a.preview(ctx, req)
		if e != nil {
			t.Fatal(e)
		}
		res, e := a.apply(ctx, p.Ticket)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = a.apply(ctx, p.Ticket); e == nil {
			t.Fatal("repeated apply")
		}
		t.Log(res.Summary)
		return res
	}
	if res := run(q); res.Backup != "" {
		t.Fatal("new db backup")
	}
	s, _, e := a.inspect(ctx)
	if e != nil || len(s.Roles) != 69 {
		t.Fatal(len(s.Roles), e)
	}
	for i, r := range s.Roles {
		if r.Name != q.Create[i].Name || r.Job != i+1 || r.Level != 115 {
			t.Fatal(r)
		}
	}
	check := func(file string, n int) {
		t.Helper()
		err := withDB(ctx, file, false, func(c *sql.Conn) error {
			for stmt, want := range map[string]int{
				"SELECT COUNT(*) FROM mail_assets_v109":                                 n * 78,
				"SELECT COUNT(*) FROM items WHERE space=7 AND slot<320":                 n * 3,
				"SELECT COUNT(*) FROM items WHERE space=7 AND slot BETWEEN 320 AND 375": n * 3,
				"SELECT COUNT(*) FROM character_armory_item":                            69 * 12,
				"SELECT COUNT(*) FROM characters WHERE awakening=3 AND level=115":       69,
			} {
				var got int
				if e := c.QueryRowContext(ctx, stmt).Scan(&got); e != nil {
					return e
				}
				if got != want {
					t.Fatal(stmt, got, want)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	check(a.path, 69)
	if _, e := a.preview(ctx, request{Action: "pets", WithGift: true, IDs: []int64{s.Roles[0].ID}}); e == nil {
		t.Fatal("pet-only duplicated the complete set")
	}
	res := run(request{Action: "gift", IDs: []int64{s.Roles[0].ID}, WithGift: true, Amp: 31})
	check(res.Backup, 69)
	check(a.path, 70)
	run(request{Action: "repair", IDs: []int64{s.Roles[0].ID, s.Roles[1].ID}})
	check(a.path, 70)
	// Capacity failure on the second character must not publish any preceding grants.
	run(request{Action: "gift", IDs: []int64{s.Roles[0].ID}, WithGift: true, Amp: 0})
	before, _ := os.ReadFile(a.path)
	p, e := a.preview(ctx, request{Action: "gift", IDs: []int64{s.Roles[1].ID, s.Roles[0].ID}, WithGift: true, Amp: 13})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = a.apply(ctx, p.Ticket); e == nil {
		t.Fatal("accepted full mailbox")
	} else {
		t.Log(e)
	}
	after, _ := os.ReadFile(a.path)
	if !bytes.Equal(before, after) {
		t.Fatal("partial grant published")
	}
	check(a.path, 71)
}

func TestV5PetOnlySupplement(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("full catalogs not set")
	}
	a := testApp(t)
	a.catalog = dir
	ctx := t.Context()
	s, err := characters.Open(a.path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, open := range []func(context.Context) error{s.OpenGameplay, s.OpenAdmin, s.OpenMail} {
		if err = open(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// Old tool sent 70 template types. The second player also has one pet,
	// and the third already received all six in a subsequent full grant.
	all, err := a.attachments(&plan{req: request{WithGift: true, Amp: 13}, rows: []target{{job: a.jobs[0]}}})
	if err != nil {
		t.Fatal(err)
	}
	var base, creatures []characters.MailAttachment
	for _, it := range all[false] {
		if it.Space == 7 {
			creatures = append(creatures, it)
		} else {
			base = append(base, it)
		}
	}
	if len(creatures) != 6 || len(base) != 79 {
		t.Fatal(len(base), len(creatures))
	}
	var ids []int64
	for i, n := range []int{0, 1, 6} {
		opts := make([]byte, 12)
		opts[4], opts[6] = 255, 1
		r, e := s.Create(ctx, []string{"待补发", "部分已有", "全部已有"}[i], 0, opts)
		if e != nil {
			t.Fatal(e)
		}
		ids = append(ids, r.ID)
		if m, e := s.SendV5Mail(ctx, r.ID, "old", append(base, creatures[:n]...)); e != nil || m != 78 {
			t.Fatal(m, e)
		}
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := withDB(ctx, a.path, true, func(c *sql.Conn) error {
		_, e := c.ExecContext(ctx, "UPDATE items SET space=3,slot=26 WHERE character_id=? AND space=7 AND slot=0", ids[1])
		return e
	}); err != nil {
		t.Fatal(err)
	}
	req := request{Action: "pets", WithGift: true, IDs: ids}
	p, e := a.preview(ctx, req)
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(p.Summary, "11 项") || len(p.Targets) != 2 || !strings.Contains(p.Targets[1], "补 5 项") {
		t.Fatal(p.Summary, p.Targets)
	}
	result, e := a.apply(ctx, p.Ticket)
	if e != nil || !strings.Contains(result.Summary, "5 只宠物、6 件宠物装备") {
		t.Fatal(result, e)
	}
	if _, e = a.apply(ctx, p.Ticket); e == nil {
		t.Fatal("duplicate ticket")
	}
	if _, e = a.preview(ctx, req); e == nil {
		t.Fatal("repeat pet-only grant")
	}
	if err = withDB(ctx, a.path, false, func(c *sql.Conn) error {
		for q, want := range map[string]int{
			"SELECT COUNT(*) FROM mail_assets_v109":                234,
			"SELECT COUNT(*) FROM items WHERE space=1":             3,
			"SELECT COUNT(*) FROM items WHERE space=7":             17,
			"SELECT COUNT(*) FROM items WHERE space=3 AND slot=26": 1,
		} {
			var n int
			if err := c.QueryRowContext(ctx, q).Scan(&n); err != nil {
				return err
			}
			if n != want {
				t.Fatal(q, n, want)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
func TestCopyOfOldSave(t *testing.T) {
	save := os.Getenv("ROLEBATCH_TEST_FIXTURE")
	if save == "" {
		t.Skip("no fixture")
	}
	a := testApp(t)
	a.catalog = os.Getenv("DNF_TEST_CATALOG_DIR")
	if err := os.MkdirAll(filepath.Dir(a.path), 0700); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(save)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(a.path, b, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	p, e := a.preview(ctx, request{Action: "create", Create: []choice{{1, "建号测试"}}, WithGift: true, Amp: 13})
	if e != nil {
		t.Fatal(e)
	}
	res, e := a.apply(ctx, p.Ticket)
	if e != nil {
		t.Fatal(e)
	}
	old, _, e := (&app{path: res.Backup, jobs: a.jobs}).inspect(ctx)
	if e != nil {
		t.Fatal(e)
	}
	next, _, e := a.inspect(ctx)
	if e != nil || len(next.Roles) != len(old.Roles)+1 {
		t.Fatal(e)
	}
	for i, r := range old.Roles {
		if next.Roles[i] != r {
			t.Fatal("old role changed")
		}
	}
}
