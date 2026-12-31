package characters

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func mockEmblem567(id uint32) (catalog.Item, bool) {
	if id < 100 || id > 104 {
		return catalog.Item{}, false
	}
	return catalog.Item{ID: id, Kind: "[avatar emblem]", Stackable: true, StackLimit: 20, Source: catalog.Script{Cells: []pvf.Token{
		{Type: 3, Text: "[avatar emblem target type]"},
		{Type: 6, Text: []string{"[A socket]", "[B socket]", "[C socket]", "[D socket]", "[S socket]"}[id-100]},
		{Type: 3, Text: "[/avatar emblem target type]"},
	}}}, true
}
func TestEmblem567AllowedGroups(t *testing.T) {
	for color := 0; color <= 4; color++ {
		def, _ := mockEmblem567(uint32(100 + color))
		for group := -1; group <= 7; group++ {
			want := color < 4 && (color == group || group == 4) || color == 4 && (group == 5 || group == 6)
			if allowsEmblem567(def, group) != want {
				t.Fatal(color, group)
			}
		}
		def.Kind = "[material]"
		if allowsEmblem567(def, 4) {
			t.Fatal("not an emblem")
		}
	}
}
func TestEmblem567FullBagAtomicReplay(t *testing.T) {
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(filepath.Join(t.TempDir(), "emblems.sqlite"))
	check(err)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	check(s.OpenEmblems567(ctx))
	role, err := s.Create(ctx, "Emblem", 0, make([]byte, 12))
	check(err)
	// First consume a single source unit, then occupy every emblem slot.
	_, e := s.CollectStackable(ctx, role.ID, "first", 100, 20, [2]uint16{289, 289})
	check(e)
	set := EmblemChange567{Group: 4, Slot: 5, BagSlot: 289, Template: 100}
	check(s.ExchangeEmblem567(ctx, role.ID, set, mockEmblem567))
	for slot := uint16(289); slot <= 360; slot++ {
		id, n := uint32(5000+slot), uint32(1)
		if slot == 289 {
			id, n = 101, 2
		}
		if slot == 290 {
			id = 102
		}
		_, e = s.CollectStackableCount(ctx, role.ID, fmt.Sprint("fill", slot), id, n, 20, [2]uint16{slot, slot})
		check(e)
	}
	remove := EmblemChange567{Group: 4, Slot: 5, BagSlot: -1, Previous: 100}
	swap := EmblemChange567{Group: 4, Slot: 5, BagSlot: 289, Template: 101, Previous: 100}
	for _, req := range []EmblemChange567{remove, swap} {
		if e = s.ExchangeEmblem567(ctx, role.ID, req, mockEmblem567); e == nil {
			t.Fatal("lost item on full bag")
		}
		board, e := s.Emblems567(ctx, role.ID)
		check(e)
		var quantity int
		check(s.db.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=289 AND template=101", role.ID).Scan(&quantity))
		if quantity != 2 || board[4][5] != 100 {
			t.Fatal("partial exchange", quantity, board)
		}
	}
	// Swapping with a single held unit frees exactly one destination.
	swap.Template, swap.BagSlot = 102, 290
	check(s.ExchangeEmblem567(ctx, role.ID, swap, mockEmblem567))
	var item uint32
	check(s.db.QueryRowContext(ctx, "SELECT template FROM stackable_items WHERE character_id=? AND slot=290", role.ID).Scan(&item))
	if item != 100 {
		t.Fatal("old socket not returned", item)
	}
	// Competing requests must not debit more than one unit.
	concurrent := EmblemChange567{Group: 1, Slot: 0, BagSlot: 289, Template: 101}
	outcomes := make(chan error, 8)
	var wg sync.WaitGroup
	for range cap(outcomes) {
		wg.Add(1)
		go func() { defer wg.Done(); outcomes <- s.ExchangeEmblem567(ctx, role.ID, concurrent, mockEmblem567) }()
	}
	wg.Wait()
	close(outcomes)
	n := 0
	for err := range outcomes {
		if err == nil {
			n++
		} else if !errors.Is(err, ErrEmblemStale567) {
			t.Fatal(err)
		}
	}
	if n != 1 {
		t.Fatal("unexpected commits", n)
	}
	var remain int
	check(s.db.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND slot=289 AND template=101", role.ID).Scan(&remain))
	if remain != 1 {
		t.Fatal("extra item debit", remain)
	}
}
