package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func TestDestiny3Loot567FiveStages(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 39, 51, 0, time.UTC)
	r := destiny3Trial567(t, now)
	le := binary.LittleEndian
	death, request := make([]byte, 88), make([]byte, 24)
	le.PutUint16(death[4:], r.scene.Actor)
	var expected [24]uint32
	for stage := range r.boards {
		clearDestiny3Board(t, r, now, stage)
		le.PutUint16(death, uint16(4096+stage))
		packets, err := r.retireMonster(death)
		if err != nil || len(packets) != 2 || len(packets[1].Body) != 233 {
			t.Fatalf("missing stage %d drop: %v", stage+1, err)
		}
		body := packets[1].Body
		expected[stage] = r.relics[stage].item
		if le.Uint32(body[10:]) != expected[stage] || le.Uint16(body[8:]) != uint16(stage+1) ||
			le.Uint16(body) != uint16(4096+stage) || le.Uint32(body[4:]) != uint32(8192+stage) {
			t.Fatalf("unexpected stage %d object %x", stage+1, body)
		}
		if _, ok := r.pickupRelic(request); ok {
			t.Fatal("previous stage object still active")
		}
		le.PutUint32(request, le.Uint32(body[4:]))
		// Leave the first and third items on the ground.
		if stage != 0 && stage != 2 {
			if _, ok := r.pickupRelic(request); !ok {
				t.Fatalf("stage %d pickup failed", stage+1)
			}
		}
	}
	p, err := r.scene.Store.Destiny3Profile(t.Context(), r.scene.Role, now, r.rules.rewards, r.rules.source, nil)
	if err != nil || p.Owned != expected {
		t.Fatalf("missing saved relics %v vs %v: %v", p.Owned, expected, err)
	}
}

func TestDestiny3Loot567FirstBoss(t *testing.T) {
	now := time.Date(2026, 12, 30, 10, 39, 51, 0, time.UTC)
	r := destiny3Trial567(t, now)
	le := binary.LittleEndian
	decode := func(raw string) []byte {
		t.Helper()
		b, err := hex.DecodeString(raw)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	// CN 56.7.15, Dec 30 18:37:55–18:39:51, board 0/0. Only replace
	// the C39 killer ID with the actor belonging to this in-memory save.
	death := decode("001000000300000000000000000000000000b4000a00000000008808000000ea02f60000000001562e01730000006ef209000000000040062803000000000000000000000000000000000000ffffffff0000d1b2556d0000")
	le.PutUint16(death[4:], r.scene.Actor)
	noDrop := func(b []byte) {
		t.Helper()
		packets, _ := r.retireMonster(b)
		for _, p := range packets {
			if p.Kind == 0 && (p.ID == 40 || p.ID == 38 && (len(p.Body) < 4 || le.Uint16(p.Body[2:]) != 0)) {
				t.Fatalf("unexpected ground drop from C39 %x: %+v", b, p)
			}
		}
	}
	noPickup := func(b []byte) {
		t.Helper()
		if _, ok := r.pickupRelic(b); ok {
			t.Fatalf("accepted stale or invalid C43 %x", b)
		}
	}
	checkOwned := func(want uint32) {
		t.Helper()
		p, err := r.scene.Store.Destiny3Profile(t.Context(), r.scene.Role, now, r.rules.rewards, r.rules.source, nil)
		if err != nil || p.Owned != ([24]uint32{want}) {
			t.Fatalf("event inventory %v, want %d once: %v", p.Owned, want, err)
		}
	}
	for _, raw := range []string{
		"f8000000000000000000000000000000", // start
		"4000036c00000000384f000000000000",
		"400005d80000000059a2000000000000",
		"400007440100000056f2000000000000",
		"400009b0010000004249010000000000",
	} {
		if err := r.node(decode(raw), now); err != nil {
			t.Fatalf("C1945 %s: %v", raw, err)
		}
	}
	noDrop(death)
	pickup := decode("002000000006320deb008b564b0dd500ff329f0700000000")
	noPickup(pickup)
	checkOwned(0)
	boss := decode("40000ace010000008d7c010000000000")
	var updates [][]byte
	send := func(kind byte, op uint16, body []byte) error {
		if kind != 0 || op != 2047 || len(body) != 278 {
			t.Fatalf("unexpected boss update %d/%d length %d", kind, op, len(body))
		}
		updates = append(updates, bytes.Clone(body))
		return nil
	}
	log := func(m map[string]any) {
		if m["error"] != nil {
			t.Fatal(m)
		}
	}
	if sent, err := r.handleNode(boss, now, send, log); err != nil || !sent {
		t.Fatalf("settlement not sent: %v", err)
	}
	item := r.relics[0].item
	if item == 0 || r.rules.rewards.Relics[item] == 0 {
		t.Fatalf("no known relic reserved for boss: %d", item)
	}
	// The unlock survives leaving before either the C39 or the pickup.
	checkOwned(item)
	if len(updates) != 1 || le.Uint32(updates[0][174:]) != item || r.earned == 0 || le.Uint32(updates[0][1:]) != r.earned {
		t.Fatalf("relic or points missing before death/pickup reports: %x", updates)
	}
	noDrop(death[:16])
	other := bytes.Clone(death)
	le.PutUint16(other[4:], r.scene.Actor+1)
	noDrop(other)
	packets, err := r.retireMonster(death)
	if err != nil || len(packets) != 2 || packets[0].Kind != 1 || packets[0].ID != 39 ||
		!bytes.Equal(packets[0].Body, []byte{1}) || packets[1].Kind != 0 || packets[1].ID != 38 {
		t.Fatalf("C39 response: %+v %v", packets, err)
	}
	drop := packets[1].Body
	object := r.relics[0].object
	if object == 0 || len(drop) != 233 || le.Uint16(drop) != 4096 || le.Uint16(drop[2:]) != 1 ||
		le.Uint32(drop[4:]) != object || le.Uint16(drop[8:]) == 0 || le.Uint32(drop[10:]) != item ||
		le.Uint32(drop[14:]) != 1 || le.Uint16(drop[226:]) != r.scene.Actor {
		t.Fatalf("wrong N38 entity, item, quantity or owner: %x", drop)
	}
	if sent, err := r.handleNode(boss, now, send, log); err != nil || !sent || len(updates) != 1 {
		t.Fatalf("replayed terminal C1945: %v, %d updates", err, len(updates))
	}
	noDrop(death)
	le.PutUint32(pickup, object+1)
	noPickup(pickup)
	le.PutUint32(pickup, object)
	noPickup(pickup[:4])
	got, ok := r.pickupRelic(pickup)
	if !ok || len(got) != 2 || got[0].Kind != 1 || got[0].ID != 43 || len(got[0].Body) == 0 ||
		got[0].Body[0] != 1 || got[1].Kind != 0 || got[1].ID != 39 {
		t.Fatalf("C43 response: %+v", got)
	}
	notice := got[1].Body
	if len(notice) < 19 || le.Uint32(notice) != object || le.Uint16(notice[4:]) != r.scene.Actor ||
		le.Uint16(notice[14:]) != 0xffff || le.Uint16(notice[16:]) != 0xffff {
		t.Fatalf("wrong event-only N39: %x", notice)
	}
	noPickup(pickup)
	noDrop(death)
	checkOwned(item)
	verifyDestiny3Progress(t, r, now, 1, 600)
	items, err := r.scene.Store.Items(t.Context(), r.scene.Role)
	if err != nil {
		t.Fatal(err)
	}
	for _, stored := range items {
		if stored.Template == item {
			t.Fatal("relic leaked into ordinary inventory")
		}
	}
}
