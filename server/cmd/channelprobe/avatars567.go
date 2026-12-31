package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"maps"
	"slices"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

const romeoWeapon567 = 490044481

// Only the Romeo weapon selector takes a single choice from a category.
// Its archer category gives a second, growth-restricted selection box.
var avatarBoxes567 = [...]uint32{
	romeoWeapon567, 490044482, 490044483, 490044484, 490044485, 490044486,
	490044735, 490044736, 490044743, 490044744, 490044794,
}

func isAvatar567(template uint32) bool { return slices.Contains(avatarBoxes567[:], template) }

// Verify special job rules before passing the other fields to the common
// selection parser. Keep the original script (including the rule) in the box.
func avatarPlan567(id uint32, s catalog.Script) (singleSelection, error) {
	if s.Path != fmt.Sprintf("stackable/490044001/chn_%d.stk", id) {
		return singleSelection{}, fmt.Errorf("mismatched avatar selector script")
	}
	var tag, job string
	var grow int32
	groups, parts, flag, mode := 18, 1, int32(3), int32(0)
	switch id {
	case romeoWeapon567:
		groups, flag, mode = 16, 4, 1
	case 490044482, 490044483, 490044484, 490044485, 490044486:
		groups, flag = 1, 4
		tag, job, grow = "[possible job and grow type]", "[archer]", int32(id-romeoWeapon567)
	case 490044735, 490044736:
		groups = 17
		tag, job = "[impossible jobs]", "imperial knight"
	case 490044743, 490044744, 490044794:
	default:
		return singleSelection{}, fmt.Errorf("unknown 56.7 avatar selector %d", id)
	}
	if id == 490044735 || id == 490044743 {
		parts = 2
	}
	if tag != "" {
		i := slices.IndexFunc(s.Cells, func(t pvf.Token) bool { return t.Type == 3 && t.Text == tag })
		j := i + 2
		if grow != 0 {
			j++
		}
		if i < 0 || j >= len(s.Cells) || s.Cells[i+1].Type != 6 || s.Cells[i+1].Text != job ||
			grow != 0 && (s.Cells[i+2].Type != 0 || s.Cells[i+2].Value != grow) ||
			s.Cells[j].Type != 3 || s.Cells[j].Text != "[/"+tag[1:] {
			return singleSelection{}, fmt.Errorf("unverified job rule")
		}
		s.Cells = slices.Concat(s.Cells[:i], s.Cells[j+1:])
	}
	plan, err := parseSingleSelection(s)
	if err != nil {
		return plan, err
	}
	if plan.mode != mode || len(plan.groups) != groups {
		return plan, fmt.Errorf("invalid category count or mode")
	}
	for i, g := range plan.groups {
		if int(g.Category) != i || g.Subcategory != 0 {
			return plan, fmt.Errorf("invalid category %d", i)
		}
		if id == romeoWeapon567 && i == 14 {
			if g.Group != "[stackable]" || len(g.Rows) != 5 {
				return plan, fmt.Errorf("missing archer selectors")
			}
			for n, row := range g.Rows {
				if row[0] != romeoWeapon567+1+int32(n) || row[1] != 1 {
					return plan, fmt.Errorf("invalid archer selector %d", n)
				}
			}
			continue
		}
		if id == romeoWeapon567 {
			parts = []int{5, 5, 5, 5, 5, 5, 5, 5, 5, 4, 4, 4, 4, 4, 0, 1}[i]
		}
		if g.Group != "[avatar]" || len(g.Rows) != parts {
			return plan, fmt.Errorf("incomplete avatar category %d", i)
		}
		for _, row := range g.Rows {
			if row[1] != 1 || row[2] != flag || row[3] != 0 {
				return plan, fmt.Errorf("unsupported avatar flags for %d", row[0])
			}
		}
	}
	return plan, nil
}

func avatarPart567(id uint32, index int) string {
	switch id {
	case 490044735:
		if index == 1 {
			return "[breast avatar]"
		}
		return "[hat avatar]"
	case 490044743:
		if index == 1 {
			return "[shoes avatar]"
		}
		return "[hat avatar]"
	case 490044794:
		return "[hat avatar]"
	default:
		return "[weapon avatar]"
	}
}

func bindAvatars567(c catalog.AvatarBoxes, tickets *catalog.UpgradeTicketCatalog, a *pvf.Archive) error {
	if tickets == nil || !tickets.Source.PermanentItems {
		return fmt.Errorf("missing 56.7 selection tickets")
	}
	return loadAvatars567(c, tickets.StackableDef, a)
}

