package characters

import (
	"context"
	"fmt"
)

type AvatarRule func(template uint32) (part uint16, clone, known bool)

func (s *Store) MoveAvatar(ctx context.Context, role int64, m BagMove, rule AvatarRule, preview EquipmentPreview) error {
	if rule == nil || preview == nil {
		return fmt.Errorf("invalid avatar move")
	}
	if m.ClearAppearance {
		m.AppearanceFlag = 1
	}
	classify := func(template uint32) (byte, bool, bool) { p, c, v := rule(template); return byte(p), c, v && p < 12 }
	handled, e := s.ApplyAvatarAppearance(ctx, role, m, classify, func(items []Item) error {
		var worn, bag Item
		for _, it := range items {
			if it.Space == 1 && it.Slot == m.FromSlot {
				bag = it
			}
			if it.Space == 3 && it.Slot == m.ToSlot {
				worn = it
			}
		}
		if worn.ID == 0 || bag.ID == 0 {
			return fmt.Errorf("missing avatar endpoint")
		}
		return preview(EquipmentSwapResult{SourceMoved: worn, DestinationMoved: bag, DestinationHad: true}, items)
	})
	if handled || e != nil {
		return e
	}
	_, e = s.SwapAvatarSlots(ctx, role, m, classify, preview)
	return e
}
