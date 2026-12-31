package gamewire

import (
	"encoding/binary"
	"fmt"
)

// CMD40 is a solo death report. The first four bytes are the location,
// not an actor ID. The session owns the actor and the current map.
func DeathPosition(p []byte) (uint16, uint16, error) {
	if len(p) != 16 || binary.LittleEndian.Uint16(p[4:]) != 0 {
		return 0, 0, fmt.Errorf("invalid solo death report")
	}
	return binary.LittleEndian.Uint16(p), binary.LittleEndian.Uint16(p[2:]), nil
}

func ReviveTarget(p []byte) (uint16, error) {
	if len(p) != 8 {
		return 0, fmt.Errorf("invalid revive request length")
	}
	return binary.LittleEndian.Uint16(p), nil
}

// NOTI32 carries the same coordinates for death and revival. Death itself
// has no command response. Reviving also needs a CMD41 acknowledgement.
func CharacterLifeState(actor uint16, alive bool, x, y uint16) []byte {
	body := make([]byte, 8)
	binary.LittleEndian.PutUint16(body, actor)
	if alive {
		body[2] = 1
	}
	binary.LittleEndian.PutUint16(body[4:], x)
	binary.LittleEndian.PutUint16(body[6:], y)
	return body
}

func ReviveSuccess(actor uint16) []byte {
	body := make([]byte, 8)
	body[0] = 1
	binary.LittleEndian.PutUint16(body[1:], actor)
	return body
}
func ReviveFailure() []byte { return []byte{0, 22, 0, 0, 0, 0, 0, 0} }

// CharacterLifeCn115.CoinUpdate uses the dedicated main-bag wallet, even
// for a zero balance. Its 212-byte row has a final zero after the record.
func ReviveCoinUpdate(remaining uint32) []byte {
	return append(ItemList(0, []ItemRecord{CurrencyRecord(1, 1, remaining)}, false), 0)
}
