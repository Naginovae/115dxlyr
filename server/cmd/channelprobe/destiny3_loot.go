package main

import (
	"encoding/binary"
	"fmt"
	"math"

	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
)

// The account receipt is durable at C1945, before the drop actor reports
// death. C39 and C43 only present that receipt in this instance. Leaving
// without picking it up is safe, including on a broken connection.
type destiny3RelicDrop struct {
	item, object uint32
	picked       bool
}

func (r *destiny3Run) bossDrop() *destiny3RelicDrop {
	if r == nil || r.scene == nil || r.scene.Actor == 0 || r.scene.Actor == math.MaxUint16 ||
		!inDestiny3(r.scene, int64(r.scene.Actor)) || !r.scene.Loaded || r.scene.PlayerDead() ||
		r.completed < 1 || r.completed > len(r.relics) || r.last >= 0 || r.finished {
		return nil
	}
	d := &r.relics[r.completed-1]
	if d.item == 0 || d.picked || r.rules == nil || r.rules.rewards == nil || r.rules.rewards.Relics[d.item] == 0 {
		return nil
	}
	return d
}

func (r *destiny3Run) retireMonster(body []byte) ([]gamewire.RaidPacket, error) {
	if r == nil || r.scene == nil || !r.scene.Active || !r.scene.Loaded || len(body) < 64 || len(body) > 4096 {
		return nil, fmt.Errorf("invalid destiny III active actor record")
	}
	entityID := binary.LittleEndian.Uint16(body)
	if entityID < 4096 || entityID == math.MaxUint16 {
		return nil, fmt.Errorf("invalid destiny III entity")
	}
	packets, err := retireDestinyMonster(body)
	if err != nil {
		return packets, err
	}
	d := r.bossDrop()
	if d == nil || d.object != 0 || binary.LittleEndian.Uint16(body[4:]) != r.scene.Actor {
		return packets, nil
	}
	// The script spawns an item-drop actor, distinct from the wave boss.
	// Use its scene identity, never a template or quantity from C39.
	entity := binary.LittleEndian.Uint16(body)
	if entity < 4096 || entity == math.MaxUint16 {
		return packets, nil
	}
	object, slot, err := r.scene.AllocateSceneDrop()
	if err != nil {
		return packets, err
	}
	row := gamewire.EquipmentRecord(slot, d.item, 0)
	binary.LittleEndian.PutUint32(row[6:], 1)
	binary.LittleEndian.PutUint32(row[56:], math.MaxInt32)
	d.object = object
	packets[1].Body = gamewire.MonsterItemDrop(entity, object, r.scene.Actor, row)
	return packets, nil
}

func (r *destiny3Run) pickupRelic(body []byte) ([]gamewire.RaidPacket, bool) {
	d := r.bossDrop()
	if d == nil || d.object == 0 || len(body) < 21 || len(body) > 32 || binary.LittleEndian.Uint32(body) != d.object {
		return []gamewire.RaidPacket{{Kind: 1, ID: 43, Body: tutorial.PickupRefusal(21).Body}}, false
	}
	d.picked = true
	// Keep the picker for the animation, but no normal bag recipient or
	// bag slot. The account's event inventory is delivered in N2047.
	notice := gamewire.PickupNotice(d.object, r.scene.Actor, math.MaxUint16)
	binary.LittleEndian.PutUint16(notice[14:], math.MaxUint16)
	return []gamewire.RaidPacket{{Kind: 1, ID: 43, Body: []byte{1}}, {ID: 39, Body: notice}}, true
}
