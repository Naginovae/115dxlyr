package main

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"fmt"
	"time"
)

var workshopDyeWire567 bool

type workshopOptions567 struct{ emblemDisjoint, emblemUpgrade, dye, avatarDisjoint, recast, convert bool }

func (o workshopOptions567) any() bool {
	return o.emblemDisjoint || o.emblemUpgrade || o.dye || o.avatarDisjoint || o.recast || o.convert
}
func (o workshopOptions567) enabled(cmd uint16, p []byte) bool {
	switch cmd {
	case 2408:
		return o.emblemDisjoint
	case 2409:
		return o.emblemUpgrade
	case 490:
		return o.dye
	case 202:
		return o.avatarDisjoint
	case 795:
		return o.recast
	case 507:
		return o.convert && gamewire.IsAvatarConvert567(p)
	}
	return false
}

type workshopSession567 struct {
	role  int64
	cache map[string]workshopReceipt567
}
type workshopReceipt567 struct {
	request, response []byte
	ok                bool
}

func workshopRefresh567(store *characters.Store, role int64, avatar, common, progress bool, send func(byte, uint16, []byte) error) error {
	ctx := context.Background()
	items, e := store.Items(ctx, role)
	if e != nil {
		return e
	}
	gold, e := store.Gold(ctx, role)
	if e != nil {
		return e
	}
	if e = send(0, 13, gamewire.MainInventorySnapshot(items, gold)); e != nil {
		return e
	}
	if avatar {
		if e = send(0, 13, gamewire.AvatarInventoryList(0, spaceRowsFor(items, 1))); e != nil {
			return e
		}
	}
	if common {
		rows, e := store.AccountCommonRows567(ctx, role)
		if e != nil {
			return e
		}
		b, e := gamewire.AccountCommonSnapshot567(rows)
		if e != nil {
			return e
		}
		if e = send(0, 13, b); e != nil {
			return e
		}
	}
	if progress {
		m, e := store.EmblemProgress567(ctx, role)
		if e != nil {
			return e
		}
		if e = send(0, 2909, gamewire.EmblemProgressReply567(m)); e != nil {
			return e
		}
	}
	return nil
}
func (s *workshopSession567) seedCommon(store *characters.Store, role int64, lookup func(uint32) (catalog.Item, bool), progress bool, send func(byte, uint16, []byte) error) error {
	if s.role == role {
		return nil
	}
	ctx := context.Background()
	if e := store.RestoreAccountCommon567(ctx, role, lookup); e != nil {
		return e
	}
	rows, e := store.AccountCommonRows567(ctx, role)
	if e != nil {
		return e
	}
	b, e := gamewire.AccountCommonSnapshot567(rows)
	if e != nil {
		return e
	}
	if e = send(0, 13, b); e != nil {
		return e
	}
	if progress {
		m, e := store.EmblemProgress567(ctx, role)
		if e != nil {
			return e
		}
		if e = send(0, 2909, gamewire.EmblemProgressReply567(m)); e != nil {
			return e
		}
	}
	s.role = role
	return nil
}
func workshopSlots567(store *characters.Store, role int64, src, dst uint16) (characters.AvatarWorkshopRequest567, error) {
	r := characters.AvatarWorkshopRequest567{DyeOrTicketSlot: src, AvatarSlot: dst}
	items, e := store.Items(context.Background(), role)
	if e != nil {
		return r, e
	}
	for _, v := range items {
		if v.Space == 0 && v.Slot == src && v.Quantity > 0 {
			r.DyeOrTicket = v.Template
		}
		if v.Space == 1 && v.Slot == dst {
			r.Avatar = v.Template
		}
	}
	if r.DyeOrTicket == 0 || r.Avatar == 0 {
		return r, fmt.Errorf("workshop source or target missing")
	}
	return r, nil
}
func (s *workshopSession567) handle(o workshopOptions567, store *characters.Store, role characters.Role, base string, cmd, seq uint16, p []byte, town, permanent bool, source *pvf.Archive, gear *catalog.PVFEquipmentLookup, disjoint *catalog.AvatarDisjointRules567, recast *catalog.AvatarRecastRules567, lookup func(uint32) (catalog.Item, bool), send func(byte, uint16, []byte) error, event func(map[string]any)) (bool, error) {
	if !o.enabled(cmd, p) {
		return false, nil
	}
	// Reject unknown request shapes without performing any operation or
	// synthesizing a response for an unrecognized request.
	var src, dst uint16
	var id uint32
	var e error
	var emblemRows []characters.EmblemWorkshopSource
	var upgrade characters.EmblemWorkshopUpgrade
	var rec characters.AvatarRecastRequest567
	switch cmd {
	case 2408:
		emblemRows, e = gamewire.DecodeEmblemDisjoint567(p)
	case 2409:
		upgrade, e = gamewire.DecodeEmblemUpgrade567(p)
	case 490:
		src, dst, e = gamewire.DecodeAvatarDye567(p)
	case 202:
		src, id, e = gamewire.DecodeAvatarDisjoint567(p)
	case 795:
		rec, e = gamewire.DecodeAvatarRecast567(p)
	case 507:
		src, dst, e = gamewire.DecodeAvatarConvert567(p)
	}
	if e != nil {
		event(map[string]any{"kind": "workshop567_unrecognized", "command": cmd, "role": role.ID, "request_hex": fmt.Sprintf("%x", p), "error": e.Error()})
		return true, nil
	}
	key := fmt.Sprintf("%s:%d:%d:%d", base, role.ID, cmd, seq)
	avatar := cmd == 490 || cmd == 202 || cmd == 795 || cmd == 507
	common := cmd == 2408 || cmd == 2409
	progress := cmd == 2409
	if s.cache == nil {
		s.cache = map[string]workshopReceipt567{}
	}
	if old, ok := s.cache[key]; ok {
		if !bytes.Equal(old.request, p) {
			event(map[string]any{"kind": "workshop567_conflicting_sequence", "command": cmd})
			return true, nil
		}
		if old.ok {
			if e = workshopRefresh567(store, role.ID, avatar, common, progress, send); e != nil {
				return true, e
			}
		}
		return true, send(1, cmd, old.response)
	}
	if len(s.cache) >= 4096 {
		event(map[string]any{"kind": "workshop567_session_limit", "command": cmd})
		return true, nil
	}
	ctx := context.Background()
	var reply []byte
	if !town {
		e = fmt.Errorf("workshop requires loaded town actor")
	} else {
		switch cmd {
		case 2408:
			var v characters.EmblemWorkshopResult
			v, e = store.DisjointEmblems567(ctx, role.ID, emblemRows, key, lookup, nil, true)
			if e == nil {
				reply, e = gamewire.EmblemDisjointReply567(v)
			}
		case 2409:
			var v characters.EmblemWorkshopResult
			v, e = store.UpgradeEmblem567(ctx, role.ID, upgrade, key, lookup, nil, true)
			if e == nil {
				reply, e = gamewire.EmblemUpgradeReply567(v, upgrade.First.Item)
			}
		case 490:
			var r characters.AvatarWorkshopRequest567
			r, e = workshopSlots567(store, role.ID, src, dst)
			if e == nil {
				var v characters.AvatarWorkshopResult567
				v, e = store.DyeAvatar567(ctx, role.ID, r, key, lookup, true)
				if e == nil {
					reply = gamewire.AvatarDyeReply567(dst, v.Appearance)
				}
			}
		case 202:
			var v characters.EmblemWorkshopResult
			v, e = store.DisjointAvatar567(ctx, role.ID, src, id, key, disjoint, lookup, nil, true)
			if e == nil {
				reply, e = gamewire.AvatarDisjointReply567(src, v)
			}
		case 795:
			var v characters.AvatarWorkshopResult567
			v, e = store.RecastAvatar567(ctx, role.ID, rec, key, recast, lookup, nil, true)
			if e == nil {
				reply, e = gamewire.AvatarRecastReply567(rec, v)
			}
		case 507:
			var r characters.AvatarWorkshopRequest567
			r, e = workshopSlots567(store, role.ID, src, dst)
			if e == nil {
				_, e = store.ConvertAvatar567(ctx, role.ID, r, key, source, gear, lookup, time.Now(), permanent, true)
				if e == nil {
					reply = gamewire.AvatarConvertReply567(src, 0)
				}
			}
		}
	}
	success := e == nil
	if !success {
		event(map[string]any{"kind": "workshop567_rejected", "role": role.ID, "command": cmd, "error": e.Error()})
		switch cmd {
		case 490:
			reply = make([]byte, 3)
		case 507:
			reply = gamewire.AvatarConvertReply567(src, 1)
		case 2408, 2409:
			reply = gamewire.WorkshopFailure567(1)
		default:
			reply = gamewire.WorkshopFailure567(23)
		}
	} else {
		event(map[string]any{"kind": "workshop567_committed", "role": role.ID, "command": cmd, "sequence": seq})
	}
	s.cache[key] = workshopReceipt567{bytes.Clone(p), bytes.Clone(reply), success}
	// Original handlers refresh emblem inventory before response; avatar
	// operations acknowledge first, then restore the complete bags.
	if success && common {
		if e = workshopRefresh567(store, role.ID, avatar, common, progress, send); e != nil {
			return true, e
		}
	}
	if e = send(1, cmd, reply); e != nil {
		return true, e
	}
	if success && avatar {
		if e = workshopRefresh567(store, role.ID, avatar, common, progress, send); e != nil {
			return true, e
		}
	}
	return true, nil
}
