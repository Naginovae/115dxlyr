package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type fameKey struct {
	name  string
	index int32
}

// Only the [info] groups are direct (table name, index) lookups.
// The later upgrade formulas contain other [type] and [table] tags.
func parseFameTables(tokens []pvf.Token) (map[fameKey]uint32, error) {
	values := make(map[fameKey]uint32)
	for i := 0; i < len(tokens); i++ {
		if tokens[i].Type != 3 || tokens[i].Text != "[info]" {
			continue
		}
		if i+5 >= len(tokens) || tokens[i+1].Type != 3 || tokens[i+1].Text != "[type]" || tokens[i+2].Type != 6 || tokens[i+2].Text == "" || tokens[i+3].Type != 3 || tokens[i+3].Text != "[table]" {
			return nil, fmt.Errorf("invalid fame info at %d", i)
		}
		name := tokens[i+2].Text
		i += 4
		for i < len(tokens) && tokens[i].Type != 3 {
			if i+1 >= len(tokens) || tokens[i].Type != 0 || tokens[i+1].Type != 0 || tokens[i].Value < 0 || tokens[i+1].Value < 0 {
				return nil, fmt.Errorf("invalid fame row for %q", name)
			}
			key := fameKey{name, tokens[i].Value}
			// CN re-declares artifact rows 200..203. Later definitions
			// replace earlier ones and must never be summed.
			values[key] = uint32(tokens[i+1].Value)
			i += 2
		}
		if i+1 >= len(tokens) || tokens[i].Text != "[/table]" || tokens[i+1].Text != "[/info]" {
			return nil, fmt.Errorf("unterminated fame table %q", name)
		}
		i++
	}
	return values, nil
}

func (l *PVFEquipmentLookup) fameValue(key fameKey) (uint32, error) {
	if l == nil || l.archive == nil {
		return 0, fmt.Errorf("missing fame table for %v", key)
	}
	l.fameOnce.Do(func() {
		tokens, err := l.archive.Tokens("etc/famevalueinfo.etc")
		if err != nil {
			l.fameError = err
			return
		}
		l.fameTable, l.fameError = parseFameTables(tokens)
	})
	if l.fameError != nil {
		return 0, l.fameError
	}
	v, ok := l.fameTable[key]
	if !ok {
		return 0, fmt.Errorf("missing fame value for %v", key)
	}
	return v, nil
}

// BaseFame resolves self-contained equipment without an archive.
func BaseFame(s Script) (uint32, error) {
	return equipmentBaseFame(s, nil)
}

// Direct, unique-option and table values are alternative bases. Apply
// the signed flat adjustment once. Skip level-conditioned alternatives.
func equipmentBaseFame(s Script, resolve func(fameKey) (uint32, error)) (uint32, error) {
	var value, unique, extra int32
	var key fameKey
	var found, hasUnique, hasExtra, inLevel bool
	for i, cell := range s.Cells {
		if cell.Type != 3 {
			continue
		}
		switch cell.Text {
		case "[level section ability]":
			inLevel = true
		case "[/level section ability]":
			inLevel = false
		case "[fame value exclusion]":
			if !inLevel {
				return 0, nil
			}
		case "[fame table]":
			if inLevel {
				continue
			}
			if i+2 >= len(s.Cells) || s.Cells[i+1].Type != 6 || s.Cells[i+1].Text == "" || s.Cells[i+2].Type != 0 || s.Cells[i+2].Value < 0 ||
				(i+3 < len(s.Cells) && s.Cells[i+3].Type != 3) {
				return 0, fmt.Errorf("invalid fame table reference in %s", s.Path)
			}
			key = fameKey{s.Cells[i+1].Text, s.Cells[i+2].Value}
		case "[fame value]", "[unique option fame value]", "[add fame value]":
			if inLevel {
				continue
			}
			dst, seen := &value, &found
			switch cell.Text {
			case "[unique option fame value]":
				dst, seen = &unique, &hasUnique
			case "[add fame value]":
				dst, seen = &extra, &hasExtra
			}
			if *seen || i+1 >= len(s.Cells) || s.Cells[i+1].Type != 0 || (s.Cells[i+1].Value < 0 && cell.Text != "[add fame value]") ||
				(i+2 < len(s.Cells) && s.Cells[i+2].Type != 3) {
				return 0, fmt.Errorf("invalid %s in %s", cell.Text, s.Path)
			}
			*dst, *seen = s.Cells[i+1].Value, true
		}
	}
	if value == 0 {
		value = unique
	}
	if value == 0 && key.name != "" {
		if resolve == nil {
			return 0, fmt.Errorf("unresolved fame table in %s", s.Path)
		}
		v, err := resolve(key)
		if err != nil {
			return 0, err
		}
		value = int32(v)
	}
	return uint32(max(0, int64(value)+int64(extra))), nil
}

// EquipmentFame uses the retained script when possible. Equipment outside
// the gameplay drop and reward subset can be resolved from the same archive.
func (g Gameplay) EquipmentFame(id uint32, lookup *PVFEquipmentLookup) (uint32, error) {
	item, ok := g.Items[id]
	if ok && item.Stackable {
		return 0, nil
	}
	if lookup != nil && g.Source.Checksum != "" && lookup.archive.Snapshot().Checksum != g.Source.Checksum {
		return 0, fmt.Errorf("equipment fame source mismatch for %d", id)
	}
	if !ok || len(item.Source.Cells) == 0 {
		item, ok = lookup.Item(id)
		if !ok {
			return 0, fmt.Errorf("equipment fame script missing for %d", id)
		}
	}
	return equipmentBaseFame(item.Source, lookup.fameValue)
}
