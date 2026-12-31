package gamewire

import (
	"encoding/binary"
	"fmt"

	"dnflocal/internal/characters"
)

// C2382 byte 0 is opaque. The logical nine-byte request can be block padded.
func DecodeOathSelection(p []byte) (*characters.OathNodeSelection, error) {
	if len(p) != 9 && len(p) != 16 {
		return nil, fmt.Errorf("invalid C2382 length %d", len(p))
	}
	return &characters.OathNodeSelection{
		Item:   binary.LittleEndian.Uint32(p[1:]),
		Choice: binary.LittleEndian.Uint32(p[5:]),
	}, nil
}

func OathSelectionResult(success bool) RaidPacket {
	b := make([]byte, 16)
	if success {
		b[0] = 1
	} else {
		binary.LittleEndian.PutUint16(b[1:], 1)
	}
	return RaidPacket{Kind: 1, ID: 2382, Body: b}
}

// N2833 is 16 bytes. Leave bytes 4..14 at the reference's unreinforced
// default until a verified reinforcement state is available.
func OathSelectionSnapshot(choice uint32) RaidPacket {
	b := make([]byte, 16)
	binary.LittleEndian.PutUint32(b, choice)
	return RaidPacket{Kind: 0, ID: 2833, Body: b}
}

// SetActorDetailOath565 synchronizes the last 15 bytes of the CN 252-byte
// town state with N2833. A zero choice clears the old oath on unequip.
func SetActorDetailOath565(body []byte, choice uint32) error {
	if !IsEntry565ActorDetail(body) {
		return fmt.Errorf("oath: invalid 56.5 actor detail")
	}
	copy(body[5+237:5+252], OathSelectionSnapshot(choice).Body[:15])
	return nil
}
