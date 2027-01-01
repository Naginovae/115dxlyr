package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWeddingActualVenuePartnerRoute567(t *testing.T) {
	src, db, wpath := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES"), os.Getenv("DNF_TEST_WEDDING_WORLD")
	if src == "" || db == "" || wpath == "" {
		t.Skip("actual source, copied save and world")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportMarriage(a)
	if e != nil {
		t.Fatal(e)
	}
	ceremony, e := catalog.ImportWeddingCeremony567(a)
	if e != nil {
		t.Fatal(e)
	}
	cat, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	w, e := catalog.LoadWorld(wpath)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "test.sqlite")
	if e = os.WriteFile(p, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	if e = s.OpenMarriage(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenMarriageFeatures567(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenWorld(ctx); e != nil {
		t.Fatal(e)
	}
	roles, e := s.List(ctx)
	if e != nil || len(roles) != 71 {
		t.Fatal(e)
	}
	x, y := roles[0], roles[1]
	now := time.Date(2026, 12, 31, 11, 0, 0, 0, time.FixedZone("CN", 8*3600))
	if e = s.ChangeMarriage(ctx, x.ID, y.ID, 1, rules, now, "engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	hub := newSocialHub()
	cx := hub.attach(characters.SocialIdentity{Role: x, Account: "local-stage1"}, 1, 25)
	cy := hub.attach(characters.SocialIdentity{Role: y, Account: "local-stage1"}, 1, 25)
	tx := &world.Session{Catalog: &w, Store: s, Role: x, Position: characters.Position{Town: 38, Area: 0, X: 803, Y: 254}}
	ty := &world.Session{Catalog: &w, Store: s, Role: y, Position: characters.Position{Town: 40, Area: 0, X: 401, Y: 186}}
	for _, v := range []*world.Session{tx, ty} {
		if e = v.Validate(v.Position); e != nil {
			t.Fatal(e)
		}
	}
	hub.update(cx, x, tx.Position.Town, tx.Position.Area, true)
	hub.updateWeddingPosition567(cx, tx.Position)
	hub.update(cy, y, ty.Position.Town, ty.Position.Area, true)
	hub.updateWeddingPosition567(cy, ty.Position)
	wx, wy := weddingFeatureSession567{clock: func() time.Time { return now }}, weddingFeatureSession567{clock: func() time.Time { return now }}
	opts := weddingFeatureOptions567{ceremony: true, visit: true, capsule: true}
	var sent []entryPacket
	send := func(k byte, i uint16, b []byte) error {
		sent = append(sent, entryPacket{"test", k, i, append([]byte(nil), b...)})
		return nil
	}
	event := func(map[string]any) {}
	offer := make([]byte, 8)
	binary.LittleEndian.PutUint32(offer[1:], uint32(y.ID))
	offer[5] = 2
	if h, e := wx.handle(opts, s, x, 1026, offer, "offer", true, tx, hub, cx, ceremony, cat.StackableDef, send, event); !h || e != nil || len(sent) != 1 || binary.LittleEndian.Uint32(sent[0].Body[1:]) != 0 {
		t.Fatal(sent, e)
	}
	q, _ := hub.drain(cy)
	if len(q) != 1 || q[0].ID != 988 || len(q[0].Body) != 11 {
		t.Fatal("invite not delivered", q)
	}
	accept := make([]byte, 16)
	binary.LittleEndian.PutUint32(accept[1:], uint32(x.ID))
	accept[5] = 2
	sent = nil
	if h, e := wy.handle(opts, s, y, 1027, accept, "accept", true, ty, hub, cy, ceremony, cat.StackableDef, send, event); !h || e != nil || binary.LittleEndian.Uint32(sent[0].Body[1:]) != 0 {
		t.Fatal(sent, e)
	}
	sent = nil
	if e = wx.tick(opts, s, x, tx, true, hub, cx, send); e != nil {
		t.Fatal(e)
	}
	if e = wy.tick(opts, s, y, ty, true, hub, cy, send); e != nil {
		t.Fatal(e)
	}
	if tx.Position.Town != 39 || tx.Position.Area != 6 || ty.Position.Area != 6 {
		t.Fatal(tx.Position, ty.Position)
	}
	count := 0
	for _, v := range sent {
		if v.ID == 995 && len(v.Body) == 79 {
			count++
		}
	}
	if count != 2 {
		t.Fatal("missing two reservation notifications", count)
	}
	now = now.Add(301 * time.Second)
	if e = wx.tick(opts, s, x, tx, true, hub, cx, send); e != nil {
		t.Fatal(e)
	}
	for _, c := range []*socialClient{cx, cy} {
		q, _ := hub.drain(c)
		seen := false
		for _, v := range q {
			if v.ID == 998 && len(v.Body) == 68 {
				seen = true
			}
		}
		if !seen {
			t.Fatal("missing real ceremony notification")
		}
	}
	rel, e := s.Marriage(ctx, x.ID)
	if e != nil || rel.State != 4 {
		t.Fatal(rel, e)
	}
	// Both later appear in source-validated ordinary towns: visit destination
	// comes from the live peer quote and rejects a changed coordinate.
	tx.Position = characters.Position{Town: 38, Area: 0, X: 803, Y: 254}
	ty.Position = characters.Position{Town: 40, Area: 0, X: 401, Y: 186}
	hub.update(cx, x, tx.Position.Town, tx.Position.Area, true)
	hub.updateWeddingPosition567(cx, tx.Position)
	hub.update(cy, y, ty.Position.Town, ty.Position.Area, true)
	hub.updateWeddingPosition567(cy, ty.Position)
	sent = nil
	if _, e = wx.handle(opts, s, x, 1037, nil, "quote", true, tx, hub, cx, ceremony, cat.StackableDef, send, event); e != nil || len(sent) != 1 || len(sent[0].Body) != 23 || binary.LittleEndian.Uint32(sent[0].Body[1:]) != 0 {
		t.Fatal(sent, e)
	}
	ty.Position.X++
	hub.updateWeddingPosition567(cy, ty.Position)
	sent = nil
	if _, e = wx.handle(opts, s, x, 1038, nil, "stale", true, tx, hub, cx, ceremony, cat.StackableDef, send, event); e != nil || sent[0].Body[0] != 0 {
		t.Fatal("stale quote accepted", sent, e)
	}
	sent = nil
	if _, e = wx.handle(opts, s, x, 1037, nil, "quote2", true, tx, hub, cx, ceremony, cat.StackableDef, send, event); e != nil {
		t.Fatal(e)
	}
	sent = nil
	if _, e = wx.handle(opts, s, x, 1038, nil, "visit", true, tx, hub, cx, ceremony, cat.StackableDef, send, event); e != nil || len(sent) != 3 || sent[0].Body[0] != 1 || sent[1].ID != 23 || sent[2].ID != 24 || tx.Position.X != ty.Position.X || tx.Position.Town != ty.Position.Town {
		t.Fatal(sent, tx.Position, e)
	}
	t.Log("actual source hall39/6 and two real-session state machines, exact N99579/N99868, live partner stale-location rejection and current N23/N24")
}
