package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// BindLocalActivityItems runs before the listener starts. The primary CN
// catalog predates 11/26. Retain only named event rewards and their contents,
// never replacing an existing base definition with an unrelated new item.
func BindLocalActivityItems(a *pvf.Archive, g *Gameplay, t *UpgradeTicketCatalog, eq *PVFEquipmentLookup) (map[uint32]Item, error) {
	if a == nil || g == nil || t == nil || eq == nil || !a.PermanentItems() {
		return nil, fmt.Errorf("missing permanent activity item catalog")
	}
	ids := []uint32{490044318} // S9 weekly PvP channel visit
	for id := uint32(490044378); id <= 490044387; id++ {
		ids = append(ids, id)
	}
	for id := uint32(490044423); id <= 490044459; id++ {
		if id != 490044445 {
			ids = append(ids, id)
		}
	}
	ids = append(ids, 490044489, 490044490, 490044491)
	boxes := map[uint32]Item{}
	for _, id := range ids {
		path := fmt.Sprintf("stackable/490044001/chn_%d.stk", id)
		s, err := ReadScript(a, path)
		if err != nil {
			return nil, err
		}
		if !t.HasStackable(id) {
			t.stackablePaths[id], t.stackCache[id] = path, s
		}
		item, ok := t.StackableDef(id)
		if !ok || item.Source.SHA256 != s.SHA256 {
			return nil, fmt.Errorf("invalid local activity item %d", id)
		}
		g.Items[id] = item
		g.TimedItems = append(g.TimedItems, id)
		if item.Kind == "[booster]" {
			boxes[id] = item
		}
	}
	for _, id := range []uint32{490041097, 490041098, 490041099, 490041777, 490041778, 490041779, 490041780} {
		it, ok := t.StackableDef(id)
		if !ok || it.Kind != "[booster]" {
			return nil, fmt.Errorf("missing challenge reward %d", id)
		}
		if _, err := ActivityBoosterGroups(it.Source); err != nil {
			return nil, fmt.Errorf("challenge reward %d: %w", id, err)
		}
		boxes[id] = it
	}
	// Include stackable attendance boxes omitted by the base single-pool exporter.
	for _, id := range []uint32{490043199, 490043200, 490043203, 490043204, 490043205, 490043206, 490043208, 490043478, 490043456, 490043457, 490043324, 490043325, 490043326, 490043438, 490043328, 490043426, 490043427, 490043334, 490043330, 490043311, 490043312, 490043313} {
		if it, ok := t.StackableDef(id); ok && it.Kind == "[booster]" {
			if _, err := ActivityBoosterGroups(it.Source); err == nil {
				boxes[id] = it
			}
		}
	}
	for _, title := range []uint32{400331131, 400331132} {
		s, err := ReadScript(a, fmt.Sprintf("equipment/character/common/title/chn_%d.equ", title))
		if err != nil {
			return nil, err
		}
		kind := section(s.Cells, "[equipment type]")
		if len(kind) != 2 || kind[0].Text != "[title name]" || kind[1].Value != 1 {
			return nil, fmt.Errorf("invalid DNFU title")
		}
		def := Item{ID: title, Kind: kind[0].Text, Source: s, MinimumLevel: firstQuestInt(s.Cells, "[minimum level]", 0)}
		eq.paths[title] = s.Path
		eq.cache[title] = pvfEquipmentCacheEntry{item: def, ok: true, done: true}
		t.equipmentPaths[title], t.equipCache[title] = s.Path, s
		g.Items[title] = def
	}
	return boxes, nil
}

// These are presentation and bag metadata on the local activity boxes only.
// Preserve every functional tag for the strict shop group grammar.
func ActivityBoosterGroups(s Script) ([][]BoosterEntry, error) {
	cells := s.Cells
	s.Cells = nil
	omit := false
	for _, v := range cells {
		if v.Type == 3 {
			omit = false
			switch v.Text {
			case "[stackable]":
				v.Text = "[etc]"
			case "[/stackable]":
				v.Text = "[/etc]"
			case "[field image]", "[item category]", "[/item category]":
				omit = true
			}
		}
		if !omit {
			s.Cells = append(s.Cells, v)
		}
	}
	return StoreBoosterGroups(s)
}
