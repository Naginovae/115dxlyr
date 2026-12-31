package main

import (
	"context"
	"fmt"
	"slices"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func installRoadTown(a *pvf.Archive, w *catalog.WorldCatalog, q *catalog.QuestCatalog) error {
	return catalog.InstallPrimevalRoadTown(a, w, q)
}

func roadTownEvents(road *catalog.PrimevalRoad, events []uint16) []uint16 {
	if road != nil && !slices.Contains(events, uint16(catalog.PrimevalRoadEvent)) {
		events = append(events, catalog.PrimevalRoadEvent)
	}
	return events
}

// The entrance is an NPC action, not a static Seria portal or an unrestricted
// world-map destination. Only a completed intro quest replaces the gem NPC.
func enterRoadTown(s *world.Session) ([]world.Packet, error) {
	if s.Transient || s.Store == nil || s.Catalog == nil || s.Role.ID <= 0 || s.Position.Town != 38 || s.Position.Area != 1 {
		return nil, fmt.Errorf("primeval road requires the Seria room")
	}
	area := s.Catalog.Areas[catalog.AreaKey(catalog.PrimevalRoadTown, 0)]
	x, y, ok := area.PrimevalRoadLanding()
	if !ok {
		return nil, fmt.Errorf("missing primeval road NPC arrival")
	}
	origin := s.Position
	next := characters.Position{Town: area.Town, Area: area.Area, X: x, Y: y, Return: &origin}
	if err := s.Validate(next); err != nil {
		return nil, err
	}
	qs, err := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(qs, func(q characters.QuestState) bool {
		return q.ID == catalog.PrimevalRoadIntro && q.Status == "completed" && q.Remaining == 0
	}) {
		return nil, fmt.Errorf("请先完成赛丽亚的任务「神秘旅客的托付之物」。")
	}
	// [disable save point] and [exclude user pretown info] keep the
	// character's saved Seria location and ordinary return anchor unchanged.
	s.Position = next
	return s.Placement(), nil
}

func previousRoadTown(road *catalog.PrimevalRoad, s *world.Session, body []byte) ([]world.Packet, error) {
	if road == nil || s.Position.Town != catalog.PrimevalRoadTown {
		return s.PreviousVillage(body)
	}
	back := s.Position.Return
	if len(body) != 0 || s.Transient || s.Catalog == nil || back == nil || back.Town != 38 || back.Area != 1 {
		return nil, fmt.Errorf("invalid primeval road origin")
	}
	if err := s.Validate(*back); err != nil {
		return nil, err
	}
	s.Position = *back
	return s.Placement(), nil
}

func handleRoadTown(road *catalog.PrimevalRoad, s *world.Session, id uint16, body []byte) ([]world.Packet, error) {
	if road == nil {
		return s.Handle(id, body)
	}
	inRoad := s.Position.Town == catalog.PrimevalRoadTown
	if id == 36 {
		move, err := gamewire.DecodeAreaChange(body)
		if err != nil {
			return nil, err
		}
		if inRoad || move.Town == catalog.PrimevalRoadTown {
			if move.PreviousTown != s.Position.Town || uint32(move.PreviousArea) != s.Position.Area {
				return nil, fmt.Errorf("stale primeval road origin")
			}
			if !inRoad || move.Town != catalog.PrimevalRoadTown && !move.IsCurrentAreaSentinel() {
				var packets []world.Packet
				switch {
				case !inRoad && move.Area == 0:
					packets, err = enterRoadTown(s)
				case inRoad && s.Position.Area == 0 && move.Town == 38 && move.Area == 1:
					packets, err = previousRoadTown(road, s, nil)
				default:
					return nil, fmt.Errorf("invalid primeval road transfer")
				}
				if err != nil {
					return nil, err
				}
				return append([]world.Packet{{Name: "primeval_road_transfer", Kind: 1, ID: 36, Body: []byte{1}}}, packets...), nil
			}
		}
	}
	if !inRoad {
		return s.Handle(id, body)
	}
	// Use ordinary walkability/reciprocal portal validation. Suppress saving
	// on this operation only: the active channel must stay an ordinary one.
	visit := *s
	visit.Transient = true
	packets, err := visit.Handle(id, body)
	if err == nil {
		s.Position = visit.Position
	}
	return packets, err
}
