package main

import (
	"context"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// equipmentMoveRecords builds the two NOTI14 slot rows after SwapEquipmentSlots.
// The swap result only carries the five position/template columns, so callers
// pass the post-swap store.Items snapshot to preserve the 212-byte growth state
// (and random options) via StoredItemRecord. Empty endpoints still use the
// remove marker record.
func equipmentMoveRecords(result characters.EquipmentSwapResult, latest []characters.Item, from, to uint16) (gamewire.ItemRecord, gamewire.ItemRecord, error) {
	find := func(id int64) (characters.Item, bool) {
		for _, item := range latest {
			if item.ID == id {
				return item, true
			}
		}
		return characters.Item{}, false
	}
	sourceRow := gamewire.EmptyItemRecord(from)
	if result.DestinationHad {
		item, ok := find(result.DestinationMoved.ID)
		if !ok {
			return gamewire.ItemRecord{}, gamewire.ItemRecord{}, fmt.Errorf("equipment move: destination item %d missing from post-swap snapshot", result.DestinationMoved.ID)
		}
		sourceRow = gamewire.StoredItemRecord(item)
	}
	item, ok := find(result.SourceMoved.ID)
	if !ok {
		return gamewire.ItemRecord{}, gamewire.ItemRecord{}, fmt.Errorf("equipment move: source item %d missing from post-swap snapshot", result.SourceMoved.ID)
	}
	return sourceRow, gamewire.StoredItemRecord(item), nil
}

// Materialize the two slot replies and the complete appearance from one
// transactional view. No packet is sent until the exchange has committed.
type equipmentMoveView struct {
	items               []characters.Item
	appearanceOnly      bool
	source, destination gamewire.ItemRecord
	frames              []entryPacket
}

func (v *equipmentMoveView) prepare(from, to uint16, role characters.Role, entry []byte, trees [2][]gamewire.Skill, xp uint64) characters.EquipmentPreview {
	return func(result characters.EquipmentSwapResult, items []characters.Item) error {
		src, dst, err := equipmentMoveRecords(result, items, from, to)
		if err != nil {
			return err
		}
		var frames []entryPacket
		if gamewire.IsEntry565ActorDetail(entry) {
			frames, err = equipmentRefreshFramesCN(role, items, entry, trees, xp)
			if err != nil {
				return err
			}
		}
		*v = equipmentMoveView{items: items, source: src, destination: dst, frames: frames}
		return nil
	}
}

// Shop and GM indexes can omit the category. Prefer the actual equipment
// script; a localized name containing "clone" is not a classification.
func avatarRuleFor(gear *catalog.PVFEquipmentLookup) characters.AvatarRule {
	return func(id uint32) (uint16, bool, bool) {
		if id == 0 || itemByTemplate == nil {
			return 0, false, false
		}
		item, ok := gear.Item(id)
		if !ok {
			item, ok = itemByTemplate(id)
		}
		part, avatar := avatarPartKinds[item.Kind]
		if !ok || !avatar || item.Stackable {
			return 0, false, false
		}
		category := false
		for _, t := range item.Source.Cells {
			if t.Type == 3 {
				category = t.Text == "[item category]"
			} else if category && t.Text == "clear avatar" {
				return uint16(part), true, true
			}
		}
		return uint16(part), false, true
	}
}

// Use the full instance records for both endpoints, including a renewed
// period. A refusal must not leave the saved avatar set ahead of the client.
func moveAvatarWithPreview(store *characters.Store, role characters.Role, move characters.BagMove, entry []byte, trees [2][]gamewire.Skill, current567 ...bool) (equipmentMoveView, error) {
	var view equipmentMoveView
	useCloneNative := len(current567) == 0 || current567[0]
	if move.AppearanceFlag != 0 && !useCloneNative {
		return view, fmt.Errorf("clone appearance request requires matching 56.7 client")
	}
	ctx := context.Background()
	var xp uint64
	if avatarActorDetailRefresh || gamewire.IsEntry565ActorDetail(entry) {
		var err error
		xp, err = store.TotalExperience(ctx, role.ID)
		if err != nil {
			return view, err
		}
	}
	if useCloneNative && gamewire.IsEntry565ActorDetail(entry) {
		handled, err := store.ApplyAvatarAppearance(ctx, role.ID, move, cloneAvatarClassifier, func(items []characters.Item) error {
			frames, err := equipmentRefreshFramesCN(role, items, entry, trees, xp)
			if err != nil {
				return err
			}
			view = equipmentMoveView{items: items, appearanceOnly: true, frames: append(migratedAvatarPackets(items), frames...)}
			return nil
		})
		if handled || err != nil {
			return view, err
		}
	}
	prepare := view.prepare(move.FromSlot, move.ToSlot, role, entry, trees, xp)
	validate := func(result characters.EquipmentSwapResult, items []characters.Item) error {
		check := func(it characters.Item) error {
			part, ok := avatarPartIndex(it.Template)
			if !ok || it.Space == 3 && it.Slot != uint16(part) && !(part == 9 && it.Slot == 11) {
				return fmt.Errorf("invalid avatar %d at %d/%d", it.Template, it.Space, it.Slot)
			}
			return nil
		}
		if err := check(result.SourceMoved); err != nil {
			return err
		}
		if result.DestinationHad {
			if err := check(result.DestinationMoved); err != nil {
				return err
			}
		}
		if err := prepare(result, items); err != nil {
			return err
		}
		if avatarActorDetailRefresh && !gamewire.IsEntry565ActorDetail(entry) {
			frames, err := avatarVisualRefreshPackets(role, items, entry, trees, xp)
			if err != nil {
				return err
			}
			view.frames = frames
		}
		// An empty endpoint in space 1 needs two zero length blocks but no
		// extension. An occupied avatar in either space requires all 224 bytes.
		slot := func(space byte, r gamewire.ItemRecord, occupied bool) entryPacket {
			return entryPacket{"avatar_slot_updated", 0, 14, gamewire.SpaceItemUpdate(space, []gamewire.SpaceRow{{Record: r, TableTypeAtMostEleven: occupied}})}
		}
		view.frames = append([]entryPacket{slot(move.ToSpace, view.destination, true), slot(move.FromSpace, view.source, result.DestinationHad)}, view.frames...)
		if gamewire.IsEntry565ActorDetail(entry) {
			// Native C# delivers the original bag and source mapping before
			// model/stats reconstruction, not afterwards.
			tail := append(migratedAvatarPackets(items), view.frames[2:]...)
			view.frames = append(view.frames[:2], tail...)
		}
		return nil
	}
	var err error
	if useCloneNative {
		_, err = store.SwapAvatarSlots(ctx, role.ID, move, cloneAvatarClassifier, validate)
	} else {
		_, err = store.SwapEquipmentSlots(ctx, role.ID, move.FromSpace, move.FromSlot, move.ToSpace, move.ToSlot, move.FromID, move.ToID, validate)
	}
	if err != nil {
		return equipmentMoveView{}, err
	}
	return view, nil
}
