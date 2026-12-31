package main

import (
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"fmt"
)

type tutorialReturn struct {
	characters.Position
	characters.TutorialResult
}

// finishTutorialReturn persists a normal first-tutorial completion reported
// through CMD42. Some professions (for example Gunner) send this return after
// a scripted introduction without the server-side combat completion marker
// ever being set. The shared persistence rule must therefore depend on the
// active first-tutorial return, not on one class's kill sequence. Ordinary
// story dungeons (Normal=true) never use this path.
func finishTutorialReturn(ctx context.Context, store *characters.Store, source string, s *tutorial.Session, current ...bool) (tutorialReturn, error) {
	if store == nil || s == nil || !s.Active || !s.Loaded || s.Graduated || s.Normal || s.Role == 0 {
		return tutorialReturn{}, fmt.Errorf("not a loaded first-tutorial return")
	}
	if s.Gameplay == nil || s.Gameplay.Source.Checksum != source {
		return tutorialReturn{}, fmt.Errorf("tutorial gameplay source mismatch")
	}
	route := s.Route
	position := characters.Position{Town: route.Town, Area: route.Area, X: route.X, Y: route.Y}
	var result characters.TutorialResult
	var err error
	if len(current) > 0 && current[0] {
		result, err = store.TutorialArrival567(ctx, s.Role, s.Gameplay, &position)
	} else {
		result, err = store.FinishTutorial(ctx, s.Role, s.Gameplay, position)
	}
	if err != nil {
		return tutorialReturn{}, err
	}
	s.Active = false
	s.Graduated = true
	return tutorialReturn{Position: position, TutorialResult: result}, nil
}

func tutorialExperiencePacket(ctx context.Context, s *tutorial.Session, result tutorialReturn) ([]byte, error) {
	points, err := s.Store.RemainingSkillPoints(ctx, s.Role, result.Level, *s.Gameplay)
	if err != nil {
		return nil, err
	}
	return gamewire.ExperiencePoints(result.Level, result.Total, points), nil
}
