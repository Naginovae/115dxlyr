package gamewire

import (
	"encoding/binary"
	"testing"
	"time"
)

func TestDiregieDifficultyRoutes(t *testing.T) {
	now := time.Unix(1798510564, 0)
	u32 := binary.LittleEndian.Uint32
	normal := []uint32{100004613, 100004614, 100004615, 100004610, 100004611, 100004612, 100004616, 100004617,
		100004609, 100004608, 100004605, 100004606, 100004607, 100004601, 100004602, 100004603, 100004600, 100004604}
	short := []uint32{100004613, 100004614, 100004615, 100004610, 100004611, 100004612, 100004608, 100004609}
	hard := []uint32{100004601, 100004600, 100004683}
	heroes := []uint32{100004603, 100004600, 400002235}
	for _, tc := range []struct {
		key        string
		o0, o1, o4 byte
		route      []uint32
		opening    uint32
	}{
		{"normal", 0, 0, 0, normal, 3}, {"hard", 0, 0, 1, hard, 5},
		{"single", 0, 0, 2, short, 7}, {"match", 0, 0, 3, short, 3}, {"heroes", 0, 0, 4, heroes, 5},
		{"single", 1, 0, 0, short, 7}, {"hard", 0, 1, 0, hard, 5}, {"heroes", 0, 2, 0, heroes, 5},
	} {
		t.Run(tc.key, func(t *testing.T) {
			r := diregie214()
			r.Request.Options[0], r.Request.Options[1], r.Request.Options[4] = tc.o0, tc.o1, tc.o4
			if mode := r.Request.Difficulty(); mode != tc.key {
				t.Fatalf("options %v yielded %q", r.Request.Options, mode)
			}
			vote, err := DiregieStartPackets(r, 1)
			if err != nil || len(vote) != 11 || vote[8].ID != 2089 || vote[8].Body[0] != 1 {
				t.Fatalf("start %v: %v", r.Request.Options, err)
			}
			world, err := DiregieWorldPackets(r, now)
			if err != nil || len(world) < 10 || u32(world[6].Body) != tc.opening || u32(world[7].Body) != tc.opening {
				t.Fatalf("world %v: %v", r.Request.Options, err)
			}
			// Leader and party-list copies must agree. An unset actor node
			// disables Enter even if every island is visible and unlocked.
			for _, offset := range []int{136, 229} {
				if u32(vote[0].Body[offset:]) != 0xffffffff || u32(world[0].Body[offset:]) != 0 {
					t.Fatalf("invalid countdown -> home transition at %d", offset)
				}
			}
			owners := map[uint32]uint32{}
			instances := map[uint32]uint32{}
			apply := func(packets []RaidPacket) {
				t.Helper()
				for _, pkt := range packets {
					b := pkt.Body
					switch pkt.ID {
					case 2787:
						if len(b) != 8+64*int(u32(b)) {
							t.Fatalf("bad objects length %d", len(b))
						}
						for i := 0; i < int(u32(b)); i++ {
							row := b[4+i*64:]
							if u32(row[4:]) == 1 {
								if _, ok := instances[u32(row)]; !ok || u32(row[8:]) != 0xffffffff || u32(row[12:]) != 0xffffffff {
									t.Fatalf("invalid removal %x", row[:16])
								}
								delete(instances, u32(row))
							} else {
								instances[u32(row)] = u32(row[12:])
							}
						}
					case 2786:
						tail := len(b) - 4 - 14*int(u32(b))
						if tail != 2 && tail != 4 {
							t.Fatalf("bad locations tail %d", tail)
						}
						for i := 0; i < int(u32(b)); i++ {
							row := b[4+i*14:]
							owners[u32(row)] = u32(row[10:])
						}
					case 2788:
						if len(b) != (8+93*int(u32(b))+15)&^15 {
							t.Fatalf("bad hp length %d", len(b))
						}
						for i := 0; i < int(u32(b)); i++ {
							row := b[4+93*i:]
							if instances[u32(row)] == 0 || u32(row[4:]) != 10000 || row[84] != 255 {
								t.Fatalf("unknown object HP %x", row[:16])
							}
						}
					}
				}
			}
			apply(world)
			if owner, ok := owners[0]; !ok || owner != 0xffffffff {
				t.Fatalf("airship missing or occupied: %d", owner)
			}
			for i, id := range tc.route {
				packets, targets := DiregieStage(r, id, i)
				if len(targets) == 0 {
					t.Fatalf("no choice for stage=%d dungeon=%d", i, id)
				}
				apply(packets)
				for _, target := range targets {
					node := target.Node
					travel := DiregieMovement(r.Actor, 0, node, now)
					move, clock := travel[0].Body, travel[1].Body
					if len(move) != 32 || u32(move) != uint32(r.Actor) || u32(move[4:]) != 0 || u32(move[8:]) != node || node == 0 || node == 8 || instances[owners[node]] != node || len(clock) != 8 || u32(clock) != uint32(r.Actor) || u32(clock[4:]) != uint32(now.Unix()) {
						t.Fatalf("dungeon=%d node=%d owner=%d clock=%x", id, node, owners[node], clock)
					}
				}
				for inst, at := range instances {
					if owners[at] != inst {
						t.Fatalf("dungeon=%d stale instance %d at %d", id, inst, at)
					}
				}
			}
			_, wrong := DiregieStage(r, tc.route[0], 1)
			_, empty := DiregieStage(r, 0, 0)
			if len(wrong) != 0 || len(empty) != 0 {
				t.Fatal("mismatched stage accepted")
			}
		})
	}
}

