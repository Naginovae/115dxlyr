package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func TestLocalRaidTicketsReadOnly(t *testing.T) {
	ctx := t.Context()
	store, err := characters.Open(filepath.Join(t.TempDir(), "tickets.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := store.Create(ctx, "Tickets", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	town := &world.Session{Store: store, Role: role, Transient: true}
	if _, err := store.GrantBagItem(ctx, role.ID, "test-ticket", 10362429, 7, 999, "[etc]"); err != nil {
		t.Fatal(err)
	}
	m := raidSession{
		rule:   catalog.RaidRecruitment{Raid: 6, Normal: []catalog.RaidTicket{{Item: 10362429, Count: 7}}, Hard: []catalog.RaidTicket{{Item: 10362429, Count: 8}}, Single: []catalog.RaidTicket{{Item: 1234, Count: 1}}},
		roster: gamewire.RaidRoster{Key: 1, Actor: uint16(role.ID), Request: gamewire.RaidCreateRequest{Raid: 6}},
	}
	for _, tc := range []struct {
		solo, hard byte
		canPay     bool
		count      uint64
	}{{0, 0, true, 7}, {0, 1, false, 7}, {1, 0, false, 0}, {0, 0, true, 7}} {
		m.roster.Request.Options[0], m.roster.Request.Options[1] = tc.solo, tc.hard
		b, err := m.ticketStatus(town)
		if err != nil || !bytes.Equal(b, gamewire.RaidTicketStatus(m.roster.Actor, tc.canPay, tc.count)) {
			t.Fatalf("ticket status %+v: %x %v", tc, b, err)
		}
	}
}

func TestLocalRaidRecruitment(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to the CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	wc, err := catalog.LoadWorld(filepath.Join(filepath.Dir(path), "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	table, err := world.LoadChannelTownTable(a, &wc)
	if err != nil {
		t.Fatal(err)
	}
	role := characters.Role{ID: 2, Name: "214", Profession: 11, Growth: 1, Awakening: 3, Level: 115, Fame: 120760, Fatigue: 156}
	// First four rows reproduce 214's C36 and all twelve C656 attempts.
	// The remaining channels use the same normal lobby request layout.
	for _, tc := range []struct {
		typ, channelNo, town uint32
		raid, limit          byte
		repeats              int
		portal               string
	}{
		{112, 73, 228, 14, 3, 4, "e4000000010000007801510005e4000000000000000000000000000000000000"},
		{111, 71, 225, 13, 1, 3, "e1000000010000008e03eb0005e1000000000000000000000000000000000000"},
		{98, 70, 205, 12, 3, 3, "cd000000010000007a03a70005cd000000000000000000000000000000000000"},
		{93, 21, 186, 11, 3, 2, "ba000000010000006903bf0005ba000000000000000000000000000000000000"},
		{45, 4, 57, 2, 8, 1, ""}, {50, 5, 59, 3, 3, 1, ""},
		{67, 8, 83, 6, 8, 1, ""}, {68, 9, 83, 6, 8, 1, ""},
		{76, 11, 98, 7, 3, 1, ""}, {78, 12, 98, 7, 3, 1, ""},
		{82, 20, 152, 8, 3, 1, ""},
	} {
		t.Run(fmt.Sprintf("channel_%d", tc.typ), func(t *testing.T) {
			raw := func(s string) []byte {
				t.Helper()
				b, err := hex.DecodeString(s)
				if err != nil {
					t.Fatal(err)
				}
				return b
			}
			c := channel.Config{Type: tc.typ, ChannelID: tc.channelNo, ServerID: 2}
			route, ok := raidRoute(tc.typ)
			if !ok || route.raid != tc.raid || route.town != tc.town {
				t.Fatal("wrong route")
			}
			rule, err := route.recruitment(a)
			if err != nil {
				t.Fatal(err)
			}
			session := raidSession{rule: rule}
			room := table.Rooms[tc.typ]
			town := &world.Session{Transient: true, Catalog: &wc, Role: role, Position: characters.Position{Town: tc.town, Area: 0, X: room.X, Y: room.Y}}
			raids := localRaidChannels{types: []uint32{tc.typ}, table: table, wc: &wc}
			report := gamewire.AreaChange{Town: tc.town, PreviousTown: tc.town, X: room.X, Y: room.Y}
			if !raids.arrivalReport(tc.typ, town.Position, report) {
				t.Fatal("arrival confirmation")
			}
			report.X++
			if raids.arrivalReport(tc.typ, town.Position, report) {
				t.Fatal("accepted a move as a confirmation")
			}
			if tc.portal != "" {
				if _, err := town.Handle(36, raw(tc.portal)); err != nil || town.Position.Area != 1 {
					t.Fatalf("recruiting room: %v", err)
				}
			} else {
				town.Position.Area = 1
			}
			now := time.Now()
			call := func(id uint16, p []byte) ([]gamewire.RaidPacket, error) {
				t.Helper()
				if !session.handles(id) {
					t.Fatalf("command not routed %d", id)
				}
				return session.handle(now, c, catalog.Dungeon{}, role, town, id, p)
			}
			send := func(id uint16, p []byte) []gamewire.RaidPacket {
				t.Helper()
				reply, err := call(id, p)
				if err != nil || len(reply) == 0 {
					t.Fatalf("C%d: %v", id, err)
				}
				return reply
			}
			body := raw("0e03000000323134000000070000000000000000000000000000000000000000")
			body[0] = tc.raid
			if tc.raid == 11 {
				body = raw("0b03000000323134000100070100000000000000000000000000000000000000")
			}
			foreign := bytes.Clone(body)
			foreign[0] = 15
			if _, err := call(656, foreign); err == nil || session.roster.Key != 0 {
				t.Fatal("wrong raid id accepted")
			}
			key := gamewire.RaidKey(2, 2, byte(tc.channelNo))
			for i := 0; i < tc.repeats; i++ {
				p := send(656, body)
				if len(p) != 2 || p[0].Kind != 0 || p[0].ID != 578 || len(p[0].Body) != 237 || p[0].Body[19] != tc.raid ||
					p[0].Body[89] != 1 || p[0].Body[182] != 1 || p[1].Kind != 1 || p[1].ID != 656 ||
					!bytes.Equal(p[1].Body, gamewire.RaidCreateResponse(key)) || session.roster.Key != key || session.partyLimit(session.roster.Request) != tc.limit {
					t.Fatalf("C656 #%d: %+v", i, p)
				}
			}
			inspect := make([]byte, 16)
			inspect[0] = 1
			binary.LittleEndian.PutUint32(inspect[1:], key)
			if send(1353, inspect)[0].Body[44] != 1 || send(825, make([]byte, 24))[0].Body[23] != tc.raid {
				t.Fatal("missing own roster")
			}
			for _, mode := range []byte{0, 1} {
				q := make([]byte, 8)
				q[0] = mode
				if p := send(650, q)[0]; p.ID != 585 || !bytes.Equal(p.Body, gamewire.RaidEntryCost(2)) {
					t.Fatalf("cost %+v", p)
				}
			}
			formation := make([]byte, 16)
			formation[4], formation[8] = 2, tc.limit
			if p := send(661, formation); len(p) != 2 || p[0].Body[4] != 3 || session.roster.Party != tc.limit {
				t.Fatal("formation")
			}
			formation[8]++
			if _, err := call(661, formation); err == nil || session.roster.Party != tc.limit {
				t.Fatal("invalid formation changed roster")
			}
			if tc.raid == 3 || tc.raid == 13 {
				formation[0], formation[8] = 2, tc.limit*10+4
				send(661, formation)
				if session.roster.PartySlot != formation[8] {
					t.Fatal("slot not saved")
				}
			}
			town.Position.Area = 2
			p, err := session.syncLobby(c, role.ID, town)
			if err != nil || len(p) != 1 || p[0].Body[89] != 2 || p[0].Body[182] != 2 || session.roster.Party != tc.limit {
				t.Fatal("waiting area sync", err)
			}
			other := c
			other.ChannelID++
			if _, err := session.handle(now, other, catalog.Dungeon{}, role, town, 656, body); err == nil {
				t.Fatal("cross-channel roster reuse")
			}
			start := uint16(2089)
			if tc.raid == 2 {
				start = 658
			}
			var denied *characters.DungeonEntryDenied
			if _, err := call(start, raw("00000100000000000000000000000000")); !errors.As(err, &denied) || session.roster.Key != key || session.roster.State != 0 || !session.readyAt.IsZero() {
				t.Fatal("unexpected battle or lost team", err)
			}
			if p := send(657, raw("0200000000000000")); len(p) != 3 || p[0].ID != 9 || p[1].ID != 578 || p[2].ID != 657 || session.roster.Key != 0 {
				t.Fatal("disband")
			}
			if send(825, make([]byte, 24))[0].Body[0] != 0 {
				t.Fatal("stale directory")
			}
			send(656, body)
		})
	}
}
