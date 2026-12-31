package main

import (
	"context"
	"encoding/binary"
	"fmt"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

// Forms belong to a single connection and a particular set of eight worn
// instances. Neither a new login nor a replacement of the same template
// should inherit the previous summon. Kind zero is a valid outfit.
type artifactOutfit567 struct {
	role      int64
	instances [8]int64
	looks     [8]int64
	kind      byte
}

func equippedArtifact567(gear *catalog.PVFEquipmentLookup, role characters.Role, items []characters.Item) artifactOutfit567 {
	if gear == nil || role.ID < 1 || role.ID >= 65535 {
		return artifactOutfit567{}
	}
	var ids [8]uint32
	o := artifactOutfit567{role: role.ID}
	for _, it := range items {
		if it.Space != 3 || it.Slot >= 8 {
			continue
		}
		if it.ID <= 0 || it.Template == 0 || o.instances[it.Slot] != 0 {
			return artifactOutfit567{}
		}
		o.instances[it.Slot] = it.ID
		ids[it.Slot] = it.Template
		if look := it.AvatarLook; look.ID != 0 {
			o.looks[it.Slot] = look.ID
			ids[it.Slot] = look.Template
		}
	}
	kind, ok := gear.ArtifactAvatar567(role.Profession, role.Level, ids)
	if !ok {
		return artifactOutfit567{}
	}
	o.kind = byte(kind)
	return o
}

type artifactSession567 struct {
	outfit artifactOutfit567
	form   byte
	seen   map[uint16]bool
}

func (s *artifactSession567) syncOutfit(gear *catalog.PVFEquipmentLookup, role characters.Role, items []characters.Item) {
	o := equippedArtifact567(gear, role, items)
	if s.outfit != o {
		s.outfit = o
		s.form = 0
		if o.role != 0 {
			s.form = 1
		}
	}
}

func (s *artifactSession567) leaveTown() {
	if s.form > 1 {
		s.form = 1
	}
}

func (s *artifactSession567) project(body []byte) ([]byte, error) {
	if !gamewire.IsEntry565ActorBasic(body) {
		return nil, fmt.Errorf("invalid artifact avatar profile")
	}
	if s.form == 0 || s.outfit.role != int64(binary.LittleEndian.Uint16(body[183:])) {
		return gamewire.WithArtifactAvatar567(body, 0, 0xff)
	}
	return gamewire.WithArtifactAvatar567(body, s.form, s.outfit.kind)
}

// N2 mode 0 carries the form. The normal writer applies the character's
// channel, oath and emblem fields and expands the profile to 56.7 exactly
// once. Never acknowledge a change before sending the complete appearance.
func (s *artifactSession567) handle(store *characters.Store, gear *catalog.PVFEquipmentLookup, role characters.Role, body []byte, seq uint16, town bool, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	form, valid := gamewire.ParseArtifactAvatar567(body)
	log := map[string]any{"kind": "artifact_avatar567", "role": role.ID, "sequence": seq, "form": form}
	defer func() { event(log) }()
	reject := func(reason, notice string) bool {
		log["rejected"] = reason
		if notice == "" {
			return true
		}
		msg, err := gamewire.SystemNotice(uint16(role.ID), notice)
		if err != nil {
			log["error"] = err.Error()
			return true
		}
		return send(0, 12, msg) == nil
	}
	if !valid {
		return reject("invalid_request", "")
	}
	if !town {
		return reject("outside_town", "请在城镇中使用神器装扮技能。")
	}
	if s.seen[seq] {
		log["duplicate"] = true
		return true
	}
	items, err := store.Items(context.Background(), role.ID)
	if err != nil {
		log["error"] = err.Error()
		return reject("inventory", "无法读取穿戴的装扮，请稍后重试。")
	}
	s.syncOutfit(gear, role, items)
	if s.outfit.role == 0 {
		return reject("incomplete_outfit", "请穿齐同一套可召唤的神器装扮八件。")
	}
	log["avatar_type"] = s.outfit.kind
	basic, err := gamewire.UserInfoBasic565WithEquipment(uint16(role.ID), role.Name, role.Profession, role.PackedGrowth(), role.Level, items)
	if err != nil {
		log["error"] = err.Error()
		return reject("appearance", "无法刷新神器装扮外观。")
	}
	prev := s.form
	s.form = form
	if err = send(0, 2, basic); err != nil {
		s.form = prev
		log["error"] = err.Error()
		return false
	}
	if err = send(1, 1787, gamewire.ArtifactAvatarAck567(true)); err != nil {
		log["error"] = err.Error()
		return false
	}
	if s.seen == nil || len(s.seen) >= 256 {
		s.seen = make(map[uint16]bool)
	}
	s.seen[seq] = true
	log["sent"] = true
	return true
}