func TestDiregieHardCoreRestoredAfterLoad(t *testing.T) {
	now := time.Unix(1798510564, 0)
	r := diregie214()
	r.Request.Options[4] = 1
	u32 := binary.LittleEndian.Uint32
	world, err := DiregieWorldPackets(r, now)
	if err != nil || len(world) != 12 || world[6].Body[4+17] != 1 || world[10].ID != 2792 || u32(world[11].Body) != 5001 || u32(world[11].Body[12:]) != 120 {
		t.Fatalf("missing locked core or phase deadline: %v", err)
	}
	instance := u32(world[6].Body[4:])
	for _, tc := range []struct {
		id              uint32
		stage           int
		phase, ai, cure uint32
	}{{100004600, 1, 2, 8, 0}, {100004683, 2, 4, 6, 30000}} {
		packets, _ := DiregieStage(r, tc.id, tc.stage)
		if len(packets) < 5 {
			t.Fatalf("phase %d missing packets", tc.phase)
		}
		last := packets[len(packets)-5:]
		for i, id := range []uint16{2789, 570, 2787, 2786, 2788} {
			if last[i].ID != id {
				t.Fatalf("phase %d packet %d is %d", tc.phase, i, last[i].ID)
			}
		}
		buffs, sym := last[0].Body, last[1].Body
		if len(buffs) != 80 || u32(buffs[4:]) != 32 || u32(buffs[40:]) != 33 || u32(sym[5:]) != tc.phase || u32(sym[13:]) != 10000+tc.cure {
			t.Fatalf("phase %d invalid buffs or symbols %x %x", tc.phase, buffs, sym)
		}
		row, owner, hp := last[2].Body[4:], last[3].Body[4:], last[4].Body[4:]
		if u32(row) != instance || u32(row[8:]) != 100 || u32(row[12:]) != 77 || row[17] != 0 || u32(row[24:]) != tc.ai ||
			u32(owner) != 77 || u32(owner[10:]) != instance || u32(hp) != instance || u32(hp[4:]) != 10000 || u32(hp[12:]) != tc.cure {
			t.Fatalf("core not restored in phase %d", tc.phase)
		}
		if tc.phase == 2 {
			if packets[3].ID != 583 || u32(packets[3].Body) != 5001 || u32(packets[3].Body[8:]) != 0 || u32(packets[4].Body) != 12 {
				t.Fatal("missing deadline cancellation or second wave")
			}
		} else if u32(packets[2].Body) != 3 || u32(packets[2].Body[12:]) != 200 {
			t.Fatal("missing final gates")
		}
	}
}

func TestDiregieNightmareOpeningAndMovement(t *testing.T) {
	r := diregie214()
	r.Request.Options[4] = 4
	now := time.Unix(1798704000, 0)
	world, err := DiregieWorldPackets(r, now)
	if err != nil {
		t.Fatal(err)
	}
	u32 := binary.LittleEndian.Uint32
	obj, loc := world[6].Body, world[8].Body
	if u32(loc) != 79 || u32(obj) != 5 || obj[4+17] != 1 {
		t.Fatal("missing Nightmare layout or locked core")
	}
	want := map[uint32]uint32{77: 100, 17: 102, 93: 103, 97: 104, 8: 300}
	for i := 0; i < 5; i++ {
		row := obj[4+64*i:]
		n := u32(row[12:])
		if want[n] != u32(row[8:]) || n != 77 && row[17] != 0 {
			t.Fatal("incorrect island", n)
		}
		found := false
		for j := 0; j < 79; j++ {
			point := loc[4+14*j:]
			if u32(point) == n {
				found = u32(point[6:]) == 2 && u32(point[10:]) == u32(row)
			}
		}
		if !found {
			t.Fatal("missing owner", n)
		}
		delete(want, n)
	}
	if len(want) != 0 {
		t.Fatal("missing objects", want)
	}
	for _, bad := range []uint32{400002242, 100004683} {
		for i := 0; i < 3; i++ {
			if _, targets := DiregieStage(r, bad, i); len(targets) > 0 {
				t.Fatal("wrong variant", bad, i)
			}
		}
	}
	input := []byte{1, 93, 0, 0, 0, 0, 0, 0}
	if DiregieNode(2367, input) != 93 || DiregieNode(2366, input) != 93 || DiregieNode(2367, input[:7]) != 0 || DiregieNode(2366, []byte{1}) != 0 || DiregieNode(2369, input) != 0 {
		t.Fatal("board command validation")
	}
}
