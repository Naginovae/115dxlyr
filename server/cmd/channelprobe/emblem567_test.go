package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestEmblem567TownExchange(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to CN cache")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	tickets, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	ctx := t.Context()
	db := filepath.Join(t.TempDir(), "stars.sqlite")
	s, err := characters.Open(db)
	check(err)
	defer func() { s.Close() }()
	initDB := func() { check(s.OpenGameplay(ctx)); check(s.OpenQuestsAndWallets(ctx)); check(s.OpenEmblems567(ctx)) }
	initDB()
	role, err := s.Create(ctx, "Star", 0, make([]byte, 12))
	check(err)
	other, err := s.Create(ctx, "Second", 0, make([]byte, 12))
	check(err)
	const yellow1, yellow2 uint32 = 490718830, 490718832
	for n, id := range []uint32{yellow1, yellow2} {
		slot := uint16(289 + 3*n)
		rows, e := s.CollectStackableCount(ctx, role.ID, fmt.Sprint("badge", n), id, 2, 0, [2]uint16{slot, slot})
		check(e)
		if len(rows) != 1 || rows[0].Slot != slot {
			t.Fatal(rows)
		}
	}
	var session emblemSession567
	le := binary.LittleEndian
	packet := func(from, item, target, old uint32) []byte {
		p := make([]byte, 32)
		le.PutUint32(p[1:], 1)
		le.PutUint32(p[5:], from)
		le.PutUint32(p[9:], item)
		le.PutUint32(p[13:], target)
		le.PutUint32(p[17:], old)
		return p
	}
	boardID := func(profile []byte) uint32 {
		t.Helper()
		starred, e := withEmblems567(s, profile)
		check(e)
		offset, e := gamewire.ActorEmblemOffset567(starred)
		check(e)
		expanded, e := gamewire.ActorBasic567(starred)
		check(e)
		return le.Uint32(expanded[offset+4+24:])
	}
	apply := func(seq uint16, p []byte, town, success bool, expect uint32) {
		t.Helper()
		var sent []uint16
		var result []byte
		send := func(kind byte, id uint16, body []byte) error {
			sent = append(sent, id)
			if id == 2 && (kind != 0 || boardID(body) != expect) {
				t.Fatal("board refresh", seq, expect)
			}
			if id == 2407 {
				result = bytes.Clone(body)
			}
			return nil
		}
		refresh := func(reason string, items []characters.Item, owner int64, force bool) bool {
			sent = append(sent, 2)
			return reason == "emblem567" && force && owner == role.ID
		}
		if !session.handleEmblem567(s, role, tickets, p, seq, town, send, refresh, func(map[string]any) {}) {
			t.Fatal("exchange ended session", seq)
		}
		if len(result) != 24 || (result[0] == 1) != success {
			t.Fatal(seq, result)
		}
		if town && !slices.Equal(sent, []uint16{13, 2, 2, 2407}) || !town && !slices.Equal(sent, []uint16{2407}) {
			t.Fatal("unexpected response order", sent)
		}
	}
	checkBag := func(first, second uint32) {
		t.Helper()
		got := map[uint32]uint32{}
		all, e := s.Items(ctx, role.ID)
		check(e)
		for _, it := range all {
			if it.Template == yellow1 || it.Template == yellow2 {
				got[it.Template] += it.Quantity
			}
		}
		if got[yellow1] != first || got[yellow2] != second {
			t.Fatal("unexpected quantities", got)
		}
	}
	// Captured 15:52 C2407 sequence 189..194. The zero-filled old
	// profile advertised item 0. Reject its three bogus removal requests
	// without creating coins, losing an item or closing the connection.
	p := packet(289, yellow1, 0, 0)
	apply(189, p, true, true, yellow1)
	apply(189, p, true, true, yellow1)
	checkBag(1, 2)
	for i := range 3 {
		apply(uint16(190+i), packet(math.MaxUint32, math.MaxUint32, uint32(i), 0), true, false, yellow1)
	}
	apply(193, packet(292, yellow2, 0, 0), true, false, yellow1)
	apply(194, packet(292, yellow2, 0, 0), true, false, yellow1)
	checkBag(1, 2)
	otherBody, e := gamewire.UserInfoBasic565(uint16(other.ID), other.Name, 0, 0, 1)
	check(e)
	if boardID(otherBody) != math.MaxUint32 {
		t.Fatal("role data leak")
	}
	bad := packet(292, yellow2, 0, math.MaxUint32)
	bad[1] = 0
	apply(195, bad, true, false, yellow1)
	apply(196, packet(292, yellow2, 0, yellow1), false, false, yellow1)
	apply(197, packet(289, yellow2, 0, yellow1), true, false, yellow1)
	apply(198, packet(292, yellow2, 0, yellow1), true, true, yellow2)
	apply(198, packet(289, yellow1, 0, yellow2), true, false, yellow2)
	checkBag(2, 1)
	check(s.Close())
	s, err = characters.Open(db)
	check(err)
	initDB()
	body, e := gamewire.UserInfoBasic565(uint16(role.ID), role.Name, 0, 0, 1)
	check(e)
	if boardID(body) != yellow2 {
		t.Fatal("lost saved socket")
	}
	session = emblemSession567{}
	remove := packet(math.MaxUint32, math.MaxUint32, 0, yellow2)
	apply(189, remove, true, true, math.MaxUint32)
	apply(189, remove, true, true, math.MaxUint32)
	apply(190, remove, true, false, math.MaxUint32)
	checkBag(2, 2)
}
