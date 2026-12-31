package main

import (
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

// Exported from the 56.7 test copy with the Seria placement and quest index restored.
const destiny3Source567 = "fcdf2fcb5d28c5dc8c28c82fe48770e0b9f4fcaba418cc4942521040c2aecf7a"

// Event 4171 was reused. This switch selects the 2026 event scripts.
// Do not boot the old dungeon, player profile or reward handlers alongside it.
func installDestiny3Town(path string, w *catalog.WorldCatalog, q *catalog.QuestCatalog, store *characters.Store, dungeon *catalog.Dungeon, cn567 bool) error {
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		return err
	}
	defer a.Close()
	if (a.Snapshot().Checksum == destiny3Source567) != cn567 || q.Quests[catalog.PrimevalRoadMaterialQuest].RoadSeeking567() != cn567 {
		return fmt.Errorf("destiny III archive and installed quests must match the client version")
	}
	d, err := catalog.ImportDestiny3Dungeon(a)
	if err != nil {
		return err
	}
	if err := catalog.InstallDestiny3Town(a, w, q); err != nil {
		return err
	}
	if err := store.EnableDestiny3Quests(q); err != nil {
		return err
	}
	*dungeon = d
	return nil
}

func destiny3TownEvents(enabled bool, ids []uint16) []uint16 {
	if !enabled || slices.Contains(ids, gamewire.DestinyEvent) {
		return ids
	}
	return append(slices.Clone(ids), gamewire.DestinyEvent)
}

func previousEventTown(d3 bool, road *catalog.PrimevalRoad, s *world.Session, body []byte) ([]world.Packet, error) {
	if s.Position.Town != catalog.CloisterTown && (!d3 || s.Position.Town != catalog.Destiny3Town) {
		return previousRoadTown(road, s, body)
	}
	back := s.Position.Return
	if len(body) != 0 || s.Transient || s.Catalog == nil || s.Position.Area != 0 || back == nil || back.Town != 38 || back.Area != 1 {
		return nil, fmt.Errorf("invalid event town origin")
	}
	if err := s.Validate(*back); err != nil {
		return nil, err
	}
	s.Position = *back
	return s.Placement(), nil
}

func handleEventTown(d3 bool, road *catalog.PrimevalRoad, s *world.Session, id uint16, body []byte) ([]world.Packet, error) {
	if s.Position.Town == catalog.CloisterTown {
		return handleCloisterTown(s, id, body)
	}
	if id == 36 {
		if m, e := gamewire.DecodeAreaChange(body); e == nil && m.Town == catalog.CloisterTown {
			return handleCloisterTown(s, id, body)
		}
	}
	if !d3 {
		return handleRoadTown(road, s, id, body)
	}
	inside := s.Position.Town == catalog.Destiny3Town
	if id == 36 {
		m, err := gamewire.DecodeAreaChange(body)
		if err != nil {
			return nil, err
		}
		if inside || m.Town == catalog.Destiny3Town {
			if s.Catalog == nil || s.Store == nil || s.Role.ID <= 0 || s.Transient ||
				m.PreviousTown != s.Position.Town || uint32(m.PreviousArea) != s.Position.Area {
				return nil, fmt.Errorf("invalid destiny III transfer origin")
			}
			if !inside || m.Town != catalog.Destiny3Town && !m.IsCurrentAreaSentinel() {
				var packets []world.Packet
				switch {
				case !inside && s.Position.Town == 38 && s.Position.Area == 1 && m.Area == 0:
					area := s.Catalog.Areas[catalog.AreaKey(catalog.Destiny3Town, 0)]
					x, y, ok := area.Destiny3Landing()
					if !ok {
						return nil, fmt.Errorf("missing destiny III arrival")
					}
					origin := s.Position
					next := characters.Position{Town: area.Town, Area: area.Area, X: x, Y: y, Return: &origin}
					if err = s.Validate(next); err != nil {
						return nil, err
					}
					s.Position = next
					packets = s.Placement()
				case inside && m.Town == 38 && m.Area == 1:
					packets, err = previousEventTown(d3, road, s, nil)
					if err != nil {
						return nil, err
					}
				default:
					return nil, fmt.Errorf("invalid destiny III transfer")
				}
				return append([]world.Packet{{Name: "destiny3_town_transfer", Kind: 1, ID: 36, Body: []byte{1}}}, packets...), nil
			}
		}
	}
	if !inside {
		return handleRoadTown(road, s, id, body)
	}
	// The event town explicitly opts out of both save points and pretown info.
	visit := *s
	visit.Transient = true
	packets, err := visit.Handle(id, body)
	if err == nil {
		s.Position = visit.Position
	}
	return packets, err
}
