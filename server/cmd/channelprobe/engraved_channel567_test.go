package main

import (
	"dnflocal/internal/channel"
	"dnflocal/internal/world"
	"encoding/binary"
	"testing"
)

func TestEngravedObservationRejectMissingDirectory567(t *testing.T) {
	var base channel.Config
	r := &localRaidChannels{table: &world.ChannelTownTable{Rooms: map[uint32]world.ChannelTownRoom{}, Admissions: map[uint32]world.ChannelTownAdmission{}}}
	if e := addEngravedObservationChannel567(base, r, false); e != nil {
		t.Fatal(e)
	}
	if e := addEngravedObservationChannel567(base, r, true); e == nil || r.enabled(127) {
		t.Fatal("invented a new msg10 row")
	}
	p := make([]byte, 8)
	binary.LittleEndian.PutUint64(p, 39)
	if observeEngravedEntry567(109, 2285, p) != nil {
		t.Fatal("old nightmare leaked")
	}
	if got := observeEngravedEntry567(127, 2285, p); got == nil || got["content_raw"] != uint64(39) {
		t.Fatal("actual candidate start diagnostic", got)
	}
}
