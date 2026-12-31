package catalog

import (
	"fmt"
	"path"
	"strings"
)

// EmblemSelectionTable resolves a selector's [emblem list] tier using the
// same script archive as its box. The other two keys are job and grow type,
// not the two display coordinates sent in C160.
func (c *UpgradeTicketCatalog) EmblemSelectionTable(tier int32) (map[[2]int32][]int32, error) {
	if c == nil || c.archive == nil || tier <= 0 {
		return nil, fmt.Errorf("missing emblem selection source")
	}
	index, err := c.archive.Tokens("etc/emblem/emblemlist_chn.lst")
	if err != nil {
		return nil, err
	}
	tiers, err := ParseIndex(index)
	if err != nil {
		return nil, err
	}
	var file string
	for _, r := range tiers {
		if r.ID == uint32(tier) {
			file = r.Path
		}
	}
	if file != path.Base(file) || !strings.HasPrefix(file, "emblemlist_") || !strings.HasSuffix(file, "_chn.etc") {
		return nil, fmt.Errorf("unknown emblem selection tier %d", tier)
	}
	cells, err := c.archive.Tokens("etc/emblem/" + file)
	if err != nil {
		return nil, err
	}
	groups, err := textBlocks(cells, "group")
	if err != nil || len(groups) == 0 || tier != 4 && len(groups) != 1 {
		return nil, fmt.Errorf("invalid emblem selection groups for tier %d", tier)
	}
	jobs := map[string]int32{}
	if tier == 4 {
		// Platinum uses symbolic names in the table, numeric job IDs in
		// selectors. Read the mapping from the actual character scripts.
		raw, err := c.archive.Tokens("list/character.lst")
		if err != nil {
			return nil, err
		}
		chars, err := ParseIndex(raw)
		if err != nil {
			return nil, err
		}
		for _, r := range chars {
			chr, err := c.archive.Tokens(r.Path)
			if err != nil {
				return nil, err
			}
			job := section(chr, "[job]")
			if len(job) != 1 || job[0].Type != 6 || r.ID > 255 {
				return nil, fmt.Errorf("invalid emblem job %d", r.ID)
			}
			name := strings.Trim(job[0].Text, "[]")
			if _, exists := jobs[name]; name == "" || exists {
				return nil, fmt.Errorf("ambiguous emblem job %q", name)
			}
			jobs[name] = int32(r.ID)
		}
	}
	out := make(map[[2]int32][]int32)
	for _, g := range groups {
		var key [2]int32
		grow := section(g, "[grow type]")
		if tier == 4 {
			if len(grow) != 2 || grow[0].Type != 6 || grow[1].Type != 0 || grow[1].Value < 0 {
				return nil, fmt.Errorf("invalid platinum emblem group")
			}
			if grow[0].Text == "common" {
				continue // never substitute the all-class pool
			}
			job, ok := jobs[grow[0].Text]
			if !ok {
				return nil, fmt.Errorf("unknown platinum job %q", grow[0].Text)
			}
			key = [2]int32{job, grow[1].Value}
		} else if len(grow) != 0 {
			return nil, fmt.Errorf("unexpected emblem job requirement")
		}
		// [input item list] is a separate section used by synthesis.
		items, err := textSingleBlock(g, "item list")
		if err != nil || len(items) == 0 || out[key] != nil {
			return nil, fmt.Errorf("invalid emblem list for %v", key)
		}
		for _, id := range items {
			if id.Type != 0 || id.Value <= 2 {
				return nil, fmt.Errorf("invalid emblem template in %v", key)
			}
			out[key] = append(out[key], id.Value)
		}
	}
	return out, nil
}
