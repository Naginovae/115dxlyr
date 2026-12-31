package gamewire

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
	"time"
)

func TestInaeLowerFloor(t *testing.T) {
	now := time.Unix(1798510564, 0)
	u32, u64 := binary.LittleEndian.Uint32, binary.LittleEndian.Uint64
	for location := uint32(24); location <= 27; location++ {
		entry := InaeEnteredPackets(2, location, now)
		if location == 24 {
			if len(entry) != 10 || entry[0].ID != 572 || entry[0].Body[6] != 1 || entry[0].Body[11] != 0 ||
				entry[1].ID != 571 || u32(entry[1].Body[1:]) != inaeUpper || entry[1].Body[5] != 0 {
				t.Fatalf("missing lower floor transition %v", entry)
			}
			for i, key := range []uint32{120, 230, 231, 250} {
				p := entry[6+i]
				if p.ID != 583 || u32(p.Body[4:]) != key || u64(p.Body[8:]) != 0 {
					t.Fatal("stale upper timer", key)
				}
			}
			entry = entry[2:6]
		}
		if len(entry) != 4 || entry[0].ID != 571 || u32(entry[0].Body[1:]) != inaeLower || entry[0].Body[5] != 1 || entry[0].Body[7] != 2 ||
			entry[1].ID != 2753 || entry[2].ID != 2754 || entry[3].ID != 570 {
			t.Fatal("bad lower membership", location)
		}
		locations, objects := entry[1].Body, entry[2].Body
		if u32(locations) != 8 || len(locations) != 172 || u32(locations[4:]) != 23 || u32(locations[4+7*21:]) != 30 {
			t.Fatal("wrong location extent")
		}
		active := locations[4+21*(location-23):]
		if u32(active[4:]) != location+28 || u32(active[17:]) != 1 || u32(active[12:]) != 0 {
			t.Fatal("invalid location", location)
		}
		if (u32(objects) == 7) != (location == 24) || len(objects) != 4+99*int(u32(objects)) {
			t.Fatal("invalid object list", location)
		}
		live := objects[4+99*(location-18):]
		if u32(live) != location+28 || u64(live[4:]) != 10000 || u64(live[20:]) != 0 || u32(live[93:]) != location || live[98] != 0 {
			t.Fatal("invalid active boss", location)
		}
		if location == 25 || location == 26 {
			reserved := locations[4+4*21:]
			if u32(reserved[8:]) != 55 || u32(reserved[12:]) != 2 || objects[4+9*99+98] != 1 {
				t.Fatal("Vanity missing from reservations")
			}
		}
		loaded := InaeLoadedPackets(location, now, 5*time.Second)
		if len(loaded) != 3 || u32(loaded[0].Body[1:]) != 1795 || !bytes.Equal(loaded[1].Body, locations) || !bytes.Equal(loaded[2].Body, objects) {
			t.Fatal("load shifted lower board")
		}
	}
	for _, loc := range []uint32{0, 23, 28, 30, 31} {
		if InaeEnteredPackets(2, loc, now) != nil || InaeLoadedPackets(loc, now, 0) != nil {
			t.Fatal("accepted non-combat location", loc)
		}
	}
}

func TestInaeOpening214(t *testing.T) {
	p, _ := hex.DecodeString("0D03000000323134000000070000000000000000000000000000000000000000")
	req, err := DecodeRaidCreate(p)
	if err != nil {
		t.Fatal(err)
	}
	r := RaidRoster{Key: RaidKey(2, 2, 71), Request: req, Actor: 2, Name: "214", Level: 115, Area: 2, Fame: 120760}
	seq := func(p []RaidPacket, ids ...uint16) {
		t.Helper()
		if len(p) != len(ids) {
			t.Fatalf("got %d packets, expected %v", len(p), ids)
		}
		for i, id := range ids {
			if id != p[i].ID {
				t.Fatalf("packet %d got %d want %d", i, p[i].ID, id)
			}
		}
	}
	start, err := InaeStartPackets(r, 1)
	if err != nil {
		t.Fatal(err)
	}
	seq(start, 2343, 2344, 578, 574, 581, 2089)
	if start[0].Body[9] != 2 || start[0].Body[169] != 1 || !bytes.Equal(start[3].Body, []byte{1, 255}) || start[5].Kind != 1 {
		t.Fatal("invalid countdown")
	}
	now := time.Date(2026, 10, 3, 6, 0, 0, 0, time.FixedZone("CN", 8*3600))
	w, err := InaeWorldPackets(r, now)
	if err != nil {
		t.Fatal(err)
	}
	seq(w, 578, 574, 572, 584, 766, 2753, 2754, 570, 570, 583, 583, 583)
	u32 := binary.LittleEndian.Uint32
	if u32(w[2].Body[2:]) != 100004498 || w[2].Body[6] != 0 || u32(w[2].Body[7:]) != 100004500 || w[2].Body[11] != 1 || u32(w[3].Body[1:]) != 1800 {
		t.Fatal("initial floor or timer")
	}
	if u32(w[5].Body) != 22 || u32(w[5].Body[8:]) != 44 || w[5].Body[4+21*10+12] != 2 || u32(w[6].Body) != 6 || len(w[6].Body) != 598 || w[6].Body[4+3*99+98] != 1 {
		t.Fatal("initial reserved and active actors")
	}
	if inaeWeeklyBoss(now) != 210 || inaeWeeklyBoss(now.Add(-time.Second)) != 200 || inaeWeeklyBoss(now.AddDate(0, 0, 7)) != 220 {
		t.Fatal("weekly boss rotation")
	}
	e := InaeEnteredPackets(2, 1, now)
	seq(e, 571, 2753, 570)
	if e[1].Body[21] != 1 || u32(e[2].Body[1:]) != 501 || u32(e[2].Body[5:]) != 1 {
		t.Fatal("entry occupancy")
	}
	l := InaeLoadedPackets(1, now, 1500*time.Millisecond)
	seq(l, 584, 2753, 2754)
	if u32(l[0].Body[1:]) != 1799 || !bytes.Equal(e[1].Body, l[1].Body) || !bytes.Equal(l[2].Body, w[6].Body) {
		t.Fatal("load reset the board")
	}
	a, err := InaePartyPackets(r, nil)
	if err != nil {
		t.Fatal(err)
	}
	seq(a, 9)
	if a[0].Body[28] != 8 || string(a[0].Body[18:27]) != "Party : 1" || a[0].Body[85] != 2 {
		t.Fatal("default extended party")
	}
	c12 := make([]byte, 48)
	c12[2], c12[6] = 1, 'Q'
	c12[16] = 16
	c12[31] = 35
	b, err := InaePartyPackets(r, c12)
	if err != nil {
		t.Fatal(err)
	}
	seq(b, 9, 12)
	if b[0].Body[18] != 'Q' || b[0].Body[20] != 8 || b[0].Body[29] != 16 || b[0].Body[62] != 35 || b[1].Kind != 1 {
		t.Fatal("C12 did not preserve selection")
	}
	if _, err = InaePartyPackets(r, c12[:20]); err == nil {
		t.Fatal("accepted short party")
	}
	r.Request.Raid = 14
	if _, err = InaeStartPackets(r, 1); err == nil {
		t.Fatal("accepted foreign raid")
	}
}
