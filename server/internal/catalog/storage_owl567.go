package catalog

import (
	"fmt"
	"strings"
)

const StorageOwl567 uint32 = 51
const StorageOwlNew567 uint32 = 2660234

type StorageOwlRule567 struct{ Template, MinimumLevel, Group, CooldownMS uint32 }

// Original Cn110TownConsumables recognizes these two exact native scripts.
func (c *UpgradeTicketCatalog) StorageOwl567(id uint32) (StorageOwlRule567, bool, error) {
	if id != StorageOwl567 && id != StorageOwlNew567 {
		return StorageOwlRule567{}, false, nil
	}
	if c == nil {
		return StorageOwlRule567{}, true, fmt.Errorf("missing owl script catalog")
	}
	s, e := c.StackableScript(id)
	if e != nil {
		return StorageOwlRule567{}, true, e
	}
	r, e := ParseStorageOwl567(id, s)
	return r, true, e
}
func ParseStorageOwl567(id uint32, s Script) (StorageOwlRule567, error) {
	bad := func() (StorageOwlRule567, error) {
		return StorageOwlRule567{}, fmt.Errorf("unverified native storage owl %d", id)
	}
	path := "stackable/cash/owl_unlimited.stk"
	if id == StorageOwlNew567 {
		path = "stackable/cash/owl_new_unlimited.stk"
	} else if id != StorageOwl567 {
		return bad()
	}
	if strings.ToLower(s.Path) != path || !shopTag(s, "[stackable type]", "[unlimited waste]", 0) || !shopTag(s, "[minimum level]", 1) || !shopTag(s, "[usable job]", "[all]") || !shopTag(s, "[cooltime group]", 70) || !shopTag(s, "[cool time]", 3000) || !shopTag(s, "[impossible contents]", "gift") || len(section(s.Cells, "[item category]")) != 0 {
		return bad()
	}
	if id == StorageOwlNew567 && !shopTag(s, "[action usable place]", "[village]", "[dungeon]") {
		return bad()
	}
	allowed := map[string]bool{}
	for _, k := range strings.Split("name|explain|grade|attach type|rarity|usable job|minimum level|icon|field image|stackable type|cool time|cooltime group|move wav|item category|impossible contents", "|") {
		allowed["["+k+"]"] = true
	}
	if id == StorageOwlNew567 {
		allowed["[action usable place]"] = true
	}
	seen := map[string]bool{}
	for _, x := range s.Cells {
		if x.Type != 3 || strings.HasPrefix(x.Text, "[/") {
			continue
		}
		if !allowed[x.Text] || seen[x.Text] {
			return bad()
		}
		seen[x.Text] = true
	}
	return StorageOwlRule567{id, 1, 70, 3000}, nil
}
