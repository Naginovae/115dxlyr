package tutorial

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func lifeTestSession(t *testing.T) *Session {
	t.Helper()
	ctx := t.Context()
	db, err := characters.Open(filepath.Join(t.TempDir(), "life.db"), characters.Policy{InitialFatigue: 156})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = db.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := db.Create(ctx, "Life", 0, make([]byte, 10))
	if err != nil {
		t.Fatal(err)
	}
	return &Session{Run: "normal-1", Actor: uint16(role.ID), Role: role.ID, Store: db, Normal: true, Loaded: true, Active: true,
		Dungeon: catalog.Dungeon{ID: 100005014}, Room: catalog.Room{ID: 100016614, Source: catalog.Script{Cells: []pvf.Token{{Type: 3, Text: "[monster]"}}}}}
}

func TestCharacterLifeSilentReturnAndCancellation(t *testing.T) {
	for _, action := range []string{"return", "manual", "transfer", "timeout", "raid", "tutorial", "odyssey", "complete"} {
		t.Run(action, func(t *testing.T) {
			s := lifeTestSession(t)
			s.Normal, s.Raid, s.Odyssey = action != "tutorial", action == "raid", action == "odyssey"
			now := time.Now()
			if _, err := s.HandleLife(40, 65535, make([]byte, 16)); err != nil {
				t.Fatal(err)
			}
			end := s.DeathDeadline()
			if s.Raid || !s.Normal || s.Odyssey {
				if !end.IsZero() || s.CanBuyRevival(0) {
					t.Fatal("special mode scheduled a solo action")
				}
				return
			}
			if end.Before(now.Add(30*time.Second)) || end.After(time.Now().Add(30*time.Second)) {
				t.Fatal("missing death deadline")
			}
			if action == "timeout" {
				if _, err := s.HandleLife(40, 0, make([]byte, 16)); err != nil || s.DeathDeadline() != end {
					t.Fatal("repeated death changed timeout")
				}
				if _, leave, err := s.RecoverDeath(end.Add(-time.Millisecond)); leave || err != nil {
					t.Fatal("early return")
				}
				if _, leave, err := s.RecoverDeath(end); !leave || err != nil {
					t.Fatal("missing return")
				}
				return
			}
			if _, err := s.Store.GrantBagItem(t.Context(), s.Role, "one", 1, 1, 999, "[etc]"); err != nil {
				t.Fatal(err)
			}
			s.PurchasedRevival(0, now)
			if _, leave, err := s.RecoverDeath(now.Add(time.Second)); err != nil || leave || !s.PlayerDead() || s.CanBuyRevival(1) {
				t.Fatal("failed to wait for the actual revive command")
			}
			switch action {
			case "return":
				s.Exit()
			case "transfer":
				s.Room.ID++
			case "complete":
				s.Completed = true
			case "manual":
				p, err := s.HandleLife(41, 1, []byte{1, 0, 0, 0, 0, 0, 0, 0})
				if err != nil || s.PlayerDead() || len(p) != 3 || p[1].ID != 41 {
					t.Fatal(p, err)
				}
				body := p[2].Body
				if len(body) != 216 || !bytes.Equal(body[:13], []byte{0, 1, 0, 1, 0, 1, 0, 0, 0, 0, 0, 0, 0}) || body[215] != 0 {
					t.Fatal("zero wallet must retain slot and template 1")
				}
			}
			if p, leave, err := s.RecoverDeath(end.Add(time.Minute)); err != nil || leave || len(p) != 0 || !s.DeathDeadline().IsZero() {
				t.Fatal("stale action", p, err)
			}
			items, err := s.Store.Items(t.Context(), s.Role)
			if err != nil || (action == "manual" && len(items) != 0) || (action != "manual" && (len(items) != 1 || items[0].Quantity != 1)) {
				t.Fatal("unexpected consumption", items, err)
			}
		})
	}
}

