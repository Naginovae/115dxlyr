package main

import (
	"encoding/hex"
	"testing"
)

func TestDungeonAvatarMove567AllowsOnlyAvatarEndpoints(t *testing.T) {
	raw, err := hex.DecodeString("010600b1c7971801000000030a000000000000000000ffffffff000000000000")
	if err != nil || !dungeonAvatarMove567(raw) {
		t.Fatalf("native avatar wear refused: %v", err)
	}
	if len(raw) != 32 {
		t.Fatal("unexpected fixture length")
	}
	invalid := append([]byte(nil), raw...)
	invalid[11] = 0
	if dungeonAvatarMove567(invalid) {
		t.Fatal("admitted ordinary bag movement in dungeon")
	}
	invalid = append([]byte(nil), raw...)
	invalid[12] = 12
	if dungeonAvatarMove567(invalid) {
		t.Fatal("admitted non-avatar worn slot")
	}
	if dungeonAvatarMove567(raw[:8]) {
		t.Fatal("admitted truncated request")
	}
}
func TestDungeonAvatarMoveFrames567(t *testing.T) {
	frames := []entryPacket{
		{Name: "avatar_slot_updated", Kind: 0, ID: 14},
		{Name: "migrated_avatar_bag", Kind: 0, ID: 13},
		{Name: "migrated_avatar_source_positions", Kind: 0, ID: 1437},
		{Name: "actor_basic565_appearance_refreshed", Kind: 0, ID: 2},
		{Name: "avatar_body_refreshed", Kind: 0, ID: 2},
		{Name: "avatar_worn_registered", Kind: 0, ID: 14},
	}
	got := dungeonAvatarMoveFrames567(frames)
	if len(got) != 3 || got[0].ID != 14 || got[1].ID != 13 || got[2].ID != 1437 {
		t.Fatal(got)
	}
}
