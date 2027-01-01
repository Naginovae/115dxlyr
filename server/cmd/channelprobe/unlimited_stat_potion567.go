package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
)

// A success on C44 dispatches the real client script (stat appendage, APID,
// cooldown and auto-use); no synthetic buff icons or N2 stat duplication.
// sceneReady must exclude dead/not-loaded dungeons and unrelated UI scenes.
func handleUnlimitedStatPotion567(store *characters.Store, role int64, source *catalog.UpgradeTicketCatalog, body []byte, sceneReady bool, state *medicineSession, seq uint16) ([]entryPacket, bool, error) {
	if len(body) < 11 {
		return nil, false, nil
	}
	id := binary.LittleEndian.Uint32(body[7:])
	rule, handled, e := source.UnlimitedStatPotion567(id)
	if !handled {
		return nil, false, nil
	}
	if e != nil {
		return nil, true, e
	}
	if len(body) != 16 || body[2] != 0 || body[15] != 0 || binary.LittleEndian.Uint32(body[11:]) != 0 || !sceneReady {
		return nil, true, fmt.Errorf("unsupported unlimited potion scene or request")
	}
	if state != nil && state.lastRole == role && state.lastSeq == seq {
		return nil, true, errRepeatedMedicine
	}
	slot := binary.LittleEndian.Uint16(body)
	item, e := store.UseUnlimitedStatPotion567(context.Background(), role, slot, rule)
	if e != nil {
		return nil, true, e
	}
	if state != nil {
		state.lastRole, state.lastSeq = role, seq
	}
	ack := make([]byte, 32)
	ack[0] = 1
	copy(ack[1:], body[:11])
	return []entryPacket{{"unlimited_stat_potion_native", 1, 44, ack}, {"unlimited_stat_potion_inventory", 0, 14, gamewire.ItemList(0, []gamewire.ItemRecord{gamewire.StoredItemRecord(item)}, false)}}, true, nil
}
