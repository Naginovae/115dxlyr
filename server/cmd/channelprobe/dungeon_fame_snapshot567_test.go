package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/cryptoref"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestFullDungeonFameSnapshot567Actual(t *testing.T) {
	p := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if p == "" {
		t.Skip("actual PVF cache")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	stages, _ := catalog.ImportMichaelaStages(a)
	solo, _ := loadSoloCatalog(a, stages)
	if len(solo.modes) == 0 || len(solo.legions) == 0 {
		t.Fatal("no actual special route catalog")
	}
	courses, _ := loadConquests(a)
	rule, wb, e := catalog.ImportWorldBossRoute(a)
	if e != nil {
		t.Fatal(e)
	}
	courses[113] = &conquestCourse{rule: rule, worldBoss: wb}
	base, _, e := catalog.ImportDungeonFameRows567(a)
	if e != nil {
		t.Fatal(e)
	}
	body, audit, e := fullDungeonFameSnapshot567(a, solo, courses, nil)
	if e != nil {
		t.Fatal(e)
	}
	count := int(binary.LittleEndian.Uint32(body))
	if len(body) != 4+28*count || count != 3 || audit.DynamicRows != count || audit.StaticRows+count != len(base)+audit.RuntimeAliases {
		t.Fatal("invalid native snapshot row extent", count, audit)
	}
	le := binary.LittleEndian
	seen := map[uint32][5]uint32{}
	aliases := map[uint32][]uint32{}
	for at := 4; at < len(body); at += 28 {
		id := le.Uint32(body[at:])
		var values [5]uint32
		for i := range values {
			values[i] = le.Uint32(body[at+4+i*4:])
		}
		if _, ok := seen[id]; ok || le.Uint32(body[at+24:]) != 0x7fffffff {
			t.Fatal("duplicate or bad native sentinel", id)
		}
		seen[id] = values
		if want, ok := base[id]; ok {
			if values != want {
				t.Fatal("authored gate overwritten", id, values, want)
			}
		} else {
			aliases[values[0]] = append(aliases[values[0]], id)
		}
	}
	for _, id := range []uint32{100005062, 100004530, 100004531} {
		if _, ok := seen[id]; !ok {
			t.Fatal("actual active map lost", id)
		}
	}
	for _, id := range []uint32{100005063, 100005064, 100005065, 100005068, 100000755, 100004698, 100005125, 100005121} {
		if _, ok := seen[id]; ok {
			t.Fatal("static PVF gate overridden by dynamic N2399", id)
		}
	}
	t.Logf("runtime aliases by actual admission: %v", aliases)
	// Native framing uses u32 length and current C2399 cipher slot. Verify
	// complete dynamic snapshot, zero padding only; never split (reader clears).
	packed, flag, e := gamewire.PackNotificationCN(0, 2399, body)
	if e != nil || flag || !bytes.Equal(packed, body) {
		t.Fatal("unexpected native N2399 packing", e)
	}
	keys := make([]byte, 334)
	for i := range keys {
		keys[i] = byte(i)
	}
	enc, e := cryptoref.EncryptPayload(keys, 2399, packed)
	if e != nil {
		t.Fatal(e)
	}
	wire := gamewire.ServerFrame(0, 2399, enc)
	if len(wire) >= 1<<20 || le.Uint32(wire[3:]) != uint32(len(wire)) || le.Uint16(wire[1:]) != 2399 {
		t.Fatal("native frame length invalid", len(wire))
	}
	dec, e := cryptoref.DecryptPayload(keys, 2399, wire[16:])
	if e != nil || !bytes.Equal(dec[:len(body)], body) || !bytes.Equal(dec[len(body):], make([]byte, len(dec)-len(body))) {
		t.Fatal("native frame roundtrip", e)
	}
	t.Logf("full current snapshot: %+v count=%d body=%d frame=%d", audit, count, len(body), len(wire))
}
