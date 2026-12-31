package characters

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
)

// Store the two independently replaceable collections per character/page.
// Derive available VP from the selected options, never from the request.
const skillOptionsTable = `CREATE TABLE IF NOT EXISTS skill_options(
	character_id INTEGER NOT NULL REFERENCES characters(id),
	tree INTEGER NOT NULL CHECK(tree IN (0,1)),
	source TEXT NOT NULL,
	enhancement BLOB NOT NULL CHECK(length(enhancement)=21),
	evolution BLOB NOT NULL CHECK(length(evolution)=40),
	PRIMARY KEY(character_id,tree))`

const evolutionBudget = 5

func (s *Store) EnableSkillEnhancement567()       { s.skillEnhancement567 = true }
func (s *Store) SkillEnhancement567Enabled() bool { return s.skillEnhancement567 }

type SkillOptions struct {
	Points      uint32
	Enhancement []byte
	Evolution   []byte
}

func emptyChoice(row []byte) {
	clear(row)
	row[2] = 3
	if len(row) == 7 {
		row[6] = 2
	} else {
		row[7] = 1
	}
}

func emptySkillOptions() SkillOptions {
	o := SkillOptions{Points: evolutionBudget, Enhancement: make([]byte, 21), Evolution: make([]byte, 40)}
	for i := 0; i < 21; i += 7 {
		emptyChoice(o.Enhancement[i : i+7])
	}
	for i := 0; i < 40; i += 8 {
		emptyChoice(o.Evolution[i : i+8])
	}
	return o
}

type skillOptionsReader interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readSkillOptions(ctx context.Context, db skillOptionsReader, role int64, source string) ([2]SkillOptions, error) {
	pages := [2]SkillOptions{emptySkillOptions(), emptySkillOptions()}
	rows, err := db.QueryContext(ctx, "SELECT tree,source,enhancement,evolution FROM skill_options WHERE character_id=?", role)
	if err != nil {
		return pages, err
	}
	defer rows.Close()
	for rows.Next() {
		var tree byte
		var src string
		var en, ev []byte
		if err = rows.Scan(&tree, &src, &en, &ev); err != nil {
			return pages, err
		}
		if tree > 1 || src != source || len(en) != 21 || len(ev) != 40 {
			return pages, fmt.Errorf("invalid stored skill customization or source")
		}
		pages[tree].Enhancement, pages[tree].Evolution = en, ev
		for i := 0; i < len(ev); i += 8 {
			if id, choice := binary.LittleEndian.Uint16(ev[i:]), binary.LittleEndian.Uint32(ev[i+2:]); id != 0 && (choice == 1 || choice == 2) {
				pages[tree].Points--
			}
		}
	}
	return pages, rows.Err()
}

func (s *Store) LoadSkillOptions(ctx context.Context, r Role, source string) ([2]SkillOptions, error) {
	// The candidate stage is also used when preparing the third awakening
	// packet before committing the upgrade.
	if r.Awakening != 3 {
		return [2]SkillOptions{}, nil
	}
	return readSkillOptions(ctx, s.db, r.ID, source)
}

// If a learned skill is removed, drop its existing selection too. A new
// selection must refer to a skill owned after the entire batch is applied.
func validateSkillChoices(old, submitted []byte, width int, p catalog.Profession, growth, level byte, levels map[uint16]byte, allowThird bool) ([]byte, error) {
	data := bytes.Clone(old)
	if submitted != nil {
		if len(submitted) != len(data) {
			return nil, fmt.Errorf("incomplete skill choice list")
		}
		copy(data, submitted)
	}
	seen := map[uint16]bool{}
	for i := 0; i < len(data); i += width {
		row := data[i : i+width]
		id := binary.LittleEndian.Uint16(row)
		choice := binary.LittleEndian.Uint32(row[2:])
		// 56.7 C29 uses (skill,3,0) for a real breakthrough, while
		// (0,3,2) still denotes an empty slot. Evolution has only two choices.
		third := allowThird && width == 7 && id != 0 && choice == 3 && row[6] == 0
		active := choice == 1 || choice == 2 || third
		if choice > 3 || row[6] > 2 || width == 8 && row[7] > 1 || id == 0 && active || id != 0 && seen[id] {
			return nil, fmt.Errorf("invalid or repeated skill option %d", id)
		}
		if id != 0 {
			seen[id] = true
		}
		if id == 0 || !active {
			emptyChoice(row)
			continue
		}
		if levels[id] == 0 {
			if submitted != nil {
				return nil, fmt.Errorf("skill %d is not learned on this page", id)
			}
			emptyChoice(row)
			continue
		}
		if third && !p.HasThirdEnhancement567(id, growth, level) ||
			!third && !p.HasSkillVariation(id, growth, level, width == 7, choice) {
			return nil, fmt.Errorf("skill %d does not support choice %d (width %d)", id, choice, width)
		}
	}
	return data, nil
}

// This runs in the same transaction as learned ranks and shared SP.
func (s *Store) applySkillOptions(ctx context.Context, tx *sql.Tx, role int64, request SkillPurchase, p catalog.Profession, growth, level, stage byte, levels map[uint16]byte, source string) error {
	submitted := request.Enhancement != nil || request.Evolution != nil
	if !submitted {
		dropped := false
		for _, change := range request.Changes {
			if change.Decrease && levels[change.ID] == 0 {
				dropped = true
				break
			}
		}
		if !dropped {
			return nil
		}
	}
	if stage != 3 {
		if submitted {
			return fmt.Errorf("skill customization requires third awakening")
		}
		return nil
	}
	if request.Tree > 1 || source == "" {
		return fmt.Errorf("invalid skill page or source")
	}
	pages, err := readSkillOptions(ctx, tx, role, source)
	if err != nil {
		return err
	}
	prev := pages[request.Tree]
	en, err := validateSkillChoices(prev.Enhancement, request.Enhancement, 7, p, growth, level, levels, s.skillEnhancement567)
	if err != nil {
		return err
	}
	ev, err := validateSkillChoices(prev.Evolution, request.Evolution, 8, p, growth, level, levels, false)
	if err != nil {
		return err
	}
	if bytes.Equal(en, prev.Enhancement) && bytes.Equal(ev, prev.Evolution) {
		return nil
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO skill_options(character_id,tree,source,enhancement,evolution) VALUES(?,?,?,?,?)
		ON CONFLICT(character_id,tree) DO UPDATE SET enhancement=excluded.enhancement,evolution=excluded.evolution
		WHERE skill_options.source=excluded.source`, role, request.Tree, source, en, ev)
	return err
}
