package main

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
	"time"
)

func TestSocialHumansOnly(t *testing.T) {
	h := newSocialHub()
	add := func(id int64, name, account string) *socialClient {
		r := characters.Role{ID: id, Name: name, Level: 115, Fatigue: 188}
		c := h.attach(characters.SocialIdentity{Role: r, Account: account}, 1, 2033)
		if c != nil {
			h.update(c, r, 1, 1, true)
		}
		return c
	}
	a, b, c := add(1, "Alice", "local-stage1"), add(2, "Bob", "local-stage1"), add(3, "Carol", "local-stage1")
	if a == nil || b == nil || c == nil || add(4, "Other", "other-account") != nil || add(1, "Duplicate", "local-stage1") != nil {
		t.Fatal("identity")
	}
	if !h.whisper(a, "Bob", []byte("hello")) {
		t.Fatal("whisper")
	}
	q, _ := h.drain(a)
	z, _ := h.drain(b)
	other, _ := h.drain(c)
	if len(q) != 1 || len(z) != 1 || len(other) != 0 {
		t.Fatal("incorrect recipient")
	}
	if h.whisper(a, "Unknown", []byte("private")) {
		t.Fatal("unknown fallback")
	}
	if !h.whisper(a, "Alice", []byte("reply")) {
		t.Fatal("known fallback")
	}
	h.drain(a)
	h.drain(b)
	req := make([]byte, 16)
	binary.LittleEndian.PutUint16(req, 2)
	now := time.Now()
	if !h.invite(a, 2, req, now) || h.answer(c, 1, true, now) || !h.answer(b, 1, true, now) {
		t.Fatal("party invite binding")
	}
	if ids, leader := h.members(a); len(ids) != 2 || !leader {
		t.Fatal(ids, leader)
	}
	if h.moderate(b, 0, true) || !h.moderate(a, 1, false) || h.moderate(a, 1, true) {
		t.Fatal("leader permissions")
	}
	if ids, leader := h.members(b); len(ids) != 2 || !leader {
		t.Fatal(ids, leader)
	}
	if !h.moderate(b, 0, true) {
		t.Fatal("kick")
	}
	if ids, _ := h.members(a); len(ids) != 0 {
		t.Fatal(ids)
	}
	if !h.leave(b) {
		t.Fatal("leave")
	}
	if !h.invite(a, 2, req, now) || h.answer(b, 1, true, now.Add(31*time.Second)) {
		t.Fatal("expiration")
	}
	h.detach(b)
	if h.whisper(a, "Alice", []byte("private")) {
		t.Fatal("disconnected fallback")
	}
}
