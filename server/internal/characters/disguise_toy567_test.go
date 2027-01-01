package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDisguiseToy567Actual(t *testing.T) {
	path := os.Getenv("DECORATION_SKIN_PVF")
	backup := os.Getenv("DECORATION_SKIN_BACKUP")
	if path == "" || backup == "" {
		t.Skip("actual current PVF/backup")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	const toy uint32 = 10403107
	rule, e := tickets.DisguiseToy567(toy)
	if e != nil || len(rule.Forms) != 1 || rule.Forms[0].Form != 109018200 || rule.Forms[0].Seconds != 300 || rule.CooldownMS != 600000 {
		t.Fatal(rule, e)
	}
	eligible := func(id uint32) bool { _, e := tickets.DisguiseToy567(id); return e == nil }
	raw, e := os.ReadFile(backup)
	if e != nil {
		t.Fatal(e)
	}
	copyPath := filepath.Join(t.TempDir(), "save.sqlite")
	if e = os.WriteFile(copyPath, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { s.Close() }()
	ctx := context.Background()
	state, e := s.DisguiseToys567(ctx, 1, eligible)
	if e != nil || len(state.Character)+len(state.Account) != 0 {
		t.Fatal(state, e)
	}
	r, e := s.Create(ctx, "ToyTest", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, "UPDATE characters SET account='toy-test-account',level=115,slot=id WHERE id=?", r.ID); e != nil {
		t.Fatal(e)
	}
	other, e := s.Create(ctx, "OtherToyTest", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.ExecContext(ctx, "UPDATE characters SET account='toy-test-account',level=115,slot=id WHERE id=?", other.ID); e != nil {
		t.Fatal(e)
	}
	it, e := s.GrantBagItem(ctx, r.ID, "toy-reg", toy, 2, 99, "[disguise]")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	checker := func(id uint32, lv byte, n uint32, state []byte) (catalog.DisguiseToy567, error) {
		return tickets.CheckDisguiseRegistration567(id, int(lv), "[swordman]", n, state, now)
	}
	rec, replay, e := s.RegisterDisguiseToy567(ctx, r.ID, it.Slot, "toy-register", []byte{1}, eligible, checker)
	if e != nil || replay || rec.Quantity != 1 {
		t.Fatal(rec, replay, e)
	}
	rec, replay, e = s.RegisterDisguiseToy567(ctx, r.ID, it.Slot, "toy-register", []byte{1}, eligible, checker)
	if e != nil || !replay || rec.Quantity != 1 {
		t.Fatal(rec, replay, e)
	}
	if _, _, e = s.RegisterDisguiseToy567(ctx, r.ID, it.Slot, "toy-again", []byte{2}, eligible, checker); e != ErrDecorationSkinOwned567 {
		t.Fatal(e)
	}
	state, e = s.DisguiseToys567(ctx, other.ID, eligible)
	if e != nil || state.Owns(toy) {
		t.Fatal("role-bound registration leaked", state, e)
	}
	request := make([]byte, 16)
	request[0] = 2
	binary.LittleEndian.PutUint32(request[1:], 109018200)
	binary.LittleEndian.PutUint32(request[5:], toy)
	if _, _, e = s.UseDisguiseToy567(ctx, other.ID, toy, 2, 109018200, "[swordman]", rule, eligible, now, "other-toy", request); e == nil {
		t.Fatal("unowned activation")
	}
	if _, _, e = s.UseDisguiseToy567(ctx, r.ID, toy, 2, 999, "[swordman]", rule, eligible, now, "forged-toy", request); e == nil {
		t.Fatal("forged form")
	}
	end, replay, e := s.UseDisguiseToy567(ctx, r.ID, toy, 2, 109018200, "[swordman]", rule, eligible, now, "activate", request)
	if e != nil || replay || end.Sub(now) != 300*time.Second {
		t.Fatal(end, replay, e)
	}
	end2, replay, e := s.UseDisguiseToy567(ctx, r.ID, toy, 2, 109018200, "[swordman]", rule, eligible, now.Add(time.Minute), "activate", request)
	if e != nil || !replay || end2.UnixMilli() != end.UnixMilli() {
		t.Fatal(end2, replay, e)
	}
	if _, _, e = s.UseDisguiseToy567(ctx, r.ID, toy, 2, 109018200, "[swordman]", rule, eligible, now.Add(time.Minute), "activate-again", request); e == nil {
		t.Fatal("cooldown bypass")
	}
	s.Close()
	s, e = Open(copyPath)
	if e != nil {
		t.Fatal(e)
	}
	state, e = s.DisguiseToys567(ctx, r.ID, eligible)
	if e != nil || !state.Owns(toy) {
		t.Fatal(state, e)
	}
	if _, _, e = s.UseDisguiseToy567(ctx, r.ID, toy, 2, 109018200, "[swordman]", rule, eligible, now.Add(2*time.Minute), "reopen-cooldown", request); e == nil {
		t.Fatal("cooldown lost")
	}
}
