package catalog

import (
	"fmt"
	"strings"
)

const (
	NormalFont567     uint32 = 1
	CumulativeFont567 uint32 = 99999999
)

type HistoryFont567 struct {
	SkinID      uint32
	ExcludeRaid bool
}

// HistoryFonts567 resolves the character-bound font actions through skin.lst.
// A consumable ID, skin ID, and historical menu ID are distinct identifiers.
func (t *UpgradeTicketCatalog) HistoryFonts567(products map[uint32]HistoryProduct567) (map[uint32]HistoryFont567, error) {
	if t == nil || t.archive == nil || !t.Source.PermanentItems {
		return nil, fmt.Errorf("missing historical font scripts")
	}
	index, err := t.archive.Tokens("list/skin.lst")
	if err != nil {
		return nil, err
	}
	rows, err := ParseIndex(index)
	if err != nil {
		return nil, err
	}
	paths := make(map[uint32]string)
	for _, r := range rows {
		if strings.HasPrefix(r.Path, "skin/damagefont/") && strings.HasSuffix(r.Path, ".skn") {
			paths[r.ID] = r.Path
		}
	}
	if paths[NormalFont567] != "skin/damagefont/default.skn" || paths[CumulativeFont567] != "skin/damagefont/default_sum.skn" {
		return nil, fmt.Errorf("missing default damage fonts")
	}
	out := make(map[uint32]HistoryFont567)
	skins := map[uint32]bool{NormalFont567: true, CumulativeFont567: true}
	for _, p := range products {
		if p.Category != "伤害字体" || p.Kind != "[waste]" {
			continue
		}
		item, ok := t.StackableDef(p.ItemID)
		if !ok || !p.Grantable567() || item.Kind != p.Kind || item.MinimumLevel != 1 {
			return nil, fmt.Errorf("invalid historical font item %d", p.ItemID)
		}
		cells := item.Source.Cells
		exact := func(key, value string) bool {
			v := sectionCells(cells, key)
			return len(v) == 1 && v[0].Type == 6 && v[0].Text == value
		}
		action, err := textSingleBlock(cells, "action type")
		if err != nil || len(action) != 2 || action[0].Type != 6 || action[0].Text != "[add skin storage]" ||
			action[1].Type != 0 || action[1].Value <= 0 || !exact("[action target]", "[character]") ||
			!exact("[action expiration info]", "[unlimit]") || !exact("[usable job]", "[all]") {
			return nil, fmt.Errorf("invalid historical font action %d", p.ItemID)
		}
		font := HistoryFont567{SkinID: uint32(action[1].Value)}
		if paths[font.SkinID] == "" || skins[font.SkinID] {
			return nil, fmt.Errorf("unknown or repeated historical font %d", font.SkinID)
		}
		places, err := textBlocks(cells, "action usable place")
		if err != nil || len(places) == 0 {
			return nil, fmt.Errorf("missing font use conditions")
		}
		for _, list := range places {
			village := false
			for _, v := range list {
				if v.Type != 6 {
					return nil, fmt.Errorf("invalid font use restriction")
				}
				switch v.Text {
				case "[seria room]":
				case "[village]":
					village = true
				case "[dont use assult]":
					font.ExcludeRaid = true
				default:
					return nil, fmt.Errorf("unsupported font use restriction %s", v.Text)
				}
			}
			if !village {
				return nil, fmt.Errorf("font %d not available in town", p.ItemID)
			}
		}
		out[p.ItemID] = font
		skins[font.SkinID] = true
	}
	if len(out) != 32 {
		return nil, fmt.Errorf("expected 32 historical damage fonts, got %d", len(out))
	}
	for skin := range skins {
		raw, err := t.archive.Tokens(paths[skin])
		typ := sectionCells(raw, "[type]")
		if err != nil || len(typ) != 1 || typ[0].Text != "damage font" {
			return nil, fmt.Errorf("invalid damage font skin %d", skin)
		}
	}
	return out, nil
}
