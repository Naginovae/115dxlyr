package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"golang.org/x/text/encoding/unicode"
)

// Keep the original indexed hits and mode lists separate from these weaker
// clues. A name in a string table can exist without any playable content.
type entryReport struct {
	catalog.CNEntrySources
	Judgment               *judgmentReport `json:",omitempty"`
	PrimevalRoadCandidates []roadCandidate
}

// A raid-list entry alone does not prove that the create dialog can start a
// battle. Keep incomplete exports inspectable and identify the missing data.
type judgmentReport struct {
	DataError                               string `json:",omitempty"`
	Channel, MinimumFame, Home, Field       uint32
	Dungeons, Rooms, Monsters, BossHPGroups int
	Objects, Locations, Cards               int
	BiddingRecipe                           uint32
	Unindexed                               []uint32 `json:",omitempty"`
	PhasePresets                            [3]uint32
}

func inspectJudgment(a *pvf.Archive, modes map[uint32][]string) *judgmentReport {
	for _, names := range modes {
		if !slices.Contains(names, "heroes") {
			continue
		}
		j, err := catalog.ImportMichaelaJudgment(a)
		if err != nil {
			return &judgmentReport{DataError: err.Error()}
		}
		r := &judgmentReport{
			Channel: j.Channel, MinimumFame: j.MinimumFame, Home: j.Home, Field: j.Field,
			Dungeons: len(j.Dungeons), BossHPGroups: len(j.BossHP), Objects: len(j.Objects),
			Locations: len(j.Locations), Cards: len(j.Cards), BiddingRecipe: j.Bidding.Recipe,
			Unindexed: j.Unindexed, PhasePresets: j.PhasePresets,
		}
		for _, dungeon := range j.Dungeons {
			r.Rooms += len(dungeon.Rooms)
			for _, room := range dungeon.Rooms {
				r.Monsters += len(room.Monsters)
			}
		}
		return r
	}
	return nil
}

type roadCandidate struct {
	Source    string
	Path      string
	Match     string
	Reference string   `json:",omitempty"`
	IDs       []uint32 `json:",omitempty"`
}

var roadNames = []string{
	"太初之路", "扭曲的调律之边界", "神秘旅客的托付之物", "调律之摇篮",
	"调律残影奥尔特尔", "调律残影之奥尔特然",
}

var roadPathPattern = regexp.MustCompile(`primeval[-_ .]*road|road[-_ .]*to[-_ .]*(?:the[-_ .]*)?primeval|rift[-_ .]*of[-_ .]*boundary`)
var stringReference = regexp.MustCompile(`<[0-9]+::[^<>\x00]+>`)

func roadText(s string) string {
	for _, term := range roadNames {
		if strings.Contains(s, term) {
			switch strings.ToLower(path.Ext(strings.TrimSpace(s))) {
			case ".img", ".npk", ".ani", ".png", ".jpg", ".dds", ".ogg", ".wav":
				return ""
			}
			return term
		}
	}
	return ""
}

func roadPath(s string) string {
	if term := roadText(s); term != "" {
		return term
	}
	// Most item paths are numbered. Avoid running a regular expression on
	// every path in both the multi-hundred-thousand-row index and scripts.
	s = strings.ToLower(s)
	if !strings.Contains(s, "primeval") && !strings.Contains(s, "boundary") {
		return ""
	}
	return roadPathPattern.FindString(s)
}

func gameplayPath(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".evt", ".evn", ".qst", ".npc", ".dgn", ".twn", ".map", ".mob", ".stk", ".equ",
		".cos", ".etc", ".ctp", ".obj", ".act", ".shp", ".wdm", ".tbl":
		return true
	}
	return false
}

type roadScan struct {
	candidates []roadCandidate
	refs       map[string]string
	checkText  []string
}

func (s *roadScan) artifact(name string, data []byte) error {
	kind, p, _ := strings.Cut(name, ":")
	switch kind {
	case "cn115-strings-v1":
		// Localized names in the standard cache are JSON with \u escapes.
		var values map[string]string
		if err := json.Unmarshal(data, &values); err != nil {
			return err
		}
		for key, value := range values {
			if term := roadText(value); term != "" {
				ref := "<" + p + "::" + key + ">"
				s.refs[ref] = term
				s.candidates = append(s.candidates, roadCandidate{Source: name, Match: term, Reference: ref})
			}
		}
	case "cn115-catalog-v2":
		if !strings.HasPrefix(p, "activities-") {
			break
		}
		var catalog struct {
			Activities []struct {
				ID               uint32
				Path, Name, Code string
			}
		}
		if err := json.Unmarshal(data, &catalog); err != nil {
			return err
		}
		for _, event := range catalog.Activities {
			if event.Path != "" && !gameplayPath(event.Path) {
				continue
			}
			if term := cmp.Or(roadPath(event.Path), roadPath(event.Code), roadText(event.Name)); term != "" {
				s.candidates = append(s.candidates, roadCandidate{Source: name, Path: event.Path, Match: term, IDs: []uint32{event.ID}})
			}
		}
	case "text-v1", "raw-v1", "compiled-table-raw-v1":
		if gameplayPath(p) {
			if term := roadPath(p); term != "" {
				s.candidates = append(s.candidates, roadCandidate{Source: kind, Path: p, Match: term})
			}
		}
		if kind == "text-v1" && (gameplayPath(p) || strings.HasSuffix(p, ".str")) {
			for _, term := range roadNames {
				raw, err := unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM).NewEncoder().String(term)
				if err != nil {
					return err
				}
				if bytes.Contains(data, []byte(raw)) || bytes.Contains(data, []byte(term)) {
					s.candidates = append(s.candidates, roadCandidate{Source: kind, Path: p, Match: term})
				}
			}
		}
	}
	return nil
}

