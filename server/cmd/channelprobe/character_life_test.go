package main

import (
	"testing"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func TestCharacterLifeReturnScope(t *testing.T) {
	s := tutorial.Session{Actor: 2, Role: 2, Active: true, Loaded: true, Normal: true, Gate: true}
	town := world.Session{Role: characters.Role{ID: 2, Fatigue: 156, FatigueUsed: 30}, Position: characters.Position{Town: 241, Area: 1, X: 142, Y: 243}}
	for i := 0; i < 4; i++ {
		d, w := s, town
		switch i {
		case 0:
			d.Normal = false
		case 1:
			d.Raid = true
		case 2:
			w.Role.ID++
		case 3:
			w.Transient = true
		}
		if _, e := normalReturnPackets(&d, &w); e == nil || !d.Active {
			t.Fatal("wrong owner or scene", i)
		}
	}
	p, e := normalReturnPackets(&s, &town)
	if e != nil || len(p) != 5 || s.Loaded || s.Active || s.Gate || p[0].Body[0] != 30 || p[0].Body[2] != 156 {
		t.Fatal(p, e)
	}
	var last recentDungeonExit
	now := time.Now()
	last.record(now, &town)
	if len(last.retry(now.Add(time.Second), &town)) != 4 || len(last.retry(now.Add(2*time.Second), &town)) != 0 {
		t.Fatal("return replay count")
	}
	last.record(now, &town)
	if len(last.retry(now.Add(30*time.Second), &town)) != 0 {
		t.Fatal("replay after return window")
	}
	last.record(now, &town)
	town.Position.Area++
	if len(last.retry(now, &town)) != 0 {
		t.Fatal("replay in new area")
	}
}
