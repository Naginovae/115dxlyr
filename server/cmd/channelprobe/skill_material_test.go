package main

import (
	"bytes"
	"encoding/hex"
	"testing"

	"dnflocal/internal/characters"
	"dnflocal/internal/tutorial"
)

func TestSharedMaterialSkillCN18(t *testing.T) {
	store, role := soloStore(t)
	ctx := t.Context()
	if err := store.EnableSharedMaterialsCN(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CollectStackableCount(ctx, role.ID, "cube", 3037, 5, 9999); err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString("1000000010001a0a080210ef0218dd1720052000010000000000000000000000")
	if err != nil {
		t.Fatal(err)
	}
	req, err := characters.DecodeItemRemoval(raw)
	if err != nil || req.Slot != 367 {
		t.Fatal(req, err)
	}
	scene := &tutorial.Session{Store: store, Role: role.ID, Actor: uint16(role.ID), Active: true, Loaded: true, Normal: true}
	var use skillMaterialUse
	for i := range 2 {
		reply, replayed, err := use.apply(scene, role.ID, 111, req)
		if err != nil || replayed != (i == 1) || len(reply) == 0 || reply[0] != 1 {
			t.Fatal(reply, replayed, err)
		}
	}
	if _, _, err := use.apply(scene, role.ID, 112, req); err == nil {
		t.Fatal("spent the same five cubes again")
	}
	if b, err := store.SharedMaterialsCN(ctx, role.ID); err != nil || b[4] != 0 {
		t.Fatal(b, err)
	}
}

func TestSkillMaterialCN18(t *testing.T) {
	store, role := soloStore(t)
	ctx := t.Context()
	items, err := store.CollectStackableCount(ctx, role.ID, "materials", 3037, 15, 99999, [2]uint16{122, 122})
	if err != nil || len(items) != 1 || items[0].Slot != 122 {
		t.Fatal(items, err)
	}
	scene := &tutorial.Session{Store: store, Role: role.ID, Actor: uint16(role.ID), Active: true, Loaded: true, Normal: true, Raid: true}
	decode := func(s string) []byte {
		t.Helper()
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	raw := decode("0f00000010001a090802107a18dd172005200001000000000000000000000000")
	req, err := characters.DecodeItemRemoval(raw)
	if err != nil || req.Reason != 2 || req.Slot != 122 || req.Template != 3037 || req.Count != 5 {
		t.Fatal(req, err)
	}
	if _, err = characters.DecodeDiscardRequest(raw); err == nil {
		t.Fatal("C18 skill use accepted as discard")
	}
	if _, err = store.Discard(ctx, role.ID, req); err == nil {
		t.Fatal("discarded skill materials")
	}
	for _, change := range [][2]byte{{9, 1}, {9, 0}, {9, 3}, {9, 5}, {16, 0}, {19, 2}, {31, 1}, {13, 16}, {2, 1}, {17, 26}} {
		bad := bytes.Clone(raw)
		bad[change[0]] = change[1]
		if _, err = characters.DecodeItemRemoval(bad); err == nil {
			t.Fatalf("unexpected C18 parse %x", bad)
		}
	}
	var use skillMaterialUse
	assertCount := func(n uint32) {
		t.Helper()
		rows, err := store.Items(ctx, role.ID)
		if err != nil {
			t.Fatal(err)
		}
		var got uint32
		for _, row := range rows {
			if row.Template == 3037 {
				got += row.Quantity
			}
		}
		if got != n {
			t.Fatalf("remaining %d want %d", got, n)
		}
	}
	success := decode("011500000008001206087a1005180218ffffffffffffffffff01000000000000")
	fail := decode("00130004000000080018130000000000")
	apply := func(seq uint16, r characters.DiscardRequest, ok, replay bool) {
		t.Helper()
		reply, dup, err := use.apply(scene, role.ID, seq, r)
		if (err == nil) != ok || dup != replay || !ok && !bytes.Equal(reply, fail) || ok && r.Count == 5 && !bytes.Equal(reply, success) {
			t.Fatalf("C18 seq=%d replay=%v err=%v reply=%x", seq, dup, err, reply)
		}
	}
	scene.Loaded = false
	apply(65531, req, false, false)
	scene.Loaded = true
	for i, j := range []int{11, 13, 16} {
		bad := bytes.Clone(raw)
		bad[j]++
		if j == 16 {
			bad[j] = 16
		}
		r, err := characters.DecodeItemRemoval(bad)
		if err != nil {
			t.Fatal(err)
		}
		apply(65532+uint16(i), r, false, false)
	}
	assertCount(15)
	apply(65535, req, true, false)
	apply(65535, req, true, true)
	assertCount(10)
	apply(0, req, true, false)
	apply(65535, req, false, true)
	assertCount(5)
	apply(1, req, true, false)
	apply(2, req, false, false)
	assertCount(0)
}
