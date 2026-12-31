package characters

import (
	"context"
	"database/sql"
	"dnflocal/internal/catalog"
	"encoding/json"
	"fmt"
)

type TutorialResult struct {
	Level   byte
	Total   uint64
	Granted uint64
}

// FinishTutorial commits the first-town landing and progression as one save.
func (s *Store) FinishTutorial(ctx context.Context, role int64, g *catalog.Gameplay, landing Position) (TutorialResult, error) {
	return s.settleTutorial(ctx, role, g, &landing, false)
}

// RestoreTutorialExperience repairs saves written before the first-town XP
// grant existed. Never move a returning character or graduate a pending one.
func (s *Store) RestoreTutorialExperience(ctx context.Context, role int64, g *catalog.Gameplay) (TutorialResult, error) {
	return s.settleTutorial(ctx, role, g, nil, false)
}

// A nil landing can repair only an already completed tutorial. 56.7 gives
// both paths the same tutorial floor. Subsequent Odyssey levels come from nodes.
func (s *Store) TutorialArrival567(ctx context.Context, role int64, g *catalog.Gameplay, landing *Position) (TutorialResult, error) {
	return s.settleTutorial(ctx, role, g, landing, true)
}

func (s *Store) settleTutorial(ctx context.Context, role int64, g *catalog.Gameplay, landing *Position, current bool) (TutorialResult, error) {
	var result TutorialResult
	if g == nil || g.Source.Checksum == "" {
		return result, fmt.Errorf("missing tutorial gameplay source")
	}
	source := g.Source.Checksum
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	var raw, options []byte
	err = tx.QueryRowContext(ctx, `SELECT i.state_json, c.options, c.level, coalesce(x.total,0)
		FROM characters c JOIN character_initial_state i ON i.character_id=c.id
		LEFT JOIN experience x ON x.character_id=c.id
		WHERE c.id=? AND i.source_sha256=?`, role, source).Scan(&raw, &options, &result.Level, &result.Total)
	if err != nil {
		return result, err
	}
	var state InitialState
	if err = json.Unmarshal(raw, &state); err != nil {
		return result, err
	}
	if state.Source != source {
		return result, fmt.Errorf("tutorial source mismatch")
	}
	switch state.BirthStage {
	case "pending":
		if landing == nil {
			return result, fmt.Errorf("cannot restore an unfinished tutorial")
		}
		if err = saveTutorialLanding(ctx, tx, role, state, *landing); err != nil {
			return result, err
		}
	case "complete":
		// Repeated returns cannot overwrite a later town position.
	default:
		return result, fmt.Errorf("invalid tutorial stage %q", state.BirthStage)
	}
	// The old UPDATE silently missed scripted introductions without a room row.
	// A completed initial state is durable evidence for that case. Never replace
	// a progress record owned by another source.
	res, err := tx.ExecContext(ctx, `INSERT INTO tutorial_progress(character_id,source,room,complete) VALUES(?,?,1,1)
		ON CONFLICT(character_id) DO UPDATE SET complete=1 WHERE tutorial_progress.source=excluded.source`, role, source)
	if err != nil {
		return result, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return result, err
	} else if n != 1 {
		return result, fmt.Errorf("tutorial progress source mismatch for role %d", role)
	}
	// The first ordinary quest requires level 2. Combat and settlement may
	// already have awarded part or all of that total. Odyssey owns its levels.
	if (current || CharacterMode(options) == CharacterModeOrdinary) && result.Level < 2 {
		target := g.ExperienceForLevel(2)
		if target == 0 || g.Level(target) != 2 {
			return result, fmt.Errorf("invalid tutorial level 2 threshold")
		}
		if result.Total < target {
			delta := target - result.Total
			key := fmt.Sprintf("tutorial-level:%s:%d:2", source, role)
			total, applied, err := addExperienceTx(ctx, tx, role, key, delta, g.Level)
			if err != nil {
				return result, err
			}
			if !applied {
				return result, fmt.Errorf("tutorial experience event conflicts with stored total")
			}
			result.Total, result.Granted = total, delta
		} else if _, err = tx.ExecContext(ctx, "UPDATE characters SET level=? WHERE id=?", g.Level(result.Total), role); err != nil {
			return result, err
		}
		result.Level = g.Level(result.Total)
	}
	if err := tx.Commit(); err != nil {
		return TutorialResult{}, err
	}
	return result, nil
}

func saveTutorialLanding(ctx context.Context, tx *sql.Tx, role int64, state InitialState, p Position) error {
	state.BirthStage = "complete"
	b, err := json.Marshal(state)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE character_initial_state SET state_json=? WHERE character_id=?", string(b), role); err != nil {
		return err
	}
	b, err = json.Marshal(p)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO world_positions(character_id,source,position) VALUES(?,?,?)
		ON CONFLICT(character_id) DO UPDATE SET position=excluded.position WHERE world_positions.source=excluded.source`, role, state.Source, string(b))
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return fmt.Errorf("tutorial landing source mismatch for role %d", role)
	}
	return nil
}
