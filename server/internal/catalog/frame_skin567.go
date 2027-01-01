package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

// FrameSkinCatalog567 is category0 only. Family 0/1/2 denotes the three
// selected party/party request/inventory background slots; 3 denotes raid.
type FrameSkinCatalog567 struct {
	Defaults    [3]uint32
	RaidDefault uint32
	families    map[uint32]byte
}

func (c *FrameSkinCatalog567) Family(id uint32) (byte, bool) {
	if c == nil {
		return 0, false
	}
	family, ok := c.families[id]
	return family, ok
}
func NewPVFFrameSkinCatalog567(a *pvf.Archive) (*FrameSkinCatalog567, error) {
	if a == nil {
		return nil, fmt.Errorf("missing frame skin archive")
	}
	tokens, err := a.Tokens("list/skin.lst")
	if err != nil {
		return nil, err
	}
	paths, err := IndexedPaths(tokens)
	if err != nil {
		return nil, err
	}
	c := &FrameSkinCatalog567{families: map[uint32]byte{}}
	defaults := [4]string{"skin/partyframe/default.skn", "skin/partyrequestframe/default.skn", "skin/characterinfobg/default.skn", "skin/partylistframe/default.skn"}
	for id, path := range paths {
		normalized := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
		// Type/subtype, not a folder or numeric ID range, is authoritative.
		// The current archive has ~1500 skin definitions; index once at startup.
		if !strings.HasSuffix(normalized, ".skn") {
			continue
		}
		ts, e := a.Tokens(normalized)
		if e != nil {
			continue
		}
		family, ok := frameSkinFamily567(ts)
		if !ok {
			continue
		}
		c.families[id] = family
		if normalized == defaults[family] {
			if family < 3 {
				if c.Defaults[family] != 0 {
					return nil, fmt.Errorf("duplicate default frame")
				}
				c.Defaults[family] = id
			} else {
				if c.RaidDefault != 0 {
					return nil, fmt.Errorf("duplicate default raid frame")
				}
				c.RaidDefault = id
			}
		}
	}
	for _, id := range c.Defaults {
		if id == 0 {
			return nil, fmt.Errorf("missing native default frame skin")
		}
	}
	return c, nil
}
func frameSkinFamily567(ts []pvf.Token) (byte, bool) {
	kind := section(ts, "[type]")
	if len(kind) != 1 || kind[0].Type != 6 || kind[0].Text != "party frame" {
		return 0, false
	}
	sub := section(ts, "[sub type]")
	if len(sub) == 0 {
		return 0, true
	}
	if len(sub) != 1 || sub[0].Type != 6 {
		return 0, false
	}
	switch sub[0].Text {
	case "party request frame":
		return 1, true
	case "character info BG":
		return 2, true
	case "raid party list frame":
		return 3, true
	}
	return 0, false
}