func TestCharacterLifeRulesAndCoinShortage(t *testing.T) {
	s := lifeTestSession(t)
	death := []byte{0xcb, 8, 245, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	target := make([]byte, 8)
	binary.LittleEndian.PutUint16(target, s.Actor)
	refuse := func(seq uint16, b []byte) {
		t.Helper()
		p, e := s.HandleLife(41, seq, b)
		if e != nil || len(p) == 0 || p[0].ID != 41 || !bytes.Equal(p[0].Body, []byte{0, 22, 0, 0, 0, 0, 0, 0}) {
			t.Fatalf("refusal %v %v", p, e)
		}
	}
	refuse(10, target)
	for _, invalid := range [][]byte{death[:12], bytes.Repeat([]byte{1}, 16)} {
		if _, e := s.HandleLife(40, 11, invalid); e == nil || s.PlayerDead() {
			t.Fatal("accepted invalid death")
		}
	}
	for _, mutate := range []func(*Session){
		func(d *Session) { d.Active = false }, func(d *Session) { d.Loaded = false }, func(d *Session) { d.Role++ },
		func(d *Session) { d.Completed = true }, func(d *Session) { d.ResultPackets = []Packet{{ID: 34}} },
	} {
		d := *s
		mutate(&d)
		if _, e := d.HandleLife(40, 12, death); e == nil || d.PlayerDead() {
			t.Fatal("accepted death outside active room")
		}
	}
	if _, e := s.HandleLife(40, 13, death); e != nil {
		t.Fatal(e)
	}
	refuse(14, target[:2])
	refuse(15, make([]byte, 8))
	p, e := s.HandleLife(41, 16, target)
	if e != nil || !s.PlayerDead() || len(p) != 2 || p[0].ID != 41 || p[1].ID != 12 {
		t.Fatalf("shortage %v %v", p, e)
	}
	if _, e = s.Store.GrantBagItem(t.Context(), s.Role, "one", 1, 1, 999, "[etc]"); e != nil {
		t.Fatal(e)
	}
	s.Room.Source.Cells[0].Text = "[disable rebirth]"
	refuse(17, target)
	s.Room.Source.Cells = nil
	refuse(18, target)
	s.Room.Source.Cells = []pvf.Token{{Type: 3, Text: "[monster]"}}
	s.Room.ID++
	refuse(19, target)
	s.Room.ID--
	if !s.PlayerDead() {
		t.Fatal("denial changed life")
	}
	p, e = s.HandleLife(41, 20, target)
	if e != nil || len(p) != 3 || p[2].ID != 14 || s.PlayerDead() {
		t.Fatalf("coin not used after refill %v %v", p, e)
	}
	if q, e := s.Store.Items(t.Context(), s.Role); e != nil || len(q) != 0 {
		t.Fatalf("last coin retained %v %v", q, e)
	}
	if p, e = s.HandleLife(40, 13, death); e != nil || len(p) != 0 || s.PlayerDead() {
		t.Fatal("stale death after revival")
	}
	if _, e = s.HandleLife(40, 21, death); e != nil || !s.PlayerDead() {
		t.Fatal("repeat death at same spot")
	}
	refuse(20, target)
	refuse(22, target)
	if !s.PlayerDead() || s.life.generation != 2 {
		t.Fatal("late revival or coin shortage skipped second death")
	}
}

func TestCharacterLifeSequenceAndScriptedRevival(t *testing.T) {
	for _, odyssey := range []bool{false, true} {
		s := lifeTestSession(t)
		s.Odyssey = odyssey
		if !odyssey {
			s.Dungeon.Source.Cells = []pvf.Token{{Type: 3, Text: "[auto revival dungeon]"}}
			s.Room.Source.Cells[0].Text = "[disable rebirth]"
		}
		pos := make([]byte, 16)
		pos[0], pos[1], pos[2] = 0xcb, 8, 245
		p, e := s.HandleLife(40, 65534, pos)
		if e != nil || len(p) != 1 || p[0].Kind != 0 || p[0].ID != 32 || !bytes.Equal(p[0].Body, []byte{1, 0, 0, 0, 0xcb, 8, 245, 0}) {
			t.Fatal(p, e)
		}
		pos[0] = 0
		p, e = s.HandleLife(40, 65535, pos)
		if e != nil || len(p) != 1 || p[0].Body[4] != 0xcb || s.life.generation != 1 {
			t.Fatal("moved death or created new generation")
		}
		req := []byte{1, 0, 0, 0, 0, 0, 0, 0}
		p, e = s.HandleLife(41, 0, req)
		if e != nil || len(p) != 2 || p[0].ID != 32 || !bytes.Equal(p[0].Body, []byte{1, 0, 1, 0, 0xcb, 8, 245, 0}) || p[1].ID != 41 || !bytes.Equal(p[1].Body, []byte{1, 1, 0, 0, 0, 0, 0, 0}) || s.PlayerDead() {
			t.Fatal(p, e)
		}
		s.Exit()
		if _, err := s.HandleLife(41, 1, req); err == nil {
			t.Fatal("revival after return")
		}
	}
}
