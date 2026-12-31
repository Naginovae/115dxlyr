package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
)

// Collect timed IDs before removing deadline metadata. A zero item-state
// field can cause clients to fall back to a deadline embedded in their own
// script. Only timed templates need an explicit renewed period on the wire.
func itemPeriods(a *pvf.Archive) ([]uint32, error) {
	var ids []uint32
	for _, list := range []string{"list/stackable.lst", "list/equipment.lst"} {
		raw, err := a.Tokens(list)
		if err != nil {
			return nil, err
		}
		paths, err := catalog.IndexedPaths(raw)
		if err != nil {
			return nil, err
		}
		for id, name := range paths {
			cells, err := a.Tokens(name)
			if err != nil {
				return nil, fmt.Errorf("timed item %d: %w", id, err)
			}
			for _, cell := range cells {
				if cell.Type == 3 && (pvf.IsItemExpiryTag(cell.Text) || cell.Text == "[period]") {
					ids = append(ids, id)
					break
				}
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, nil
}

// The two external-start maps are missing from tutorialflow.etc. V5
// identifies the rooms but omits the jobs. Reuse the server's existing
// legacy selectors only after verifying the external starts and all rooms.
func addCachedLegacyTutorials(a *pvf.Archive, c *catalog.Starter, d *catalog.Dungeons) error {
	raw, err := a.CachedRule("tutorial-v5-external-start")
	if errors.Is(err, pvf.ErrFileNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	var ref struct {
		Dungeons []struct {
			Dungeon uint32
			Script  string
			Rooms   []struct {
				Map  uint32
				X, Y byte
				Boss bool
			}
		}
	}
	if err := json.Unmarshal(raw, &ref); err != nil {
		return err
	}
	start := len(d.Dungeons)
	if err := catalog.ImportLegacyTutorials(a, c, d); err != nil {
		return err
	}
	for _, maze := range d.Dungeons[start:] {
		matches := 0
		for _, spec := range ref.Dungeons {
			if spec.Dungeon != maze.ID {
				continue
			}
			if !strings.EqualFold(filepath.ToSlash(maze.Source.Path), spec.Script) || len(spec.Rooms) != len(maze.Rooms) {
				return fmt.Errorf("tutorial %d source mismatch", maze.ID)
			}
			for i, r := range maze.Rooms {
				pos := [2]byte{r.X, r.Y}
				row := spec.Rooms[i]
				if r.ID != row.Map || r.X != row.X || r.Y != row.Y || (i == 0 && pos != maze.Start) || row.Boss != (pos == maze.Boss) {
					return fmt.Errorf("tutorial %d room %d mismatch", maze.ID, i)
				}
			}
			matches++
		}
		if matches != 1 {
			return fmt.Errorf("tutorial %d has %d matches in v5", maze.ID, matches)
		}
	}
	return nil
}

// A matching map or a recognized objective does not guarantee a complete
// playthrough. Report these independently of the quest definition count.
type coverage struct {
	Definitions  int                 `json:"definitions"`
	Recognized   int                 `json:"recognized_objectives"`
	Unrecognized map[string][]uint32 `json:"unrecognized_objectives_by_kind"`
	Story        int                 `json:"story_mazes"`
	Ordinary     int                 `json:"ordinary_mazes"`
	EpicClear    int                 `json:"epic_clear_map_objectives"`
	Matched      int                 `json:"matched_epic_clear_maps"`
	Missing      []uint32            `json:"missing_epic_clear_map_quest_ids"`
}

func questCoverage(q catalog.QuestCatalog, d catalog.Dungeons, maxLevel uint32) coverage {
	r := coverage{Definitions: len(q.Quests), Unrecognized: map[string][]uint32{}}
	matched := map[uint32]bool{}
	for _, maze := range d.Dungeons {
		if maze.QuestID == 0 {
			r.Ordinary++
			continue
		}
		r.Story++
		id := uint32(maze.QuestID)
		def := q.Quests[id]
		if def.Kind != "[clear map]" || !quest.ObjectiveSupported(def) {
			continue
		}
		target := uint32(def.ObjectiveCells[0].Value)
		for _, room := range maze.Rooms {
			if room.ID == target {
				matched[id] = true
			}
			for _, layer := range room.LayerRooms {
				if layer.ID == target {
					matched[id] = true
				}
			}
		}
	}
	for id, def := range q.Quests {
		if quest.ObjectiveSupported(def) {
			r.Recognized++
		} else {
			r.Unrecognized[def.Kind] = append(r.Unrecognized[def.Kind], id)
		}
		if def.MinimumLevel <= maxLevel && def.Grade == "[epic]" && def.Kind == "[clear map]" {
			r.EpicClear++
			if matched[id] {
				r.Matched++
			} else {
				r.Missing = append(r.Missing, id)
			}
		}
	}
	for _, ids := range r.Unrecognized {
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	sort.Slice(r.Missing, func(i, j int) bool { return r.Missing[i] < r.Missing[j] })
	return r
}

func extendMazes(a *pvf.Archive, quests catalog.QuestCatalog, story catalog.Dungeons, pending []string) (catalog.Dungeons, []string) {
	candidates, extra, err := ordinarySources(a, story)
	if err != nil {
		panic(err)
	}
	pending = append(pending, extra...)
	ordinary, skipped, err := catalog.ImportOrdinaryMazes(a, candidates)
	if err != nil {
		panic(err)
	}
	pending = append(pending, skipped...)
	// Source quest definitions are held in a map. Stable ordering keeps
	// selection between multiple variants consistent between starts.
	sort.Slice(story.Dungeons, func(i, j int) bool {
		p, q := story.Dungeons[i], story.Dungeons[j]
		if p.ID != q.ID {
			return p.ID < q.ID
		}
		return p.MazeIndex < q.MazeIndex
	})
	out := catalog.Dungeons{Source: story.Source}
	for _, d := range story.Dungeons {
		one := catalog.Dungeons{Source: story.Source, Dungeons: []catalog.Dungeon{d}}
		if err := catalog.ImportAICharacters(a, &one); err != nil {
			pending = append(pending, fmt.Sprintf("quest %d AI: %v", d.QuestID, err))
			continue
		}
		if err := catalog.ImportQuestLayers(a, &one, quests); err != nil {
			pending = append(pending, fmt.Sprintf("quest %d layers: %v", d.QuestID, err))
			continue
		}
		out.Dungeons = append(out.Dungeons, one.Dungeons[0])
	}
	out.Dungeons = append(out.Dungeons, ordinary.Dungeons...)
	return out, pending
}

// Ordinary maps without an epic quest are absent from the story index.
// Use the verified CN rule only to discover additional dungeon IDs. Resolve
// rooms, monsters, rewards and entry levels from this cache's own scripts.
func ordinarySources(a *pvf.Archive, story catalog.Dungeons) (catalog.Dungeons, []string, error) {
	raw, err := a.CachedRule("adventures-v95-training-variants:verified")
	if errors.Is(err, pvf.ErrFileNotFound) {
		return story, []string{err.Error()}, nil
	}
	if err != nil {
		return story, nil, err
	}
	var index struct {
		Ordinary []struct {
			ID, Quest                                                           uint32
			Ordinary, QuestOnlyEntry, DisableDrop                               bool
			IsOdyssey, IsWeiyang, IsTrainingRoom, IsBoostUpTraining, IsPractice bool
		}
	}
	if err := json.Unmarshal(raw, &index); err != nil {
		return story, nil, err
	}
	tokens, err := a.Tokens("list/dungeon.lst")
	if err != nil {
		return story, nil, err
	}
	paths, err := catalog.IndexedPaths(tokens)
	if err != nil {
		return story, nil, err
	}
	seen := map[uint32]bool{}
	for _, d := range story.Dungeons {
		seen[d.ID] = true
	}
	out := catalog.Dungeons{Source: story.Source, Dungeons: append([]catalog.Dungeon(nil), story.Dungeons...)}
	var pending []string
	for _, row := range index.Ordinary {
		if seen[row.ID] || !row.Ordinary || row.Quest != 0 || row.QuestOnlyEntry || row.IsOdyssey || row.IsWeiyang ||
			row.IsTrainingRoom || row.IsBoostUpTraining || row.IsPractice || row.DisableDrop {
			continue
		}
		seen[row.ID] = true
		s, err := catalog.ResolveScript(a, paths[row.ID])
		if err != nil {
			pending = append(pending, fmt.Sprintf("ordinary dungeon %d: %v", row.ID, err))
			continue
		}
		out.Dungeons = append(out.Dungeons, catalog.Dungeon{ID: row.ID, Source: s})
	}
	return out, pending, nil
}

func importExperts(a *pvf.Archive) catalog.ExpertJobs {
	index, err := catalog.ResolveScript(a, "list/expertjob.lst")
	if err != nil {
		panic(err)
	}
	paths, err := catalog.IndexedPaths(index.Cells)
	if err != nil {
		panic(err)
	}
	out := catalog.ExpertJobs{Source: a.Snapshot(), Index: index, Jobs: map[byte]catalog.Script{}}
	for id, path := range paths {
		if id < 1 || id > 4 {
			panic(fmt.Errorf("unsupported expert job %d", id))
		}
		out.Jobs[byte(id)], err = catalog.ResolveScript(a, path)
		if err != nil {
			panic(err)
		}
		if _, err = out.Initial(byte(id)); err != nil {
			panic(err)
		}
	}
	return out
}
