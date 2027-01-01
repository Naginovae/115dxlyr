package main

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func TestEntryInventorySyncCNReentry(t *testing.T) {
	var sync entryInventorySyncCN
	materials := characters.MaterialBalancesCN{5}
	shards := [12]uint32{3}
	var lists, counters int
	write := func(kind byte, id uint16, data []byte) error {
		switch {
		case kind == 0 && id == 13 && bytes.Equal(data, gamewire.SharedMaterialListCN(materials)):
			lists++
		case kind == 0 && id == 2836 && bytes.Equal(data, gamewire.StarShardSnapshot567(shards)):
			counters++
		default:
			t.Fatalf("unexpected packet %d/%d", kind, id)
		}
		return nil
	}
	refresh := func(role int64, want int) {
		t.Helper()
		if err := sync.sendMaterials(role, materials, write); err != nil {
			t.Fatal(err)
		}
		if _, err := sync.sendShards(role, shards, write); err != nil {
			t.Fatal(err)
		}
		if lists != want || counters != want {
			t.Fatalf("wanted %d snapshots each, got material=%d shard=%d", want, lists, counters)
		}
	}
	refresh(3, 1)
	refresh(3, 1) // suppress duplicate inventory updates during a session
	sync = entryInventorySyncCN{}
	refresh(3, 2) // reselected the same role, both quantities unchanged
	refresh(4, 3)
	materials[0], shards[0] = 0, 0
	refresh(4, 4)
	sync = entryInventorySyncCN{}
	refresh(4, 5) // an empty balance must still clear the client display
}

func TestEntryInventorySyncCNRetryAfterWriteFailure(t *testing.T) {
	var sync entryInventorySyncCN
	fail := func(byte, uint16, []byte) error { return errors.New("write failed") }
	for i := 0; i < 2; i++ {
		if err := sync.sendMaterials(1, characters.MaterialBalancesCN{}, fail); err == nil {
			t.Fatal("failed material snapshot cached")
		}
		if sent, err := sync.sendShards(1, [12]uint32{}, fail); sent || err == nil {
			t.Fatal("failed shard snapshot cached")
		}
	}
}

func TestEntryInventorySyncCNShardPolling(t *testing.T) {
	var sync entryInventorySyncCN
	now := time.Unix(1000, 0)
	for frame := 0; frame <= 1000; frame++ {
		if sync.readShardsDue(now.Add(time.Duration(frame)*time.Millisecond), false) != (frame == 0 || frame == 1000) {
			t.Fatalf("unexpected poll at %d ms", frame)
		}
	}
	disjoint := now.Add(1500 * time.Millisecond)
	if !sync.readShardsDue(disjoint, true) || sync.readShardsDue(now.Add(2*time.Second), false) {
		t.Fatal("a committed disjoint should refresh immediately and restart the poll interval")
	}
	sync = entryInventorySyncCN{}
	if !sync.readShardsDue(disjoint, false) {
		t.Fatal("re-entry inherited the previous poll interval")
	}
}
