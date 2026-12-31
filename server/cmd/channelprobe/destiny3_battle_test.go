package main

import (
	"bytes"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
)

func TestDestiny3CombatProjection(t *testing.T) {
	keys := []string{"[hp max]", "[mp max]", "[physical attack]", "[physical defense]", "[magical attack]", "[magical defense]"}
	base := map[string]float32{"[hp max]": 520, "[mp max]": 480, "[physical attack]": 101.5, "[physical defense]": 101.5, "[magical attack]": 98.5, "[magical defense]": 98.5}
	p := catalog.Profession{ID: 0, Attributes: maps.Clone(base)}
	for branch, values := range map[string][]float32{
		"[growtype 1]": {55, 35, 5.8, 5.8, 5.2, 5.2},
		"[growtype 4]": {65, 25, 6.5, 6.5, 4.5, 4.5},
	} {
		p.Source.Cells = append(p.Source.Cells, pvf.Token{Type: 3, Text: branch})
		for i, k := range keys {
			p.Source.Cells = append(p.Source.Cells, pvf.Token{Type: 3, Text: k}, pvf.Token{Type: 2, Number: values[i]})
		}
	}
	starter := catalog.Starter{Professions: []catalog.Profession{p}}
	role := characters.Role{ID: 3, Level: 115, Growth: 3}
	projection, err := destiny3BattleStats(starter, role)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(p.Attributes, base) {
		t.Fatal("trial mutated the starter template")
	}
	if _, err = p.Destiny3Combat(2, 115); err == nil {
		t.Fatal("missing growth branch")
	}
	template, err := gamewire.UserInfoAddition565(3, p.Attributes)
	if err != nil {
		t.Fatal(err)
	}
	town, err := gamewire.WithActorChannel565(template, 2, 33)
	if err != nil {
		t.Fatal(err)
	}
	scene := &tutorial.Session{Active: true, Role: 3, Dungeon: catalog.Dungeon{ID: catalog.Destiny3DungeonID}}
	trial := &destiny3Run{scene: scene, combat: projection}
	body := bytes.Clone(town)
	if err = trial.applyCombat(scene, 3, body); err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	if le.Uint32(body[271:]) != 77900 || le.Uint32(body[275:]) != 34700 || le.Uint16(body[279:]) != 8327 || le.Uint16(body[281:]) != 8327 || le.Uint16(body[283:]) != 6213 || le.Uint16(body[285:]) != 6213 {
		t.Fatalf("unexpected level 115 combat %x", body[271:287])
	}
	if !bytes.Equal(town[:271], body[:271]) || !bytes.Equal(town[287:], body[287:]) || le.Uint32(template[271:]) != 5200 {
		t.Fatal("modified town, skills or equipment")
	}
	for _, tc := range []struct {
		trial *destiny3Run
		scene *tutorial.Session
		role  int64
	}{
		{nil, scene, 3}, {trial, nil, 3}, {trial, scene, 4}, {trial, &tutorial.Session{Active: true, Role: 3}, 3},
	} {
		other := bytes.Clone(town)
		if err = tc.trial.applyCombat(tc.scene, tc.role, other); err != nil || !bytes.Equal(other, town) {
			t.Fatalf("trial projection escaped its scene: %v", err)
		}
	}
	scene.Active = false
	if err = trial.applyCombat(scene, 3, town); err != nil || le.Uint32(town[271:]) != 5200 {
		t.Fatal("after return", err)
	}
}

func TestDestiny3CombatAllProfessions567(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		t.Skip("requires the restored CN 56.7.15 event catalogs")
	}
	w, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), w.Source.Checksum)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, p := range st.Professions {
		for _, branch := range p.Branches {
			stats, err := destiny3BattleStats(st, characters.Role{Profession: p.ID, Level: 115, Growth: branch.Index})
			if err != nil || binary.LittleEndian.Uint32(stats[:]) <= uint32(p.Attributes["[hp max]"]*10) {
				t.Fatalf("profession %d growth %d: %x %v", p.ID, branch.Index, stats, err)
			}
			if p.ID == 0 && branch.Index == 3 && binary.LittleEndian.Uint32(stats[:]) != 77900 {
				t.Fatal("unexpected berserker health")
			}
			count++
		}
	}
	if len(st.Professions) != 18 || count < 75 {
		t.Fatal("incomplete starter catalog")
	}
	t.Logf("%d professions, %d supported growth branches", len(st.Professions), count)
}
