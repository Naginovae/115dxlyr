package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// C1763's observed 64-byte envelope carries unlock with NPC=0/5012.
// Use a copied actual migrated save to prove that the request reaches the
// transactional guild handler, charges the correct PVF costs once, and
// updates native selection state. No live role is changed.
func TestGuildHall64Action567(t *testing.T) {
	cache, source := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if cache == "" || source == "" {
		t.Skip("real cache/save snapshot required")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	raw, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "roles.sqlite")
	if e = os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	roles, e := s.List(ctx)
	if e != nil {
		t.Fatal(e)
	}
	var role characters.Role
	for _, v := range roles {
		if v.ID == 1 {
			role = v
			break
		}
	}
	if role.ID == 0 {
		t.Fatal("missing migrated role")
	}
	now := time.Now()
	benefit := r.Benefits[5012]
	balance := func() (uint64, uint32) {
		t.Helper()
		g, e := s.Gold(ctx, role.ID)
		if e != nil {
			t.Fatal(e)
		}
		items, e := s.Items(ctx, role.ID)
		if e != nil {
			t.Fatal(e)
		}
		var coins uint32
		for _, i := range items {
			if i.Template == catalog.GuildCoinID {
				coins += i.Quantity
			}
		}
		return uint64(g), coins
	}
	gold, coins := balance()
	b := make([]byte, 64)
	binary.LittleEndian.PutUint32(b[1:], 3)
	binary.LittleEndian.PutUint32(b[9:], 5012)
	type wire struct {
		kind byte
		id   uint16
		body []byte
	}
	var packets []wire
	send := func(k byte, id uint16, b []byte) error {
		packets = append(packets, wire{k, id, append([]byte(nil), b...)})
		return nil
	}
	apply := func(req []byte, key string) {
		t.Helper()
		packets = nil
		ok, e := handleGuildProgress(ctx, s, role, r, 1763, req, key, 2, now, send, nil)
		if e != nil || !ok || len(packets) == 0 || packets[0].id != 1763 {
			t.Fatal(ok, e, packets)
		}
	}
	expectIDs := func(ids ...uint16) {
		t.Helper()
		if len(packets) != len(ids) {
			t.Fatalf("unexpected trainer refresh packet count %d, want %v", len(packets), ids)
		}
		for i, id := range ids {
			if packets[i].id != id {
				t.Fatalf("trainer packet %d got %d want %d", i, packets[i].id, id)
			}
		}
	}
	bad := append([]byte(nil), b...)
	bad[63] = 1
	apply(bad, "stage71-malformed")
	expectIDs(1763)
	if packets[0].body[0] != 0 {
		t.Fatal("malformed accepted")
	}
	if g, c := balance(); g != gold || c != coins {
		t.Fatal("malformed charged")
	}
	apply(b, "stage75-skip")
	expectIDs(1763, 12)
	if binary.LittleEndian.Uint32(packets[0].body[5:]) == 0 {
		t.Fatal("skipped tier accepted")
	}
	if g, c := balance(); g != gold || c != coins {
		t.Fatal("skipped tier charged")
	}
	for id := uint32(5009); id < 5012; id++ {
		req := append([]byte(nil), b...)
		binary.LittleEndian.PutUint32(req[9:], id)
		apply(req, fmt.Sprintf("stage75-prerequisite-%d", id))
		expectIDs(1763, 1814, 13)
		if binary.LittleEndian.Uint32(packets[0].body[5:]) != 0 {
			t.Fatal("sequential unlock rejected", id)
		}
	}
	newGold, newCoins := balance()
	if newGold != gold-1600000 || newCoins != coins-1200 {
		t.Fatal("prerequisite costs incorrect", newGold, newCoins, gold, coins)
	}
	gold, coins = newGold, newCoins
	apply(b, "stage71-unlock")
	expectIDs(1763, 1814, 13)
	if len(packets[1].body) != 16 || packets[1].body[11] != 2 {
		t.Fatal("unlock trainer snapshot", packets[1].body)
	}
	if len(packets[0].body) != 9 || packets[0].body[0] != 1 || binary.LittleEndian.Uint32(packets[0].body[5:]) != 0 {
		t.Fatal("native unlock rejected", packets[0].body)
	}
	if g, c := balance(); g != gold-uint64(benefit.Cost2) || c != coins-uint32(benefit.Cost1) {
		t.Fatal("incorrect PVF costs", g, c, gold, coins, benefit)
	}
	d, e := s.GuildHallDisplay(ctx, "local-stage1", role.ID, now)
	if e != nil || d.Trainer[11] != 2 {
		t.Fatal(d, e)
	}
	apply(b, "stage71-unlock")
	expectIDs(1763, 1814)
	if g, c := balance(); g != gold-uint64(benefit.Cost2) || c != coins-uint32(benefit.Cost1) {
		t.Fatal("duplicate charged")
	}
	selectBody := make([]byte, 64)
	binary.LittleEndian.PutUint32(selectBody[1:], 6)
	binary.LittleEndian.PutUint32(selectBody[9:], 5012)
	apply(selectBody, "stage71-select")
	expectIDs(1763, 1814, 12)
	if len(packets[1].body) != 16 || packets[1].body[11] != 3 {
		t.Fatal("selection trainer snapshot", packets[1].body)
	}
	if len(packets[0].body) != 9 || binary.LittleEndian.Uint32(packets[0].body[5:]) != 0 {
		t.Fatal("select rejected", packets[0].body)
	}
	d, e = s.GuildHallDisplay(ctx, "local-stage1", role.ID, now)
	if e != nil || d.Trainer[11] != 3 {
		t.Fatal(d, e)
	}
	firstNotice := append([]byte(nil), packets[2].body...)
	apply(selectBody, "stage71-select")
	expectIDs(1763, 1814)
	apply(selectBody, "stage74-select-unchanged")
	expectIDs(1763, 1814, 12)
	if string(firstNotice) == string(packets[2].body) {
		t.Fatal("unchanged selection claimed a change")
	}
	locked := append([]byte(nil), selectBody...)
	binary.LittleEndian.PutUint32(locked[9:], 5016)
	apply(locked, "stage74-locked-selection")
	expectIDs(1763)
	if binary.LittleEndian.Uint32(packets[0].body[5:]) == 0 {
		t.Fatal("invalid selection claimed success")
	}
	if g, c := balance(); g != gold-uint64(benefit.Cost2) || c != coins-uint32(benefit.Cost1) {
		t.Fatal("selection/replay changed costs", g, c)
	}
}
