package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

func TestCohortAdmissionUsesActualFrozenRoster(t *testing.T) {
	h := newSocialHub()
	add := func(id int64) *socialClient {
		r := characters.Role{ID: id, Name: fmt.Sprintf("Member%d", id), Level: 115, Fatigue: 188}
		c := h.attach(characters.SocialIdentity{Role: r, Account: "local-stage1"}, 1, 2033)
		h.update(c, r, 1, 1, true)
		return c
	}
	a, b := add(1), add(2)
	req := make([]byte, 16)
	binary.LittleEndian.PutUint16(req, 2)
	now := time.Now()
	if !h.invite(a, 2, req, now) || !h.answer(b, 1, true, now) {
		t.Fatal("party")
	}
	h.drain(a)
	h.drain(b)
	d := catalog.Dungeon{ID: 3541, Difficulty: 2, MinimumLevel: 30, NoExperience: true, NoFatigue: true, Rooms: []catalog.Room{{ID: 25294, Monsters: []catalog.Monster{{Template: 64762, Level: 50, Rank: 3}}}}}
	sel := make([]byte, 32)
	binary.LittleEndian.PutUint32(sel, d.ID)
	sel[4], sel[9], sel[10] = 2, 255, 255
	verify := func(ids []int64) error {
		if len(ids) != 2 || ids[0] != 1 || ids[1] != 2 {
			return fmt.Errorf("wrong peer binding")
		}
		return nil
	}
	p, e := h.prepareCohort(a, d, sel, "run-1", 1, verify)
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	charge := func(ids []int64) error { n++; return verify(ids) }
	if h.commitCohort(p, false, charge) == nil || n != 0 {
		t.Fatal("unvalidated dispatch charged")
	}
	if h.commitCohort(p, true, func([]int64) error { return fmt.Errorf("not enough tickets") }) == nil || p.run.Snapshot().Started {
		t.Fatal("failed charge started battle")
	}
	if e = h.commitCohort(p, true, charge); e != nil {
		t.Fatal(e)
	}
	if e = h.commitCohort(p, true, charge); e != nil || n != 1 {
		t.Fatal("duplicate admission")
	}
	qa, _ := h.drain(a)
	qb, _ := h.drain(b)
	if len(qa) != 3 || len(qb) != 2 || !bytes.Equal(qa[1].Body, qb[0].Body) || !bytes.Equal(qa[2].Body, qb[1].Body) {
		t.Fatal("not same shared map")
	}
	if h.leave(a) || h.moderate(a, 1, true) {
		t.Fatal("active roster modified")
	}
	h.detach(b)
	if !p.run.Snapshot().Aborted {
		t.Fatal("disconnect does not abort cohort")
	}
}

func TestCohortMarriageRealAtomicTicketStore(t *testing.T) {
	ctx := t.Context()
	s, e := characters.Open(filepath.Join(t.TempDir(), "party.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.OpenMarriage(ctx); e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(ctx, "MarriedA", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	q, e := s.Create(ctx, "MarriedB", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	rules := &catalog.MarriageRules{MinimumLevel: 1}
	now := time.Now()
	if e = s.ChangeMarriage(ctx, r.ID, q.ID, 1, rules, now, "engage", []byte{1}); e != nil {
		t.Fatal(e)
	}
	if e = s.ChangeMarriage(ctx, r.ID, q.ID, 2, rules, now, "marry", []byte{2}); e != nil {
		t.Fatal(e)
	}
	h := newSocialHub()
	add := func(role characters.Role) *socialClient {
		role.Level = 115
		c := h.attach(characters.SocialIdentity{Role: role, Account: "local-stage1"}, 1, 2033)
		h.update(c, role, 1, 1, true)
		return c
	}
	a, b := add(r), add(q)
	req := make([]byte, 16)
	binary.LittleEndian.PutUint16(req, uint16(q.ID))
	if !h.invite(a, q.ID, req, now) || !h.answer(b, r.ID, true, now) {
		t.Fatal("party")
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[material]", Stackable: true, StackLimit: 999}, id == characters.MarriageTicket
	}
	if e = s.MarriageDailyTickets(ctx, r.ID, "20260101", lookup); e != nil {
		t.Fatal(e)
	}
	count := func(role int64) uint32 {
		rows, e := s.Items(ctx, role)
		if e != nil {
			t.Fatal(e)
		}
		var n uint32
		for _, v := range rows {
			if v.Template == characters.MarriageTicket {
				n += v.Quantity
			}
		}
		return n
	}
	d := catalog.Dungeon{ID: 3541, Difficulty: 2, MinimumLevel: 30, NoExperience: true, NoFatigue: true, Rooms: []catalog.Room{{ID: 25294, Monsters: []catalog.Monster{{Template: 64762, Level: 50, Rank: 3}}}}}
	sel := make([]byte, 32)
	binary.LittleEndian.PutUint32(sel, d.ID)
	sel[4], sel[9], sel[10] = 2, 255, 255
	p, e := h.prepareCouple(ctx, s, a, d, sel, "married-entry-1", 1)
	if e != nil {
		t.Fatal(e)
	}
	if h.commitCouple(ctx, s, p, true) == nil || count(r.ID) != 3 || count(q.ID) != 0 {
		t.Fatal("charge not rolled back when spouse cannot pay")
	}
	if e = s.MarriageDailyTickets(ctx, q.ID, "20260101", lookup); e != nil {
		t.Fatal(e)
	}
	if e = h.commitCouple(ctx, s, p, true); e != nil {
		t.Fatal(e)
	}
	if e = h.commitCouple(ctx, s, p, true); e != nil || count(r.ID) != 0 || count(q.ID) != 0 {
		t.Fatal("not exact once debit", e)
	}
}
