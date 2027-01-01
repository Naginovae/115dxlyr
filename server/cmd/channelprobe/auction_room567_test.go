package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestAuctionRoomActual567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	cur := os.Getenv("DNF_TEST_AUCTION_ROOM567")
	if dir == "" || cur == "" {
		t.Skip("actual sources required")
	}
	w, e := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if e != nil {
		t.Fatal(e)
	}
	old, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer old.Close()
	twn, e := world.LoadChannelTownTable(old, &w)
	if e != nil {
		t.Fatal(e)
	}
	a, e := pvf.OpenScriptCache(cur)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	room, e := world.ValidateAuctionRoomObservation567(a, &w, twn)
	if e != nil {
		t.Fatal(e)
	}
	if room.Town != 223 || room.Area != 0 || room.X != 565 || room.Y != 234 {
		t.Fatal(room)
	}
	base := localRaidSeed(t)
	r := localRaidChannels{table: twn, wc: &w}
	if r.enabled(world.AuctionRoomChannel567) {
		t.Fatal("enabled by default")
	}
	if e = addAuctionRoomObservation567(base, &r, room); e != nil {
		t.Fatal(e)
	}
	c, e := base.WithLocalChannelTypes(r.types...)
	if e != nil {
		t.Fatal(e)
	}
	_, ids, e := c.WithDirectoryPortBase(46000)
	if e != nil || !slices.ContainsFunc(ids, func(v channel.DirectoryRecordIdentity) bool {
		return v.Type == 110 && v.ChannelNo == base.LocalChannelRows()[110]
	}) {
		t.Fatal(ids, e)
	}
	if _, ok, _ := r.table.Project(110, 114, 4, true, nil); ok {
		t.Fatal("level bypass")
	}
	if _, ok, _ := r.table.Project(110, 115, 4, false, nil); ok {
		t.Fatal("tutorial bypass")
	}
	if x, ok, _ := r.table.Project(110, 115, 4, true, nil); !ok || x != room {
		t.Fatal(x)
	}
	if r.allowTown(22, 223) || r.allowTown(110, 38) || !r.allowTown(110, 223) {
		t.Fatal("auction boundary")
	}
	for _, id := range []uint16{12, 15, 16, 1902, 2285} {
		if !auctionRoomBlocks567(id) {
			t.Fatal(id)
		}
	}
	for _, id := range []uint16{3, 4, 36, 72} {
		if auctionRoomBlocks567(id) {
			t.Fatal("ordinary exit/move blocked", id)
		}
	}
	if e = addAuctionRoomObservation567(base, &r, room); e == nil {
		t.Fatal("duplicate mapped route")
	}
}
