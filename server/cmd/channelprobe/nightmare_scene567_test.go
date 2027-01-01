package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"encoding/hex"
	"os"
	"testing"
)

func TestNightmareScene567Actual(t *testing.T) {
	path := os.Getenv("DNF_TEST_CONQUEST_CACHE")
	if path == "" {
		t.Skip("requires current PVF")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportConquest(a)
	if e != nil {
		t.Fatal(e)
	}
	r := rules[32]
	if e = catalog.ValidateNightmare567(a, r); e != nil {
		t.Fatal(e)
	}
	for _, stage := range r.Stages {
		for _, d := range stage.Mazes {
			m := raidSession{roster: gamewire.RaidRoster{Actor: 1}}
			_, p, e := m.scene(d, characters.Position{Town: 221, Area: 1, X: 600, Y: 250})
			if e != nil {
				t.Fatal(e)
			}
			var old27, old28, old29 []byte
			for _, v := range p {
				switch v.ID {
				case 27:
					old27 = bytes.Clone(v.Body)
				case 28:
					old28 = bytes.Clone(v.Body)
				case 29:
					old29 = bytes.Clone(v.Body)
				}
			}
			if e = nightmareSceneEntry567(p, d.ID); e != nil {
				t.Fatal(e)
			}
			old27[0] = 1
			for _, v := range p {
				switch v.ID {
				case 27:
					if !bytes.Equal(v.Body, old27) {
						t.Fatal("entry mode changed unknown fields")
					}
				case 28:
					if !bytes.Equal(v.Body, old28) || binary.LittleEndian.Uint32(v.Body) != d.ID {
						t.Fatal("dungeon changed")
					}
				case 29:
					if !bytes.Equal(v.Body, old29) {
						t.Fatal("spawn data changed")
					}
				}
			}
			if e = nightmareSceneEntry567(p, d.ID); e == nil {
				t.Fatal("unexpected repeat patch accepted")
			}
		}
	}
	// The exact stage59 crashing-health run emitted zero N27 and the following N28.
	info, e := hex.DecodeString("b3f2f505000000000100ffff00000000000000ffffffff000000000000000000000000000000000000b5645e7700000000")
	if e != nil {
		t.Fatal(e)
	}
	p := []gamewire.RaidPacket{{ID: 27, Body: make([]byte, 45)}, {ID: 28, Body: info}}
	if e = nightmareSceneEntry567(p, 100004531); e != nil || p[0].Body[0] != 1 || !bytes.Equal(p[1].Body, info) {
		t.Fatal("stage59 fixture", e)
	}
}
