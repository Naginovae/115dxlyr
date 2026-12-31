package gamewire

import (
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
)

// 56.7.15 has distinct fixed-size notices for the profile, run cards,
// result and room exit. No generic event payload prefix is used here.
const (
	CloisterProfileID = 2401
	CloisterCardsID   = 2402
	CloisterResultID  = 2403
	CloisterAdvanceID = 2404
	CloisterSelect    = 2094
	CloisterContinue  = 2095
	CloisterReport    = 2096
	CloisterAllocate  = 2097
)

// The 56.7.15 channel passes the whole aligned request to the handler.
// Only accept the logical size or its exact zero-filled 8-byte alignment.
func cloisterRequestSize(b []byte, size int) bool {
	if len(b) == size {
		return true
	}
	if len(b) != (size+7)&^7 {
		return false
	}
	for _, v := range b[size:] {
		if v != 0 {
			return false
		}
	}
	return true
}

func CloisterCard(b []byte) (byte, error) {
	// Byte zero is not the floor. The current room determines the offer.
	if !cloisterRequestSize(b, 2) || b[1] == 0 || b[1] > 32 {
		return 0, fmt.Errorf("invalid cloister card")
	}
	return b[1], nil
}

func CloisterProfile(week uint16, p characters.CloisterProfile) []byte {
	b := make([]byte, 56)
	le := binary.LittleEndian
	le.PutUint16(b, week)
	le.PutUint32(b[2:], p.Best)
	le.PutUint32(b[6:], p.Weekly)
	for i, v := range p.Spent {
		le.PutUint32(b[10+i*4:], v)
	}
	le.PutUint32(b[38:], p.Available)
	le.PutUint32(b[42:], p.Floors)
	le.PutUint32(b[46:], p.Seconds)
	le.PutUint16(b[50:], p.Rate)
	return b
}
func CloisterResult(week uint16, r characters.CloisterRecord) []byte {
	b := make([]byte, 21)
	le := binary.LittleEndian
	le.PutUint16(b, week)
	le.PutUint32(b[2:], r.Floors)
	le.PutUint32(b[6:], r.Seconds)
	le.PutUint16(b[10:], r.Rate)
	le.PutUint32(b[12:], r.Score)
	le.PutUint32(b[16:], r.Gain)
	if r.Improved {
		b[20] = 1
	}
	return b
}
func CloisterAllocation(b []byte) ([7]uint32, error) {
	var set [7]uint32
	if !cloisterRequestSize(b, 33) || b[1] != 1 && b[1] != 2 {
		return set, fmt.Errorf("invalid cloister allocation")
	}
	if b[1] == 1 {
		for i := range set {
			set[i] = binary.LittleEndian.Uint32(b[5+4*i:])
		}
	}
	return set, nil
}
func CloisterRate(b []byte) (uint16, error) {
	if !cloisterRequestSize(b, 21) {
		return 0, fmt.Errorf("invalid counter report")
	}
	le := binary.LittleEndian
	rate, all, success := le.Uint16(b[1:]), le.Uint32(b[3:]), le.Uint32(b[7:])
	if rate > 1000 || success > all || all > 1000000 || all == 0 && rate != 0 {
		return 0, fmt.Errorf("invalid counter totals")
	}
	if all > 0 {
		expected := uint64(success) * 1000 / uint64(all)
		if uint64(rate) > expected+1 || uint64(rate)+1 < expected {
			return 0, fmt.Errorf("inconsistent counter rate")
		}
	}
	return rate, nil
}
