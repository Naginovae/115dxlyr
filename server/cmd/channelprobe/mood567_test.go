package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMood567CurrentSource(t *testing.T) {
	d := os.Getenv("DNF_TEST_567_BASE")
	if d == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(filepath.Join(d, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	r, e := catalog.ImportMood567(a)
	if e != nil || len(r.IDs) != 48 {
		t.Fatal(len(r.IDs), e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	s, e := characters.Open(filepath.Join(t.TempDir(), "mood.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	x, e := s.Create(t.Context(), "MoodOne", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	y, e := s.Create(t.Context(), "MoodTwo", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	id := uint32(10400014)
	def, ok := tickets.StackableDef(id)
	if !ok {
		t.Fatal("source")
	}
	it, e := s.GrantBagItem(t.Context(), x.ID, "two-moods", id, 2, 999, def.Kind)
	if e != nil {
		t.Fatal(e)
	}
	check := func(item uint32, lv byte, q uint32, state []byte) (uint16, error) {
		return tickets.CheckMoodTicket567(item, r, int(lv), "[swordman]", q, state, time.Now())
	}
	i, replay, e := s.RegisterMood567(t.Context(), x.ID, r, it.Slot, "unlock1", []byte("unlock1"), check)
	if e != nil || replay || i.Quantity != 1 {
		t.Fatal(i, replay, e)
	}
	i, replay, e = s.RegisterMood567(t.Context(), x.ID, r, it.Slot, "unlock1", []byte("unlock1"), check)
	if e != nil || !replay || i.Quantity != 1 {
		t.Fatal(i, replay, e)
	}
	if _, _, e = s.RegisterMood567(t.Context(), x.ID, r, it.Slot, "unlock2", []byte("unlock2"), check); !errors.Is(e, characters.ErrMoodOwned567) {
		t.Fatal(e)
	}
	bad := uint16(47)
	if _, e = s.Mood567(t.Context(), x.ID, r, &bad); e == nil {
		t.Fatal("unowned mood")
	}
	good := uint16(34)
	m, e := s.Mood567(t.Context(), y.ID, r, &good)
	if e != nil || m.Selected != 34 || len(m.Owned) != 1 || m.Owned[0] != 34 {
		t.Fatal(m, e)
	}
	m, e = s.Mood567(t.Context(), x.ID, r, nil)
	if e != nil || m.Selected != 0 || len(m.Owned) != 1 {
		t.Fatal(m, e)
	}
	zero := uint16(0)
	m, e = s.Mood567(t.Context(), y.ID, r, &zero)
	if e != nil || m.Selected != 0 {
		t.Fatal(m, e)
	}
	items, e := s.Items(t.Context(), x.ID)
	if e != nil || len(items) != 1 || items[0].Quantity != 1 {
		t.Fatal(items, e)
	}
}
func TestMood567Wire(t *testing.T) {
	owned := gamewire.MoodOwned567([]uint16{34})
	if len(owned) != 24 || owned[0] != 5 || owned[3] != 1 || owned[5] != 34 {
		t.Fatal(owned)
	}
	b, e := gamewire.UserInfoBasic565WithEquipment(1, "Model", 0, 0, 115, nil)
	if e != nil {
		t.Fatal(e)
	}
	v, e := gamewire.WithMoodAppearance567(b, 1, 34)
	if e != nil {
		t.Fatal(e)
	}
	n := 195 + 5 + 1 + 103
	if v[n] != 34 || b[n] != 0 {
		t.Fatal("wrong mode0 mood location")
	}
	v, e = gamewire.WithMoodAppearance567(v, 1, 0)
	if e != nil || v[n] != 0 {
		t.Fatal(e)
	}
	ack := gamewire.MoodUnlockReply567(72, 20)
	if ack[0] != 0 || ack[1] != 20 || ack[3] != 72 {
		t.Fatal(ack)
	}
}
