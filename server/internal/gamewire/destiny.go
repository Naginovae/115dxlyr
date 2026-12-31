package gamewire

import (
	"encoding/binary"

	"dnflocal/internal/characters"
)

const DestinyEvent = 4171

// CN 115 N2047 has separate records for the account and for a single run.
func DestinyStatus(p characters.DestinyProfile) []byte {
	b := make([]byte, 178)
	put := binary.LittleEndian.PutUint32
	put(b[1:], uint32(p.Angel))
	for i := 0; i < 7; i++ {
		put(b[17+8*i:], uint32(i+1))
		put(b[21+8*i:], uint32(p.Bless[i]))
		put(b[77+8*i:], uint32(i+1))
		put(b[81+8*i:], uint32(p.Sins[i]))
	}
	put(b[73:], uint32(p.SinCost()))
	for i, item := range p.Relics {
		put(b[134+4*i:], item)
	}
	if p.BookPaid && p.StoryViewed == 6 {
		b[150] = 1
	}
	if p.StoryViewed >= p.Chapters {
		b[151] = 1
	}
	put(b[152:], uint32(max(0, min(p.Chapters-1, 5))))
	for i := 0; i < min(p.Chapters, 6); i++ {
		b[156+i] = 1
	}
	if p.FinalCleared {
		put(b[170:], 1)
	}
	return b
}

func DestinyResult(completed, earned int, chests [5]uint32) []byte {
	b := make([]byte, 57)
	b[0] = 1
	put := binary.LittleEndian.PutUint32
	put(b[1:], uint32(completed))
	put(b[5:], uint32(earned))
	for i, item := range chests {
		if item == 0 {
			item = 0xffffffff
		} else {
			put(b[13+8*i:], 1)
		}
		put(b[9+8*i:], item)
	}
	return b
}

// S681 echoes at most ten caller words. The event id follows the two-byte
// error only in the failure form.
func DestinyReply(request []byte, accepted bool) []byte {
	b := make([]byte, 48)
	at := 1
	if accepted {
		b[0] = 1
	} else {
		binary.LittleEndian.PutUint16(b[1:], 19)
		at = 3
	}
	binary.LittleEndian.PutUint32(b[at:], DestinyEvent)
	if len(request) >= 4 {
		copy(b[at+4:at+44], request[4:])
	}
	return b
}
