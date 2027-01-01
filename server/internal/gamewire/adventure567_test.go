package gamewire

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestAdventure567NativeLayout(t *testing.T) {
	p := make([]byte, 16)
	binary.LittleEndian.PutUint16(p, 1)
	binary.LittleEndian.PutUint32(p[2:], 2)
	req, e := DecodeAdventureInfo567(p)
	if e != nil || req.Mode != 2 || req.RoleID != 1 {
		t.Fatal(req, e)
	}
	got, e := AdventureRoster567(req, 1, 33, characters.ExplorerRoster{Registered: []characters.Role{{ID: 7, Name: "Demo", Profession: 1, Growth: 2, Awakening: 3, Level: 115}}, Attained: []characters.ExplorerClass{{Job: 1, Growth: 2, Awakening: 3}}})
	if e != nil || len(got) != 5534 || binary.LittleEndian.Uint32(got[12:]) != 5500 {
		t.Fatal(len(got), e)
	}
	if got[0] != 1 || got[5] != 1 || binary.LittleEndian.Uint32(got[6:]) != 33 || binary.LittleEndian.Uint16(got[10:]) != 1 {
		t.Fatal("identity")
	}
	row := got[16:68]
	if row[42] != 1 || binary.LittleEndian.Uint32(row[4:]) != 7 || binary.LittleEndian.Uint32(row[8:]) != 7 || binary.LittleEndian.Uint16(row[44:]) != 3 || binary.LittleEndian.Uint32(row[48:]) != 115 {
		t.Fatal("roster field mapping")
	}
	for _, v := range got[5516:] {
		if v != 0 {
			t.Fatal("invalid native mode2 tail")
		}
	}
	if got[5216] != 1 || got[5217] != 2 || got[5218] != 3 {
		t.Fatal("attained mapping")
	}
	p[2] = 0
	req, e = DecodeAdventureInfo567(p)
	if e != nil || req.Mode != 0 {
		t.Fatal(req, e)
	}
	state := characters.ExplorerOverview567{Wallet: characters.ExplorerWalletState{Name: []byte("Demo"), Level: 10, Experience: 1000, Wallets: []characters.ExplorerWallet{{Shop: 0, Points: 50, Remainder: 21}}}, Characters: 71, CreatedDate: 20261018, Purchases: map[uint32]uint32{100: 2}}
	got, e = AdventureOverview567(req, 1, 33, state)
	if e != nil {
		t.Fatal(e)
	}
	if len(got) != 24+0x241c+4+4+17 || binary.LittleEndian.Uint32(got[20:]) != 0x241c {
		t.Fatal(len(got))
	}
	raw := got[24 : 24+0x241c]
	if binary.LittleEndian.Uint32(raw) != 10 || binary.LittleEndian.Uint64(raw[8:]) != 1000 || binary.LittleEndian.Uint16(raw[68:]) != 71 || binary.LittleEndian.Uint32(raw[72:]) != 50 || binary.LittleEndian.Uint32(raw[76:]) != 21 || binary.LittleEndian.Uint32(raw[112:]) != 100 || binary.LittleEndian.Uint32(raw[116:]) != 2 {
		t.Fatal("overview fields")
	}
	for i := 0; i < 100; i++ {
		if binary.LittleEndian.Uint32(raw[0x20f0+i*8:]) != ^uint32(0) {
			t.Fatalf("missing default marker %d", i)
		}
	}
	p[6] = 1
	if _, e = DecodeAdventureInfo567(p); e == nil {
		t.Fatal("accepted unverified nonzero padding")
	}
}

func TestAdventure567ActualAccount(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("requires actual checkpointed source and database snapshot")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportExplorerWallet(a)
	if e != nil {
		t.Fatal(e)
	}
	data, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(path, data, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	roles, e := s.List(t.Context())
	if e != nil || len(roles) != 71 {
		t.Fatal(len(roles), e)
	}
	state, e := s.ExplorerOverview567(t.Context(), roles[0].ID, rules)
	if e != nil {
		t.Fatal(e)
	}
	if state.Characters != 71 || state.Wallet.Level == 0 || len(state.Wallet.Name) == 0 {
		t.Fatal(state)
	}
	roster, e := s.ExplorerRoster(t.Context(), roles[0].ID, nil)
	if e != nil {
		t.Fatal(e)
	}
	got, e := AdventureOverview567(AdventureInfoRequest{Mode: 0, RoleID: roles[0].ID}, 1, 33, state)
	if e != nil {
		t.Fatal(e)
	}
	if binary.LittleEndian.Uint16(got[24+68:]) != 71 {
		t.Fatal("real account count")
	}
	got, e = AdventureRoster567(AdventureInfoRequest{Mode: 2, RoleID: roles[0].ID}, 1, 33, roster)
	if e != nil || len(got) != 5534 {
		t.Fatal(len(got), e)
	}
	if len(roster.Attained) == 0 {
		t.Fatal("lost true attained classes")
	}
	t.Logf("71 real characters; %d genuine registered, %d attained classes; level %d; %d true wallets", len(roster.Registered), len(roster.Attained), state.Wallet.Level, len(state.Wallet.Wallets))
}
