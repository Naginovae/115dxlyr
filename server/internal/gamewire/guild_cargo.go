package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
)

func GuildCargo261CN(cap int, rows []characters.GuildCargoStack) ([]byte, error) {
	if cap <= 0 || cap > 128 || len(rows) > cap {
		return nil, fmt.Errorf("invalid guild cargo capacity")
	}
	b := binary.LittleEndian.AppendUint32([]byte{1}, uint32(cap))
	b = binary.LittleEndian.AppendUint16(b, uint16(len(rows)))
	seen := map[uint16]bool{}
	for _, v := range rows {
		if int(v.Slot) >= cap || seen[v.Slot] || v.Template <= 1 || v.Count == 0 {
			return nil, fmt.Errorf("invalid guild cargo stack")
		}
		seen[v.Slot] = true
		if v.State != nil {
			if v.Count != 1 || len(v.State) != 212 || binary.LittleEndian.Uint16(v.State) != v.Slot || binary.LittleEndian.Uint32(v.State[2:]) != v.Template {
				return nil, fmt.Errorf("invalid guild cargo equipment state")
			}
			b = append(b, v.State...)
			continue
		}
		row := InventoryStateRecord(characters.Item{Slot: v.Slot, Template: v.Template, Quantity: v.Count})
		b = append(b, row[:]...)
	}
	return b, nil
}
func GuildCargo262CN(rows []characters.GuildCargoLog) ([]byte, error) {
	if len(rows) > 50 {
		return nil, fmt.Errorf("guild cargo history too large")
	}
	b := binary.LittleEndian.AppendUint32([]byte{1}, uint32(len(rows)))
	for _, v := range rows {
		if v.At <= 0 || v.At > 4294967295 || v.Item == 0 || v.Count == 0 {
			return nil, fmt.Errorf("invalid guild cargo history")
		}
		row := make([]byte, 57)
		name, e := guildNamedBytes(v.Name, 30)
		if e != nil {
			return nil, e
		}
		copy(row, name)
		row[30] = v.Action
		binary.LittleEndian.PutUint32(row[31:], uint32(v.At))
		binary.LittleEndian.PutUint32(row[35:], v.Item)
		binary.LittleEndian.PutUint32(row[39:], v.Count)
		b = append(b, row...)
	}
	return b, nil
}
