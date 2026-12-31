package main

import (
	"bytes"
	"encoding/binary"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestAscensionClaim567Envelope(t *testing.T) {
	s := activitySession{role: 3, v567: true}
	valid := make([]byte, 16)
	binary.LittleEndian.PutUint32(valid, 2799)
	binary.LittleEndian.PutUint32(valid[4:], 3)
	if !s.isAscensionClaim567(valid) {
		t.Fatal("rejected C680 group 3 mission 0")
	}
	for _, size := range []int{0, 4, 8, 12, 15, 17, 24, 32} {
		if s.isAscensionClaim567(append(bytes.Clone(valid), make([]byte, 16)...)[:size]) {
			t.Fatalf("accepted %d-byte envelope", size)
		}
	}
	for i := range valid {
		wrong := bytes.Clone(valid)
		wrong[i] ^= 1
		if s.isAscensionClaim567(wrong) {
			t.Fatalf("accepted mutation at %d", i)
		}
	}
	for _, inactive := range []activitySession{{role: 3}, {v567: true}} {
		if inactive.isAscensionClaim567(valid) {
			t.Fatal("accepted claim without active 567 role")
		}
	}
}

func TestAscension567Panel(t *testing.T) {
	ctx := t.Context()
	store, err := characters.Open(":memory:")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(err)
	defer store.Close()
	r, err := store.Create(ctx, "Panel", 0, make([]byte, 12))
	check(err)
	const source = "ascension-panel"
	var sent []byte
	s := activitySession{v567: true, role: r.ID, store: store, send: func(kind byte, op uint16, body []byte) error {
		if kind != 0 || op != 3036 || len(body) != 92 || sent != nil {
			t.Fatalf("unexpected panel notification %d/%d (%d bytes)", kind, op, len(body))
		}
		sent = body
		return nil
	}}
	start := time.Date(2026, 12, 23, 22, 0, 0, 0, time.UTC)
	want := func(at time.Time, day uint32, mission []byte) {
		t.Helper()
		sent = nil
		check(s.syncAscension567(source, at))
		var expected []byte
		if day > 0 {
			expected = make([]byte, 92)
			copy(expected[28:], mission)
			binary.LittleEndian.PutUint32(expected[84:], day)
			binary.LittleEndian.PutUint32(expected[88:], uint32(start.Unix()))
		}
		if !bytes.Equal(sent, expected) {
			t.Fatalf("panel at %v: %x, want %x", at, sent, expected)
		}
	}
	s.v567 = false
	want(start, 0, nil)
	s.v567 = true
	want(start.Add(-time.Second), 0, nil)
	want(start, 1, nil)
	want(start.Add(24*time.Hour-time.Second), 1, nil)
	want(start.Add(24*time.Hour), 2, nil)
	want(time.Date(2026, 12, 30, 16, 45, 0, 0, cnTime567), 7, nil)
	want(start.Add(14*24*time.Hour-time.Second), 14, nil)
	want(start.Add(14*24*time.Hour), 0, nil)
	check(store.OpenGameplay(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.AcceptQuest(ctx, r.ID, 26609, source, 1))
	check(store.ProgressQuest(ctx, r.ID, 26609, source))
	want(start, 1, nil)
	_, err = store.FinishQuest(ctx, r.ID, 26609, source, catalog.QuestReward{}, func(uint64) byte { return 115 })
	check(err)
	want(start, 1, []byte{1, 0, 1})
	delivered, err := store.ClaimAscension567(ctx, r.ID, source)
	check(err)
	if !delivered {
		t.Fatal("panel read consumed the reward")
	}
	want(start, 1, []byte{0, 1, 1})
}
