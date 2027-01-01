package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/channel"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
	"fmt"
	"slices"
)

const weiyangChannel567 uint32 = 69
const weiyangTown567 uint32 = 126

// The ordinary local listener is a real msg10 row, not a raid/legion room.
func validateWeiyangDirectory567(base channel.Config, table *world.ChannelTownTable, wc *catalog.WorldCatalog) error {
	if table == nil || wc == nil || base.LocalChannelRows()[weiyangChannel567] == 0 {
		return fmt.Errorf("current msg10 Weiyang channel absent")
	}
	room, ok := table.Rooms[weiyangChannel567]
	r, admit := table.Admissions[weiyangChannel567]
	if !ok || !admit || room.ChannelType != 69 || room.Town != 126 || r.ChannelType != 69 || r.Town != 0 && r.Town != 126 || r.MinimumLevel == nil || *r.MinimumLevel != 115 || r.OpenEvent != nil || r.UnlockQuest != nil || r.MinimumGrowth != nil {
		return fmt.Errorf("current Weiyang CS admission mismatch")
	}
	area, ok := wc.Areas[catalog.AreaKey(room.Town, room.Area)]
	if !ok || !slices.ContainsFunc(area.Walkable, func(rect [4]int32) bool { return world.Contains(rect, room.X, room.Y) }) || area.MinimumLevel > 115 {
		return fmt.Errorf("current Weiyang landing not walkable")
	}
	q, e := area.EntryQuest(wc.Source.Format)
	if e != nil || q != 0 {
		return fmt.Errorf("unexpected Weiyang landing quest")
	}
	return nil
}
func weiyangLanding567(table *world.ChannelTownTable, wc *catalog.WorldCatalog, role characters.Role, graduated bool) (characters.Position, error) {
	if table == nil || wc == nil || role.ID <= 0 || role.Level < 115 || !graduated {
		return characters.Position{}, fmt.Errorf("Weiyang requires completed tutorial and level115")
	}
	room, ok, reason := table.Project(69, role.Level, role.Growth, graduated, nil)
	if !ok || room.Town != 126 {
		return characters.Position{}, fmt.Errorf("Weiyang landing refused: %s", reason)
	}
	p := characters.Position{Town: room.Town, Area: room.Area, X: room.X, Y: room.Y}
	s := world.Session{Catalog: wc, Role: role, Position: p, Transient: true}
	if e := s.Validate(p); e != nil {
		return characters.Position{}, e
	}
	return p, nil
}
func weiyangTownAllowed567(enabled bool, typ, town uint32) bool {
	if !enabled || town == ^uint32(0) {
		return true
	}
	if typ == 69 {
		return town == 126
	}
	return town != 126
}

// Client's first C36 confirms the already-validated source landing; it must
// never select an arbitrary destination or persist the temporary town.
func weiyangArrival567(table *world.ChannelTownTable, pos characters.Position, r gamewire.AreaChange) bool {
	if table == nil || pos.Town != 126 || r.Town != pos.Town || r.Area != pos.Area || r.PreviousTown != pos.Town || uint32(r.PreviousArea) != pos.Area {
		return false
	}
	if r.Flag == 0 {
		return r.Extra == 0 && r.Tail == [2]byte{} && r.X == pos.X && r.Y == pos.Y
	}
	room, ok := table.Rooms[69]
	return ok && r.Flag == 1 && pos.Area == room.Area && r.X == room.X && r.Y == room.Y
}
