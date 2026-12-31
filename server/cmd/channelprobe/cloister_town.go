package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/world"
)

func loadCloister(dir string, w *catalog.WorldCatalog, q *catalog.QuestCatalog, store *characters.Store) (*catalog.Cloister, error) {
	path := filepath.Join(dir, "cloister-56715.db")
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, nil
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	if !q.Quests[catalog.PrimevalRoadMaterialQuest].RoadSeeking567() {
		return nil, fmt.Errorf("nightmare cloister requires CN 56.7.15")
	}
	c, err := catalog.InstallCloister(a, w, q)
	if err != nil {
		return nil, err
	}
	if err = store.EnableCloisterQuests(q); err != nil {
		return nil, err
	}
	return c, store.OpenCloister()
}

func cloisterEvents(ids []uint16) []uint16 {
	out := slices.Clone(ids)
	for _, id := range []uint16{catalog.CloisterMainEvent, catalog.CloisterBookEvent} {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

func checkCloisterBook(s *world.Session) error {
	if s == nil || s.Store == nil || s.Catalog == nil || s.Role.ID <= 0 || s.Transient || s.Role.Level < 110 || s.Role.Mode == characters.CharacterModeOdyssey {
		return fmt.Errorf("请使用110级以上普通角色进入噩梦回廊。")
	}
	if _, ok := s.Catalog.Areas[catalog.AreaKey(catalog.CloisterTown, 0)]; !ok {
		return fmt.Errorf("噩梦回廊未开放。")
	}
	states, err := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if err != nil {
		return err
	}
	for _, q := range states {
		if q.ID == catalog.CloisterIntro && q.Status == "completed" {
			return nil
		}
	}
	return fmt.Errorf("请先在赛丽亚房间完成「收录噩梦之书」。")
}

// Do not replace the role's saved town or lose Seria's own return position.
func handleCloisterTown(s *world.Session, id uint16, body []byte) ([]world.Packet, error) {
	inside := s.Position.Town == catalog.CloisterTown
	if s.Transient || s.Catalog == nil || s.Store == nil {
		return nil, fmt.Errorf("invalid cloister transfer state")
	}
	if id == 36 {
		m, err := gamewire.DecodeAreaChange(body)
		if err != nil {
			return nil, err
		}
		if m.PreviousTown != s.Position.Town || uint32(m.PreviousArea) != s.Position.Area {
			return nil, fmt.Errorf("invalid cloister transfer origin")
		}
		if !inside || m.Town != catalog.CloisterTown && !m.IsCurrentAreaSentinel() {
			switch {
			case !inside && m.Town == catalog.CloisterTown && m.Area == 0 && s.Position.Town == 38 && s.Position.Area == 1:
				if err = checkCloisterBook(s); err != nil {
					return nil, err
				}
				origin := s.Position
				next := characters.Position{Town: catalog.CloisterTown, Area: 0, X: 780, Y: 300, Return: &origin}
				if err = s.Validate(next); err != nil {
					return nil, err
				}
				s.Position = next
			case inside && m.Town == 38 && m.Area == 1:
				if _, err = previousEventTown(false, nil, s, nil); err != nil {
					return nil, err
				}
			default:
				return nil, fmt.Errorf("invalid cloister transfer")
			}
			return append([]world.Packet{{Name: "cloister_town_transfer", Kind: 1, ID: 36, Body: []byte{1}}}, s.Placement()...), nil
		}
	}
	if !inside {
		return nil, fmt.Errorf("not in the library")
	}
	visit := *s
	visit.Transient = true
	packets, err := visit.Handle(id, body)
	if err == nil {
		s.Position = visit.Position
	}
	return packets, err
}
