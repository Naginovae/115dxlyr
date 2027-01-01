package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAvatarPreset567RealTickets(t *testing.T) {
	d := os.Getenv("DNF_TEST_567_BASE")
	if d == "" {
		t.Skip()
	}
	a, e := pvf.OpenScriptCache(filepath.Join(d, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	a.SetPermanentItems(true)
	c, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Now()
	for _, x := range []struct {
		id    uint32
		job   string
		limit byte
	}{{490704493, "[swordman]", 10}, {490716173, "[fighter]", 6}, {490716173, "[swordman]", 0}, {10307576, "[fighter]", 0}} {
		max, _, e := c.CheckAvatarPresetTicket567(x.id, 115, x.job, 2, nil, now)
		if x.limit == 0 {
			if e == nil {
				t.Fatal("unsupported ticket")
			}
			continue
		}
		if e != nil || max != x.limit {
			t.Fatalf("id=%d cap=%d checksum=%s %v", x.id, max, c.Source.Checksum, e)
		}
	}
	s, e := characters.Open(filepath.Join(t.TempDir(), "preset.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(t.Context()); e != nil {
		t.Fatal(e)
	}
	role, e := s.Create(t.Context(), "PresetRole", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	id := uint32(490704493)
	def, ok := c.StackableDef(id)
	if !ok {
		t.Fatal("ticket definition")
	}
	it, e := s.GrantBagItem(t.Context(), role.ID, "ticket-stack", id, 10, 999, def.Kind)
	if e != nil {
		t.Fatal(e)
	}
	check := func(id uint32, lv byte, q uint32, raw []byte) (byte, time.Duration, error) {
		return c.CheckAvatarPresetTicket567(id, int(lv), "[swordman]", q, raw, now)
	}
	for i := 1; i <= 9; i++ {
		key := fmt.Sprint(i)
		st, e := s.ExpandAvatarPreset567(t.Context(), role.ID, it.Slot, key, []byte(key), now, check)
		if e != nil || len(st.Pages) != i+1 {
			t.Fatal(i, st, e)
		}
		if _, e = s.ExpandAvatarPreset567(t.Context(), role.ID, it.Slot, key, []byte(key), now, check); e != nil {
			t.Fatal("replay", e)
		}
		if _, e = s.ExpandAvatarPreset567(t.Context(), role.ID, it.Slot, key+"c", []byte(key+"c"), now, check); e == nil {
			t.Fatal("cooldown")
		}
		now = now.Add(5 * time.Second)
	}
	if _, e = s.ExpandAvatarPreset567(t.Context(), role.ID, it.Slot, "max", []byte("max"), now, check); e == nil {
		t.Fatal("over max")
	}
	its, e := s.Items(t.Context(), role.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, r := range its {
		if r.Template == id && r.Quantity != 1 {
			t.Fatal("ticket consumed at max", r.Quantity)
		}
	}
}
