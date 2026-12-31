package main

import (
	"bytes"
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
)

func TestCNAvatarRestoreAfterGMGrantAndReselect(t *testing.T) {
	stubWornClassifiers(t)
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "gm-avatar.sqlite")
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	db, err := characters.Open(path)
	check(err)
	defer db.Close()
	check(db.OpenGameplay(ctx))
	check(db.OpenAdmin(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	r, err := db.Create(ctx, "时装重登", 11, make([]byte, 10))
	check(err)
	_, err = db.EnsureInitial(ctx, r, catalog.Starter{Professions: []catalog.Profession{{ID: 11}}})
	check(err)
	const coat, weapon = 412500081, 412600242
	_, err = db.AdminGrant(ctx, "avatar-reselect-567", r.ID, []characters.AdminGift{
		{Template: coat, Count: 1, Kind: "[coat avatar]", Avatar: true},
		{Template: weapon, Count: 2, Kind: "[weapon avatar]", Avatar: true},
	})
	check(err)
	_, err = db.SwapEquipmentSlots(ctx, r.ID, 1, 0, 3, 3, coat, 0)
	check(err)
	check(db.Close())

	reopened, err := characters.Open(path)
	check(err)
	defer reopened.Close()
	items, err := reopened.Items(ctx, r.ID)
	check(err)
	if len(items) != 3 || items[2].Space != 3 || items[2].Template != coat {
		t.Fatalf("unexpected saved inventory: %+v", items)
	}
	packet := avatarInventorySnapshotCN(items)
	if packet.Kind != 0 || packet.ID != 13 || len(packet.Body) != 5+2*224 || !bytes.Equal(packet.Body[:5], []byte{1, 0, 0, 2, 0}) {
		t.Fatalf("invalid avatar restore: %d/%d, %d bytes", packet.Kind, packet.ID, len(packet.Body))
	}
	for i := range 2 {
		row := packet.Body[5+224*i:]
		if binary.LittleEndian.Uint16(row) != uint16(i+1) || binary.LittleEndian.Uint32(row[2:]) != weapon {
			t.Fatalf("missing duplicate instance %d: %x", i, row[:6])
		}
	}
	for _, tc := range []struct {
		space byte
		cn    bool
		want  []string
	}{
		{1, true, []string{"space1-id13"}},
		{characters.SyncItemSpaceAll, true, []string{"space0-id13", "space1-id13", "space3-id14"}},
		{characters.SyncItemSpaceAll, false, []string{"space0-id13", "space3-id14"}},
		{3, true, []string{"space3-id14"}},
	} {
		packets := syncItemSpacePackets(tc.space, items, 0, tc.cn)
		if got := packetNames(packets); !slices.Equal(got, tc.want) {
			t.Fatalf("space=%d cn=%t got %v, want %v", tc.space, tc.cn, got, tc.want)
		}
		for _, p := range packets {
			if p.Name == packet.Name && !bytes.Equal(p.Body, packet.Body) {
				t.Fatal("resync and relog disagree")
			}
		}
	}
	// Removing a worn piece must restore its original instance into the bag.
	_, err = reopened.SwapEquipmentSlots(ctx, r.ID, 3, 3, 1, 0, coat, 0)
	check(err)
	bag, err := reopened.Items(ctx, r.ID)
	check(err)
	if len(bag) != 3 || bag[0].ID != items[2].ID || binary.LittleEndian.Uint16(avatarInventorySnapshotCN(bag).Body[3:]) != 3 {
		t.Fatalf("unequip lost an instance: %+v", bag)
	}
	if got := avatarInventorySnapshotCN(nil).Body; !bytes.Equal(got, []byte{1, 0, 0, 0, 0}) {
		t.Fatalf("empty role needs a clearing snapshot, got %x", got)
	}
}
