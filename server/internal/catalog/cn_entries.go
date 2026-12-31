package catalog

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

// CNEntrySources describes original content only. Names in the window are
// independent of channel IDs, combat maps, and the mode byte sent by C656.
// Inspecting a directory or a table must never enable a new mode by itself.
type CNEntrySources struct {
	Source               string
	PrimevalRoad         map[string][]CNEntryPath
	MissingIndices       []string `json:",omitempty"`
	MichaelaBoardPresent bool
	MichaelaChannelModes map[uint32][]string
	MichaelaRewardModes  []string
	MichaelaAudit        CNMichaelaAudit
}

// CNMichaelaAudit compares the authored names only. A matching pair of names
// is not proof of an implemented route, combat state or payable reward.
type CNMichaelaAudit struct {
	Tables               []string
	WindowTables         []string
	RewardFilePresent    bool
	Raid15Present        bool
	UnrecognizedModes    []string `json:",omitempty"`
	WindowWithoutRewards []string `json:",omitempty"`
	RewardsWithoutWindow []string `json:",omitempty"`
	MissingClearRewards  []string `json:",omitempty"`
	NoNamedBoard         []string `json:",omitempty"`
}

type CNEntryPath struct {
	ID        uint32
	Path      string
	HasScript bool
}

func InspectCNEntries(a *pvf.Archive) (CNEntrySources, error) {
	var out CNEntrySources
	if a == nil {
		return out, fmt.Errorf("missing CN scripts")
	}
	out.Source = a.Snapshot().Checksum
	out.PrimevalRoad = make(map[string][]CNEntryPath)
	for _, name := range []string{"quest", "town", "npc", "dungeon", "map", "monster", "stackable", "equipment"} {
		indexed, err := ordinaryIndexedPaths(a, "list/"+name+".lst")
		if errors.Is(err, pvf.ErrFileNotFound) {
			out.MissingIndices = append(out.MissingIndices, name)
			continue
		}
		if err != nil {
			return out, fmt.Errorf("%s index: %w", name, err)
		}
		hits := []CNEntryPath{}
		for id, p := range indexed {
			path := strings.ToLower(strings.ReplaceAll(p, "\\", "/"))
			if !strings.Contains(path, "primevalroad") && !strings.Contains(path, "riftofboundary") && !strings.Contains(path, "primeval_road") {
				continue
			}
			_, ok := a.FindFile(p)
			hits = append(hits, CNEntryPath{id, p, ok})
		}
		slices.SortFunc(hits, func(a, b CNEntryPath) int { return strings.Compare(a.Path, b.Path) })
		out.PrimevalRoad[name] = hits
	}
	paths, err := a.CachedCompiledPaths()
	if err != nil {
		return out, err
	}
	for _, tablePath := range paths {
		// A promotion directory can contain "michaelaraid" even when its
		// actual table is a separate event (for example eventbiddingraid).
		if !strings.Contains(tablePath, "fallensaintmichaela/") && !strings.HasPrefix(path.Base(tablePath), "michaelaraid") {
			continue
		}
		table, err := a.CachedCompiledTable(tablePath)
		if err != nil {
			return out, err
		}
		if err := out.inspectMichaelaTable(table); err != nil {
			return out, fmt.Errorf("%s: %w", tablePath, err)
		}
	}
	rewards, err := raidRewardTables(a)
	if err != nil && !errors.Is(err, pvf.ErrFileNotFound) {
		return out, err
	}
	if err := out.inspectMichaelaRewards(rewards); err != nil {
		return out, err
	}
	return out, nil
}

func (out *CNEntrySources) inspectMichaelaTable(table pvf.CompiledTable) error {
	out.MichaelaAudit.Tables = append(out.MichaelaAudit.Tables, table.Path)
	if !slices.ContainsFunc(table.Records, func(r pvf.CompiledRecord) bool {
		return strings.EqualFold(r.Name, "[RAID LIST WINDOW DIFFICULTY INFO]")
	}) {
		return nil
	}
	modes, err := michaelaWindowModes(table.Records)
	if err != nil {
		return err
	}
	if out.MichaelaChannelModes == nil {
		out.MichaelaChannelModes = make(map[uint32][]string)
	}
	// A later export may store additional modes in a separate board. Keep
	// each table's source, and include a repeated declaration just once.
	for channel, names := range modes {
		for _, name := range names {
			if !hasMode(out.MichaelaChannelModes[channel], name) {
				out.MichaelaChannelModes[channel] = append(out.MichaelaChannelModes[channel], name)
			}
		}
	}
	out.MichaelaBoardPresent = true
	out.MichaelaAudit.WindowTables = append(out.MichaelaAudit.WindowTables, table.Path)
	return nil
}

