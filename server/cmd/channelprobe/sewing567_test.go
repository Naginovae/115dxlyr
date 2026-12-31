package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestSewing567ObservedC208AndBatch(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires 56.7 season scripts")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(err)
	defer a.Close()
	a.SetPermanentItems(true)
	tix, err := catalog.ImportUpgradeTicketCatalog(a)
	check(err)
	m, err := loadSeasonShop567(filepath.Join(dir, "season-shop-56715.db"), &catalog.CeraShop{}, &catalog.Gameplay{}, tix, catalog.Starter{Professions: []catalog.Profession{{ID: 0, Job: "[swordman]"}}})
	check(err)
	ctx := t.Context()
	s, err := characters.Open(":memory:")
	check(err)
	defer s.Close()
	check(s.OpenGameplay(ctx))
	role, err := s.Create(ctx, "Sewing", 0, make([]byte, 12))
	check(err)
	role.Level = 115
	give := func(id, count uint32, kind string) uint16 {
		t.Helper()
		it, e := s.GrantBagItem(ctx, role.ID, fmt.Sprint(id), id, count, 0, kind)
		check(e)
		return it.Slot
	}
	ticket := give(2660296, 1, "[waste]")
	_, _, err = s.UpgradeInventory(ctx, role.ID, ticket)
	check(err)
	for i := uint32(0); i < 36; i++ {
		give(9000+i, 1, "[waste]")
	}
	for i := uint32(0); i < 8; i++ {
		give(8000+i, 1, "[material]")
	}
	if give(490720605, 6, "[grouped random box]") != 101 || give(490720606, 12, "[material]") != 129 {
		t.Fatal("unexpected source slots")
	}
	// 15:53:04, 15:53:09, 15:53:10 and 15:54:27, CN 56.7.15.
	req := make([]byte, 16)
	req[1], req[3] = 101, 129
	le := binary.LittleEndian
	send := func(cmd, seq uint16, p []byte, allowed bool, ok bool) []entryPacket {
		t.Helper()
		var rows []entryPacket
		handled, e := m.handleSewing567(s, role, "session", cmd, p, seq, allowed, func(kind byte, id uint16, b []byte) error {
			rows = append(rows, entryPacket{"sewing", kind, id, b})
			return nil
		})
		check(e)
		if !handled || len(rows) < 2 || rows[0].ID != cmd || rows[0].Kind != 1 || (rows[0].Body[0] == 1) != ok || rows[1].Kind != 0 {
			t.Fatalf("cmd %d handled=%v packets=%v", cmd, handled, rows)
		}
		if !ok && (len(rows[0].Body) != 16 || rows[1].ID != 12) || ok && rows[1].ID != 14 {
			t.Fatal("unexpected response", cmd, rows)
		}
		return rows
	}
	send(208, 222, req, false, false)
	wrong := bytes.Clone(req)
	wrong[3] = 128
	send(208, 222, wrong, true, false)
	for i, seq := range []uint16{222, 223, 224, 242} {
		// Force one each of SS, S, A and B, preserving the real per-row
		// weights and rewards. The batch below forces group D.
		for j := range m.rates {
			m.rates[j].Weight = 0
		}
		m.rates[i].Weight = 1
		rows := send(208, seq, req, true, true)
		ack := rows[0].Body
		if len(ack) != 224 || !bytes.Equal(ack[:9], []byte{1, 0, 0, 101, 0, 129, 0, 1, 0}) {
			t.Fatalf("C208 header %x", ack[:9])
		}
		id := le.Uint32(ack[11:])
		live := rows[1].Body
		if le.Uint16(live[3:]) != 101 || le.Uint32(live[9:]) != 5-uint32(i) ||
			le.Uint16(live[215:]) != 129 || le.Uint32(live[221:]) != 10-2*uint32(i) {
			t.Fatal("wrong stack update", i)
		}
		if i < 3 {
			if !m.hasSelection(id) || le.Uint32(ack[15:]) != 1 || len(rows) != 2 {
				t.Fatal("missing selector", id)
			}
		} else if len(rows) != 3 || rows[2].ID != 13 || rows[2].Body[0] != 1 || le.Uint32(rows[2].Body[7:]) != id {
			t.Fatal("missing avatar", id)
		}
		replay := send(208, seq, req, true, true)
		if !bytes.Equal(ack, replay[0].Body) || !bytes.Equal(live, replay[1].Body) {
			t.Fatal("retry rolled again")
		}
	}
	m.rates[3].Weight = 0
	m.rates[4].Weight = 1
	batch := danjinBatchRequest(101, 129, 2)
	le.PutUint32(batch[3:], 490720605)
	send(1122, 243, batch, true, false)
	le.PutUint32(batch[9:], 490720606)
	rows := send(1122, 243, batch, true, true)
	ack := rows[0].Body
	if len(ack) != 448 || !bytes.Equal(ack[:11], []byte{1, 0, 0, 2, 0, 101, 0, 129, 0, 2, 0}) || len(rows) != 3 || le.Uint16(rows[2].Body[3:]) != 3 {
		t.Fatal("invalid C1122 batch")
	}
	items, e := s.Items(ctx, role.ID)
	check(e)
	for _, it := range items {
		if it.Template == 490720605 || it.Template == 490720606 {
			t.Fatal("did not consume sources")
		}
	}
	if !bytes.Equal(ack, send(1122, 243, batch, true, true)[0].Body) {
		t.Fatal("repeat after source depletion")
	}
	for _, p := range [][]byte{req, danjinBatchRequest(65, 121, 1)} {
		op := uint16(208)
		if p[3] != 129 {
			op = 1122
		}
		handled, e := m.handleSewing567(s, role, "session", op, p, 244, true, nil)
		if e != nil || handled {
			t.Fatal("stole unrelated recipe", e)
		}
	}
	// A stackable batch can merge both draws into the same slot. Exercise
	// the inventory refresh when that slot is the one the machines occupied.
	for j := range m.rates {
		m.rates[j].Weight = 0
	}
	m.rates[0].Weight = 1
	m.pools[0] = m.pools[0][:1]
	first, e := s.GrantBagItem(ctx, role.ID, "again-machine", 490720605, 2, 0, "[grouped random box]")
	check(e)
	thread, e := s.GrantBagItem(ctx, role.ID, "again-thread", 490720606, 4, 0, "[material]")
	check(e)
	le.PutUint16(batch[1:], first.Slot)
	le.PutUint16(batch[7:], thread.Slot)
	rows = send(1122, 245, batch, true, true)
	ack = rows[0].Body
	if len(ack) != 240 || le.Uint16(ack[9:]) != 1 || le.Uint32(ack[13:]) != m.pools[0][0].Template || le.Uint32(ack[17:]) != 2 {
		t.Fatalf("wrong batch delta %x", ack[:21])
	}
}
