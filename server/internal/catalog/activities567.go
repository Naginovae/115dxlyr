package catalog

import (
	"fmt"
	"slices"

	"dnflocal/internal/pvf"
)

// The 56.7.15 export is an overlay, not a replacement for the older CN
// equipment database. A conflicting definition must fail before login.
func BindActivities567(a *pvf.Archive, g *Gameplay, t *UpgradeTicketCatalog, boxes map[uint32]Item) error {
	if a == nil || !a.PermanentItems() || t == nil || !t.Source.PermanentItems || g == nil || g.Items == nil || boxes == nil {
		return fmt.Errorf("missing 56.7.15 activity catalog")
	}
	ids := []uint32{490044503, 490044767, 490044794, 490044830, 490044831, 490044755, 490044756}
	ids = append(ids, championshipItems567[:]...)
	for id := uint32(490044465); id <= 490044488; id++ {
		ids = append(ids, id)
	}
	for id := uint32(490044727); id <= 490044744; id++ {
		ids = append(ids, id)
	}
	for _, id := range ids {
		path := fmt.Sprintf("stackable/490044001/chn_%d.stk", id)
		s, err := ReadScript(a, path)
		if err != nil {
			return err
		}
		if !t.HasStackable(id) {
			t.stackablePaths[id], t.stackCache[id] = path, s
		}
		it, ok := t.StackableDef(id)
		if !ok || !it.Stackable || it.Source.SHA256 != s.SHA256 {
			return fmt.Errorf("conflicting 56.7.15 event item %d", id)
		}
		g.Items[id] = it
		g.TimedItems = append(g.TimedItems, id)
		// The shop price is an exchange cost, never an opening cost.
		if slices.Contains(championshipItems567[:], id) {
			continue
		}
		if it.Kind != "[booster]" {
			continue
		}
		// The job gate is enforced by openActivityBox. Strip only this exact
		// condition from the copy passed to the fixed-reward parser.
		if id == 490044734 {
			cells := it.Source.Cells
			i := slices.IndexFunc(cells, func(v pvf.Token) bool { return v.Type == 3 && v.Text == "[impossible jobs]" })
			if i < 0 || i+2 >= len(cells) || cells[i+1].Text != "imperial knight" || cells[i+2].Text != "[/impossible jobs]" {
				return fmt.Errorf("unexpected 56.7.15 outfit job restriction")
			}
			it.Source.Cells = slices.Delete(slices.Clone(cells), i, i+3)
		}
		if _, err := ActivityBoosterGroups(it.Source); err != nil {
			return fmt.Errorf("activity box %d: %w", id, err)
		}
		boxes[id] = it
	}
	for slot, id := range championshipItems567 {
		if _, _, err := t.ChampionshipOffer567(uint32(slot), id); err != nil {
			return err
		}
		if item := g.Items[id]; item.Kind == "[booster]" {
			box, err := t.championshipBox567(item)
			if err != nil {
				return err
			}
			boxes[id] = box
		}
	}
	return nil
}