func (s *roadScan) visit(table, name string, data []byte) error {
	if table == "artifacts" {
		if err := s.artifact(name, data); err != nil {
			return fmt.Errorf("artifact %q: %w", name, err)
		}
		return nil
	}
	if !gameplayPath(name) {
		return nil
	}
	// Only retain paths while the cache cursor is open. Decode shortlisted
	// rows afterwards to exclude visual assets and verify real string cells.
	if term := roadPath(name); term != "" {
		s.candidates = append(s.candidates, roadCandidate{Source: table, Path: name, Match: term})
	}
	for _, term := range roadNames {
		if bytes.Contains(data, []byte(term)) {
			s.checkText = append(s.checkText, name)
			return nil
		}
	}
	if len(s.refs) != 0 && bytes.Contains(data, []byte("::")) {
		for _, ref := range stringReference.FindAll(data, -1) {
			if s.refs[string(ref)] != "" {
				s.checkText = append(s.checkText, name)
				break
			}
		}
	}
	return nil
}

func (s *roadScan) resolveText(a *pvf.Archive) error {
	for _, name := range s.checkText {
		tokens, err := a.Tokens(name)
		if err != nil {
			return err
		}
		for _, t := range tokens {
			if term := roadText(t.Text); term != "" {
				s.candidates = append(s.candidates, roadCandidate{Source: "scripts", Path: name, Match: term})
			}
			if term := s.refs[t.Reference]; term != "" {
				s.candidates = append(s.candidates, roadCandidate{Source: "scripts", Path: name, Match: term, Reference: t.Reference})
			}
		}
	}
	return nil
}

func inspectEntries(filename string) (entryReport, error) {
	var out entryReport
	a, err := pvf.OpenInspectionCache(filename)
	if err != nil {
		return out, err
	}
	defer a.Close()
	out.CNEntrySources, err = catalog.InspectCNEntries(a)
	if err != nil {
		return out, err
	}
	out.Judgment = inspectJudgment(a, out.MichaelaChannelModes)
	scan := roadScan{candidates: []roadCandidate{}, refs: map[string]string{}}
	if err := a.VisitCacheEntries(scan.visit); err != nil {
		return out, err
	}
	if err := scan.resolveText(a); err != nil {
		return out, err
	}
	// Match numbered scripts back to their original IDs. Keep references
	// to absent files as index evidence only.
	normalize := func(p string) string { return strings.ToLower(strings.ReplaceAll(p, "\\", "/")) }
	rows := map[string][]int{}
	for i, hit := range scan.candidates {
		if hit.Source == "scripts" {
			k := normalize(hit.Path)
			rows[k] = append(rows[k], i)
		}
	}
	for group := range out.PrimevalRoad {
		list := "list/" + group + ".lst"
		tokens, err := a.Tokens(list)
		if err != nil {
			return out, err
		}
		index, err := catalog.IndexedPaths(tokens)
		if err != nil {
			return out, err
		}
		for id, p := range index {
			if ix := rows[normalize(p)]; len(ix) != 0 {
				for _, i := range ix {
					hit := &scan.candidates[i]
					hit.IDs = append(hit.IDs, id)
				}
			} else if term := roadPath(p); term != "" && gameplayPath(p) {
				scan.candidates = append(scan.candidates, roadCandidate{Source: list, Path: p, Match: term, IDs: []uint32{id}})
			}
		}
	}
	for _, hit := range scan.candidates {
		slices.Sort(hit.IDs)
	}
	compare := func(a, b roadCandidate) int {
		return cmp.Or(strings.Compare(a.Source, b.Source), strings.Compare(a.Path, b.Path), strings.Compare(a.Match, b.Match), strings.Compare(a.Reference, b.Reference), slices.Compare(a.IDs, b.IDs))
	}
	slices.SortFunc(scan.candidates, compare)
	out.PrimevalRoadCandidates = slices.CompactFunc(scan.candidates, func(a, b roadCandidate) bool { return compare(a, b) == 0 })
	return out, nil
}
