package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
)

// DecorationSkinCatalog567 indexes the native spray and teleport catalogs.
// Skin families are identified by current PVF [type], not numeric ranges.
type DecorationSkinCatalog567 struct {
	Defaults map[byte]uint32
	families map[uint32]byte
}

func (c *DecorationSkinCatalog567) Family(id uint32) (byte, bool) {
	if c == nil {
		return 0, false
	}
	f, ok := c.families[id]
	return f, ok
}
func NewPVFDecorationSkinCatalog567(a *pvf.Archive) (*DecorationSkinCatalog567, error) {
	if a == nil {
		return nil, fmt.Errorf("missing decoration skin archive")
	}
	t, e := a.Tokens("list/skin.lst")
	if e != nil {
		return nil, e
	}
	paths, e := IndexedPaths(t)
	if e != nil {
		return nil, e
	}
	c := &DecorationSkinCatalog567{Defaults: map[byte]uint32{}, families: map[uint32]byte{}}
	for id, path := range paths {
		p := strings.ToLower(strings.ReplaceAll(path, "\\", "/"))
		if !strings.HasSuffix(p, ".skn") {
			continue
		}
		s, e := a.Tokens(path)
		if e != nil {
			continue
		}
		k := section(s, "[type]")
		if len(k) != 1 || k[0].Type != 6 {
			continue
		}
		var family byte
		switch k[0].Text {
		case "spray":
			family = 7
		case "airship effect":
			family = 8
		default:
			continue
		}
		c.families[id] = family
		if p == "skin/spray/default_spray.skn" || p == "skin/teleport/default.skn" {
			if c.Defaults[family] != 0 {
				return nil, fmt.Errorf("duplicate decoration skin default")
			}
			c.Defaults[family] = id
		}
	}
	if c.Defaults[7] == 0 || c.Defaults[8] == 0 {
		return nil, fmt.Errorf("missing decoration skin defaults")
	}
	return c, nil
}