func hasMode(names []string, name string) bool {
	return slices.ContainsFunc(names, func(s string) bool { return strings.EqualFold(s, name) })
}

func (out *CNEntrySources) inspectMichaelaRewards(rewards map[byte][]pvf.Token) error {
	audit := &out.MichaelaAudit
	audit.RewardFilePresent = rewards != nil
	_, audit.Raid15Present = rewards[15]
	groups, err := textBlocks(rewards[15], "phase difficulty")
	if err != nil {
		return err
	}
	for _, g := range groups {
		if len(g) == 0 || g[0].Type != 6 || strings.TrimSpace(g[0].Text) == "" {
			return fmt.Errorf("unnamed Michaela reward group")
		}
		name := g[0].Text
		if hasMode(out.MichaelaRewardModes, name) {
			return fmt.Errorf("duplicate Michaela reward group %q", name)
		}
		out.MichaelaRewardModes = append(out.MichaelaRewardModes, name)
		clear, err := textBlocks(g[1:], "clear reward item")
		if err != nil {
			return err
		}
		if len(clear) != 1 || len(clear[0]) == 0 {
			audit.MissingClearRewards = append(audit.MissingClearRewards, name)
		}
	}
	slices.Sort(out.MichaelaRewardModes)
	var window []string
	for _, modes := range out.MichaelaChannelModes {
		window = append(window, modes...)
	}
	slices.Sort(window)
	// Report the naming convention observed in these exports. A different
	// filename or a shared board still requires manual confirmation.
	for _, name := range window {
		if !slices.ContainsFunc(audit.Tables, func(p string) bool {
			return strings.EqualFold(path.Base(p), "michaelaraid."+name+".ctp")
		}) && !hasMode(audit.NoNamedBoard, name) {
			audit.NoNamedBoard = append(audit.NoNamedBoard, name)
		}
	}
	for _, name := range append(window, out.MichaelaRewardModes...) {
		if !hasMode(michaelaCardModes(), name) && !hasMode(audit.UnrecognizedModes, name) {
			audit.UnrecognizedModes = append(audit.UnrecognizedModes, name)
		}
		if !hasMode(out.MichaelaRewardModes, name) && !hasMode(audit.WindowWithoutRewards, name) {
			audit.WindowWithoutRewards = append(audit.WindowWithoutRewards, name)
		}
		if !hasMode(window, name) {
			audit.RewardsWithoutWindow = append(audit.RewardsWithoutWindow, name)
		}
	}
	return nil
}

func michaelaWindowModes(rows []pvf.CompiledRecord) (map[uint32][]string, error) {
	groups := map[int][]pvf.CompiledRecord{}
	for _, r := range rows {
		groups[r.Parent] = append(groups[r.Parent], r)
	}
	modes := make(map[uint32][]string)
	for _, root := range rows {
		if !strings.EqualFold(root.Name, "[RAID LIST WINDOW DIFFICULTY INFO]") {
			continue
		}
		for _, info := range groups[root.Index] {
			if !strings.EqualFold(info.Name, "[INFO]") {
				continue
			}
			var channel uint32
			var names []string
			for _, r := range groups[info.Index] {
				switch strings.ToUpper(r.Name) {
				case "[CHANNEL TYPE]":
					if len(r.Cells) != 1 || channel != 0 {
						return nil, fmt.Errorf("invalid Michaela channel row")
					}
					n := r.Cells[0].Number
					channel = uint32(n)
					if channel == 0 || float64(channel) != n {
						return nil, fmt.Errorf("bad Michaela channel type %v", n)
					}
				case "[DIFFICULTY]":
					for _, cell := range r.Cells {
						if strings.TrimSpace(cell.Text) == "" || hasMode(names, cell.Text) {
							return nil, fmt.Errorf("invalid Michaela difficulty")
						}
						names = append(names, cell.Text)
					}
				}
			}
			if channel == 0 || len(names) == 0 || modes[channel] != nil {
				return nil, fmt.Errorf("incomplete or duplicate Michaela entry %d", channel)
			}
			modes[channel] = names
		}
	}
	if len(modes) == 0 {
		return nil, fmt.Errorf("no Michaela window modes in supplied board")
	}
	return modes, nil
}
