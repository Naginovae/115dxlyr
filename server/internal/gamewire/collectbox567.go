package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"

	"dnflocal/internal/characters"
)

// These layouts were observed in the original working CN 56.0.21 source,
// CollectBoxHandler.cs and CollectBoxSync.cs. They are NOT confirmed in CN
// 56.7.15 yet. The gateway requires a dedicated opt-in until a live test.
const (
	CollectBoxSelect567 uint16 = 1015
	CollectBoxPlace567  uint16 = 1016
	CollectBoxTake567   uint16 = 1017
	CollectBoxExtend567 uint16 = 1018
	CollectBoxNotify567 uint16 = 1018
	// Old client used 2037-12-31 for the permanent expiration presentation,
	// keeping its value within the signed timestamp range.
	CollectBoxWirePermanent567 uint32 = 2145916800
)

type CollectBoxRequest567 struct {
	Box, Space byte
	Slot       uint16
	Item       uint32
}

func CollectBoxCommand567(id uint16) bool {
	return id >= CollectBoxSelect567 && id <= CollectBoxExtend567
}
func DecodeCollectBox567(id uint16, b []byte) (CollectBoxRequest567, error) {
	var r CollectBoxRequest567
	zero := func(v []byte) bool {
		for _, x := range v {
			if x != 0 {
				return false
			}
		}
		return true
	}
	switch id {
	case CollectBoxSelect567:
		if len(b) != 8 || !zero(b[1:]) {
			return r, fmt.Errorf("unconfirmed collectbox select envelope (%d bytes)", len(b))
		}
		r.Box = b[0]
	case CollectBoxPlace567, CollectBoxExtend567:
		if len(b) != 8 || b[1] != 0 {
			return r, fmt.Errorf("unconfirmed collectbox item envelope (%d bytes)", len(b))
		}
		r.Box, r.Space, r.Slot, r.Item = b[0], b[1], binary.LittleEndian.Uint16(b[2:]), binary.LittleEndian.Uint32(b[4:])
		if r.Slot > math.MaxInt16 || r.Item == 0 || r.Item == math.MaxUint32 {
			return r, fmt.Errorf("invalid collectbox item address")
		}
	case CollectBoxTake567:
		if len(b) != 16 || !zero(b[5:]) {
			return r, fmt.Errorf("unconfirmed collectbox take envelope (%d bytes)", len(b))
		}
		r.Box, r.Item = b[0], binary.LittleEndian.Uint32(b[1:])
		if r.Item == 0 || r.Item == math.MaxUint32 {
			return r, fmt.Errorf("invalid collectbox take identity")
		}
	default:
		return r, fmt.Errorf("not a collectbox command %d", id)
	}
	if r.Box == 0 {
		return r, fmt.Errorf("invalid collectbox id")
	}
	return r, nil
}
func CollectBoxExpiryWire567(expiry int64) (uint32, error) {
	if expiry == characters.CollectBoxPermanentExpiry567 {
		return CollectBoxWirePermanent567, nil
	}
	if expiry <= 0 || expiry > math.MaxInt32 {
		return 0, fmt.Errorf("unsupported collectbox expiration")
	}
	return uint32(expiry), nil
}

// Deliberately only one record: original client successfully lit actual
// stored items with this exact shape, whereas multi-record packets did not.
func CollectBoxSnapshotWire567(s characters.CollectBoxSnapshot567) ([]byte, error) {
	if s.Box == 0 || len(s.Items) > 32 {
		return nil, fmt.Errorf("invalid selected collectbox snapshot")
	}
	expiry, e := CollectBoxExpiryWire567(s.ExpiresAt)
	if e != nil {
		return nil, e
	}
	b := []byte{s.Box, 1, s.Box}
	b = binary.LittleEndian.AppendUint32(b, expiry)
	b = append(b, byte(len(s.Items)))
	seen := map[uint32]bool{}
	for _, item := range s.Items {
		if item == 0 || item == math.MaxUint32 || seen[item] {
			return nil, fmt.Errorf("invalid collectbox snapshot item")
		}
		seen[item] = true
		b = binary.LittleEndian.AppendUint32(b, item)
	}
	return b, nil
}
func CollectBoxReply567(cmd uint16, r CollectBoxRequest567, s characters.CollectBoxSnapshot567, success bool) ([]byte, error) {
	l := 8
	if cmd == CollectBoxTake567 {
		l = 16
	} else if cmd != CollectBoxSelect567 && cmd != CollectBoxPlace567 {
		return nil, fmt.Errorf("unconfirmed collectbox reply opcode %d", cmd)
	}
	b := make([]byte, l)
	if !success {
		return b, nil
	}
	if s.Box != r.Box || s.Box == 0 {
		return nil, fmt.Errorf("collectbox reply state mismatch")
	}
	b[0], b[1] = 1, s.Box
	switch cmd {
	case CollectBoxSelect567:
		expiry, e := CollectBoxExpiryWire567(s.ExpiresAt)
		if e != nil {
			return nil, e
		}
		binary.LittleEndian.PutUint32(b[4:], expiry)
	case CollectBoxPlace567:
		binary.LittleEndian.PutUint16(b[2:], r.Slot)
		binary.LittleEndian.PutUint32(b[4:], r.Item)
	case CollectBoxTake567:
		binary.LittleEndian.PutUint32(b[4:], r.Item)
	}
	return b, nil
}