// Use the 56.7 equipment index even for templates absent from the base
// collection. Publish the overlay only when every reward has been resolved.
func loadAvatars567(c catalog.AvatarBoxes, stackable func(uint32) (catalog.Item, bool), a *pvf.Archive) error {
	if c.Boxes == nil || c.Items == nil || !c.Source.PermanentItems || !a.PermanentItems() {
		return fmt.Errorf("missing permanent 56.7 avatar sources")
	}
	equipment, err := catalog.NewPVFEquipmentLookup(a)
	if err != nil {
		return err
	}
	boxes := make(map[uint32]catalog.AvatarBox)
	items := make(map[uint32]catalog.AvatarChoiceItem)
	for _, id := range avatarBoxes567 {
		box, ok := stackable(id)
		if !ok || box.ID != id || !box.Stackable || box.Kind != "[booster selection]" || box.MinimumLevel != 1 || box.StackLimit != 0 {
			return fmt.Errorf("missing or changed 56.7 selector %d", id)
		}
		plan, err := avatarPlan567(id, box.Source)
		if err != nil {
			return fmt.Errorf("selector %d: %w", id, err)
		}
		for _, g := range plan.groups {
			if g.Group != "[avatar]" {
				continue
			}
			for part, row := range g.Rows {
				t := uint32(row[0])
				item, ok := equipment.Item(t)
				if !ok || item.Kind != avatarPart567(id, part) || item.Stackable || item.ID != t {
					return fmt.Errorf("selector %d: missing avatar %d", id, t)
				}
				opts, err := equipment.AvatarOptions(item)
				if err != nil || len(opts) == 0 {
					return fmt.Errorf("selector %d: invalid options for %d", id, t)
				}
				items[t] = catalog.AvatarChoiceItem{Item: item, Options: opts}
			}
		}
		boxes[id] = catalog.AvatarBox{Source: box.Source, Categories: plan.groups, MinimumLevel: uint32(box.MinimumLevel)}
	}
	maps.Copy(c.Items, items)
	maps.Copy(c.Boxes, boxes)
	for id := range boxes {
		delete(c.Pending, id)
	}
	return nil
}

func openAvatar567(store *characters.Store, role characters.Role, template uint32, p []byte, c catalog.AvatarBoxes) (characters.Item, []characters.BoosterGranted, error) {
	var empty characters.Item
	box, ok := c.Boxes[template]
	if !isAvatar567(template) || !ok || store == nil || role.ID <= 0 || !c.Source.PermanentItems || !permanentItems ||
		uint32(role.Level) < box.MinimumLevel || len(p) < 16 || binary.LittleEndian.Uint32(p[2:]) != 1 {
		return empty, nil, fmt.Errorf("invalid 56.7 avatar selector request")
	}
	// Profession IDs come from starter.Professions: archer=16, imperial knight=17.
	if (template == 490044735 || template == 490044736) && role.Profession == 17 ||
		template > romeoWeapon567 && template <= 490044486 && (role.Profession != 16 || uint32(role.Growth) != template-romeoWeapon567) {
		return empty, nil, fmt.Errorf("avatar selector job mismatch")
	}
	first, last, ok := characters.StackableSlotRange("[booster selection]")
	slot := binary.LittleEndian.Uint16(p)
	if !ok || slot < first || slot > last || int(p[6]) >= len(box.Categories) || p[7] != 0 {
		return empty, nil, fmt.Errorf("invalid avatar selector slot or category")
	}
	g := box.Categories[p[6]]
	var rewards []characters.BoosterReward
	if g.Group == "[stackable]" {
		plan := singleSelection{mode: 1, groups: []catalog.BoxChoice{g}}
		_, ordinals, err := plan.choices(p)
		if err != nil {
			return empty, nil, err
		}
		child := uint32(g.Rows[ordinals[0]][0])
		if _, ok := c.Boxes[child]; !ok {
			return empty, nil, fmt.Errorf("unbound archer selector")
		}
		rewards = []characters.BoosterReward{{Template: child, Count: 1, Stackable: true, SlotMin: first, SlotMax: last}}
	} else {
		ids := make([]uint32, 0, len(g.Rows))
		for _, row := range g.Rows {
			id := uint32(row[0])
			if template != romeoWeapon567 || id == binary.LittleEndian.Uint32(p[8:]) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return empty, nil, fmt.Errorf("avatar not in selected category")
		}
		end := 8 + 4*len(ids)
		if len(p) <= end {
			return empty, nil, fmt.Errorf("truncated avatar selector")
		}
		opts := make([]uint16, len(ids))
		explicit := p[end] != 0
		if explicit {
			req, err := gamewire.DecodeAvatarBox(p, ids)
			if err != nil {
				return empty, nil, err
			}
			opts = req.Options
		} else {
			if len(p) != (end+2+7)&^7 || slices.ContainsFunc(p[end:], func(b byte) bool { return b != 0 }) {
				return empty, nil, fmt.Errorf("invalid empty avatar options")
			}
		}
		for i, id := range ids {
			item, ok := c.Items[id]
			if !ok || binary.LittleEndian.Uint32(p[8+4*i:]) != id || !slices.Contains(item.Options, opts[i]) || !explicit && len(item.Options) != 1 {
				return empty, nil, fmt.Errorf("invalid avatar or option %d", id)
			}
			rewards = append(rewards, characters.BoosterReward{Template: id, Count: 1, Avatar: true, Durability: opts[i]})
		}
	}
	return store.UseBooster(context.Background(), characters.BoosterUse{Role: role.ID, Slot: slot, Template: template, Count: 1, Origin: fmt.Sprintf("avatar567:%d:%d", role.ID, time.Now().UnixNano()), Rewards: rewards})
}
