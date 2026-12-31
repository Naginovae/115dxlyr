package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"path/filepath"
	"testing"
)

func TestVaultCNLoginAndNativeCommands(t *testing.T) {
	ctx := context.Background()
	s, e := characters.Open(filepath.Join(t.TempDir(), "vault.sqlite"), characters.Policy{InitialVaultSlots: 8})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	s.ConfigureVaultCN(catalog.AccountVaultRules{Minimum: 1, Tiers: []catalog.AccountVaultTier{{Slots: 1, GoldLimit: 10000000, Cost: 100000}, {Slots: 8, GoldLimit: 100000000, Cost: 2000000}}}, nil)
	r, e := s.Create(ctx, "Storage", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.CollectGold(ctx, r.ID, "seed", 2200000); e != nil {
		t.Fatal(e)
	}
	entry := func() []entryPacket {
		t.Helper()
		plan, e := withVaultsCN(s, r.ID, []entryPacket{{"personal_vault_initialized", 0, 13, []byte{2, 24, 0, 0, 0}}})
		if e != nil || len(plan) != 3 || len(plan[0].Body) != 6 || len(plan[1].Body) != 5 || len(plan[2].Body) != 9 || plan[1].Body[0] != 49 || plan[2].Body[0] != 12 {
			t.Fatalf("entry %+v %v", plan, e)
		}
		return plan
	}
	if entry()[2].Body[1] != 0 {
		t.Fatal("not locked")
	}
	if !isVaultCommandCN(s, 305, nil) {
		t.Fatal("empty C305 not dispatched")
	}
	if _, e = vaultCommandCN(s, r.ID, 305, nil, false); e == nil {
		t.Fatal("dungeon allowed")
	}
	if _, e = vaultCommandCN(s, r.ID, 305, []byte{1}, true); e == nil {
		t.Fatal("malformed create")
	}
	// The native C305 has no body. A second press cannot charge creation again.
	for j := 0; j < 3; j++ {
		p, e := vaultCommandCN(s, r.ID, 305, nil, true)
		if j == 0 && (e != nil || len(p) != 3 || p[0].Kind != 1 || p[0].ID != 305 || p[0].Body[0] != 1 || p[2].Body[1] != 1) {
			t.Fatalf("create %+v %v", p, e)
		}
		if j != 0 && e == nil {
			t.Fatal("created twice")
		}
	}
	if g, e := s.Gold(ctx, r.ID); e != nil || g != 2100000 {
		t.Fatal(g, e)
	}
	p, e := vaultCommandCN(s, r.ID, 306, nil, true)
	if e != nil || p[0].ID != 306 || len(p[0].Body) != 16 || entry()[2].Body[1] != 8 {
		t.Fatal(p, e)
	}
	gold := make([]byte, 8)
	binary.LittleEndian.PutUint32(gold, 2000)
	for _, cmd := range []uint16{307, 308} {
		p, e = vaultCommandCN(s, r.ID, cmd, gold, true)
		if e != nil || p[0].ID != cmd || binary.LittleEndian.Uint32(p[0].Body[1:]) != 2000 {
			t.Fatal(p, e)
		}
		want := uint32(0)
		if cmd == 307 {
			want = 2000
		}
		if binary.LittleEndian.Uint32(entry()[2].Body[3:]) != want {
			t.Fatal("wrong account gold")
		}
	}
	var v vaultSessionCN
	for _, seq := range []uint16{73, 74, 73, 0, 0} {
		if _, e := v.apply(s, r.ID, 307, seq, gold, true); e != nil {
			t.Fatal(e)
		}
	}
	if binary.LittleEndian.Uint32(entry()[2].Body[3:]) != 8000 {
		t.Fatal("duplicate sequence charged twice or true repeated press ignored")
	}
	if _, e := v.apply(s, r.ID, 307, 74, make([]byte, 8), true); e == nil {
		t.Fatal("sequence reused with new amount")
	}
	item, e := s.GrantBagItem(ctx, r.ID, "upgrade", 2660237, 2, 0, "[etc]")
	if e != nil {
		t.Fatal(e)
	}
	for _, cmd := range []uint16{400, 44} {
		req := make([]byte, 16)
		binary.LittleEndian.PutUint16(req, item.Slot)
		if cmd == 44 {
			binary.LittleEndian.PutUint32(req[7:], item.Template)
		}
		if !isVaultCommandCN(s, cmd, req) {
			t.Fatal(cmd)
		}
		p, e = v.apply(s, r.ID, cmd, 81, req, true)
		if e != nil || len(p) != 4 || p[0].ID != cmd || p[1].ID != 14 || p[2].ID != 66 || p[2].Body[0] != 1 || p[3].Body[0] != 2 {
			t.Fatal(cmd, p, e)
		}
		replayed, err := v.apply(s, r.ID, cmd, 81, req, true)
		if err != nil || len(replayed) != 1 || replayed[0].ID != cmd {
			t.Fatal("lost ticket receipt", err)
		}
	}
	sort := []byte{49, 0, 2, 0, 1, 0, 0, 0}
	p, e = vaultCommandCN(s, r.ID, 20, sort, true)
	if e != nil || p[0].ID != 20 || p[0].Body[6] != 49 || p[1].Body[0] != 49 {
		t.Fatal(p, e)
	}
	sort[4] = 0
	if _, e = vaultCommandCN(s, r.ID, 20, sort, true); e == nil {
		t.Fatal("duplicate sort")
	}
}
