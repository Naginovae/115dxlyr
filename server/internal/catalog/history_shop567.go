package catalog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// HistoryProduct567 uses historical menu IDs for lookup only. These entries
// are absent from the live shop and have no sale price. The named original
// boxes are stackable even when their contents include avatars or pets.
type HistoryProduct567 struct {
	CommodityID uint32 `json:"commodity_id"`
	ItemID      uint32 `json:"item_id"`
	Count       uint32 `json:"count"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	ReleaseDate string `json:"release_date"`
	Kind        string `json:"kind"`
	Script      string `json:"script"`
	StackLimit  uint32 `json:"stack_limit"`
	Source      string `json:"-"`
	verified    *historyGrant567
}

type historyGrant567 struct {
	commodity, item, limit uint32
	kind                   string
}

// Grantable567 prevents a caller from manufacturing a grant by passing an
// arbitrary ID, quantity or inventory type instead of a catalog result.
func (p HistoryProduct567) Grantable567() bool {
	return p.Count == 1 && p.verified != nil && *p.verified == (historyGrant567{p.CommodityID, p.ItemID, p.StackLimit, p.Kind})
}

func LoadHistoryShop567(path string, tickets *UpgradeTicketCatalog) (map[uint32]HistoryProduct567, error) {
	if tickets == nil || !tickets.Source.PermanentItems {
		return nil, fmt.Errorf("historical claims require permanent item scripts")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Version    int                 `json:"version"`
		Source     string              `json:"source"`
		SourceHash string              `json:"source_sha256"`
		Catalog    string              `json:"catalog_source"`
		Products   []HistoryProduct567 `json:"products"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&file); err != nil {
		return nil, err
	}
	if dec.Decode(new(any)) != io.EOF || file.Version != 1 || file.Source != "shop-extra.json" ||
		file.SourceHash != "6f7bee78791eb5763d4fec914a8fa5d3c466964627a0cc0ca48e7ba832fa3957" ||
		file.Catalog != tickets.Source.Checksum || len(file.Products) != 639 {
		return nil, fmt.Errorf("wrong historical catalog source or size")
	}
	today := time.Now().In(time.FixedZone("CN", 8*3600)).Format(time.DateOnly)
	out := make(map[uint32]HistoryProduct567, len(file.Products))
	seen := make(map[uint32]bool, len(file.Products))
	for _, p := range file.Products {
		if _, err = time.Parse(time.DateOnly, p.ReleaseDate); err != nil || p.ReleaseDate < "2025-01-01" || p.ReleaseDate > today {
			return nil, fmt.Errorf("invalid release date for %d", p.CommodityID)
		}
		if p.CommodityID < 9100000 || p.CommodityID >= 9300000 || p.ItemID <= 2 || seen[p.ItemID] ||
			out[p.CommodityID].ItemID != 0 || p.Count != 1 || strings.TrimSpace(p.Name) == "" ||
			strings.ContainsAny(p.Name, "\r\n\x00") {
			return nil, fmt.Errorf("invalid or duplicate historical item %d", p.ItemID)
		}
		allowed := false
		switch p.Category {
		case "时装", "光环", "称号", "宠物", "武器装扮":
			allowed = p.Kind == "[booster]" || p.Kind == "[booster selection]" ||
				p.Category == "时装" && p.Kind == "[usable cera package]"
		case "伤害字体":
			allowed = p.Kind == "[waste]" || p.Kind == "[booster selection]"
		}
		if !allowed {
			return nil, fmt.Errorf("unsupported historical item %d (%s)", p.ItemID, p.Category)
		}
		def, ok := tickets.StackableDef(p.ItemID)
		if !ok || !def.Stackable || def.ID != p.ItemID || p.Kind != def.Kind || p.StackLimit != def.StackLimit ||
			!strings.EqualFold(strings.ReplaceAll(def.Source.Path, "\\", "/"), p.Script) || !strings.HasPrefix(p.Script, "stackable/") ||
			!strings.HasSuffix(p.Script, ".stk") {
			return nil, fmt.Errorf("historical item %d does not match its script", p.ItemID)
		}
		p.Source = file.Source
		p.verified = &historyGrant567{p.CommodityID, p.ItemID, p.StackLimit, p.Kind}
		out[p.CommodityID] = p
		seen[p.ItemID] = true
	}
	return out, nil
}
