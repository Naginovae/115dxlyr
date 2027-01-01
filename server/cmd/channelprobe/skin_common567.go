package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"
)

type skinSelectRequest567 struct {
	Category, Context uint32
	IDs               [20]uint32
}

// Native 56.7.15 N1545 (1472dee90) has asymmetric row widths: character
// weapon records are u32, ALL account records read eight bytes. We never
// publish account weapon ownership, since selection is character-specific.
func skinOwnedPacket567(page byte, character, account []uint32, expiry ...map[uint32]uint32) (entryPacket, error) {
	if page > 9 || len(character) > 65535 || len(account) > 65535 || page == 4 && len(account) != 0 {
		return entryPacket{}, fmt.Errorf("invalid skin ownership page or count")
	}
	charIDs := slices.Clone(character)
	acctIDs := slices.Clone(account)
	slices.Sort(charIDs)
	slices.Sort(acctIDs)
	seen := map[uint32]bool{}
	for _, list := range [][]uint32{charIDs, acctIDs} {
		for _, id := range list {
			if id == 0 || id == ^uint32(0) || seen[id] {
				return entryPacket{}, fmt.Errorf("invalid/duplicate skin ownership ID %d", id)
			}
			seen[id] = true
		}
	}
	width := 8
	if page == 4 {
		width = 4
	}
	b := make([]byte, (5+width*len(charIDs)+8*len(acctIDs)+5+7)&^7)
	b[0] = page
	le := binary.LittleEndian
	le.PutUint16(b[1:], uint16(len(charIDs)))
	at := 3
	for _, id := range charIDs {
		le.PutUint32(b[at:], id)
		if width == 8 && len(expiry) != 0 {
			le.PutUint32(b[at+4:], expiry[0][id])
		}
		at += width
	}
	le.PutUint16(b[at:], uint16(len(acctIDs)))
	at += 2
	for _, id := range acctIDs {
		le.PutUint32(b[at:], id)
		if len(expiry) != 0 {
			le.PutUint32(b[at+4:], expiry[0][id])
		}
		at += 8
	}
	return entryPacket{"skin_owned", 0, 1545, b}, nil
}

func skinSelectWidth567(category uint32) int {
	switch category {
	case 0:
		return 3
	case 1:
		return 20
	case 3:
		return 4
	case 2, 4, 6, 7, 8:
		return 1
	default:
		return 0
	}
}

// Native 1472ddbf0: 0 has three fixed IDs then raid list; 1 has two
// counted awakening lists (second awakening array before first); 3 has
// four fixed emoticon slots. 9 uses a distinct four-ID plus list layout
// with no corresponding legacy C1565 ACK dispatch, intentionally excluded.
func skinSelectedPacket567(category uint32, ids, raid []uint32) (entryPacket, error) {
	width := skinSelectWidth567(category)
	if width == 0 || len(ids) != width || category != 0 && len(raid) != 0 || len(raid) > 65535 {
		return entryPacket{}, fmt.Errorf("invalid skin selection category/extent")
	}
	for _, id := range ids {
		if id == ^uint32(0) {
			return entryPacket{}, fmt.Errorf("invalid selected skin ID")
		}
	}
	seen := map[uint32]bool{}
	for _, id := range raid {
		if id == 0 || id == ^uint32(0) || seen[id] {
			return entryPacket{}, fmt.Errorf("invalid selected raid skin IDs")
		}
		seen[id] = true
	}
	le := binary.LittleEndian
	b := []byte{byte(category)}
	if category == 1 {
		for _, list := range [][]uint32{ids[10:], ids[:10]} {
			n := 0
			for _, id := range list {
				if id != 0 {
					n++
				}
			}
			b = le.AppendUint16(b, uint16(n))
			for _, id := range list {
				if id != 0 {
					b = le.AppendUint32(b, id)
				}
			}
		}
	} else {
		for _, id := range ids {
			b = le.AppendUint32(b, id)
		}
		if category == 0 {
			b = le.AppendUint16(b, uint16(len(raid)))
			for _, id := range raid {
				b = le.AppendUint32(b, id)
			}
		}
	}
	b = append(b, make([]byte, ((len(b)+5+7)&^7)-len(b))...)
	return entryPacket{"skin_selected", 0, 1546, b}, nil
}

func parseSkinSelect567(body []byte) (skinSelectRequest567, error) {
	var r skinSelectRequest567
	if len(body) != 88 {
		return r, fmt.Errorf("invalid skin selection request length")
	}
	le := binary.LittleEndian
	r.Category = le.Uint32(body)
	r.Context = le.Uint32(body[4:])
	w := skinSelectWidth567(r.Category)
	if w == 0 || r.Context != 0 && !(r.Category == 0 && r.Context == 4) {
		return r, fmt.Errorf("unsupported skin selection category/context")
	}
	for i := range r.IDs {
		r.IDs[i] = le.Uint32(body[8+i*4:])
		if r.IDs[i] == ^uint32(0) || i >= w && r.IDs[i] != 0 {
			return r, fmt.Errorf("invalid skin selection ID/extent")
		}
	}
	if r.Context == 4 && (r.IDs[0] == 0 || r.IDs[1] != 0 || r.IDs[2] != 0) {
		return r, fmt.Errorf("invalid raid selection extent")
	}
	return r, nil
}

func skinSelectAck567(body []byte) (entryPacket, error) {
	if _, err := parseSkinSelect567(body); err != nil {
		return entryPacket{}, err
	}
	b := make([]byte, 96)
	b[0] = 1
	copy(b[1:], body)
	return entryPacket{"skin_applied", 1, 1565, b}, nil
}

// C507 registration uses 80 bytes, actual owned source in bag space0,
// and count=1. Native type C7 (199) confirmed with weapon skin capture;
// legacy 169/198 are accepted only by the category-specific PVF checker.
// This helper verifies envelope, NOT eligibility, ownership or consumption.
func parseSkinRegister567(body []byte) (slot uint16, action uint32, err error) {
	if len(body) != 80 {
		return 0, 0, fmt.Errorf("invalid skin registration request length")
	}
	le := binary.LittleEndian
	slot = le.Uint16(body)
	action = le.Uint32(body[7:])
	if slot < 3 || (action != 169 && action != 198 && action != 199) {
		return 0, 0, fmt.Errorf("unsupported skin registration source/action")
	}
	var want [80]byte
	le.PutUint16(want[:], slot)
	le.PutUint32(want[7:], action)
	want[63] = 1
	if !bytes.Equal(want[:], body) {
		return 0, 0, fmt.Errorf("invalid skin registration envelope")
	}
	return slot, action, nil
}

func skinRegisterAck567(body []byte) (entryPacket, error) {
	slot, action, err := parseSkinRegister567(body)
	if err != nil {
		return entryPacket{}, err
	}
	b := make([]byte, 16)
	b[0] = 1
	binary.LittleEndian.PutUint16(b[1:], slot)
	binary.LittleEndian.PutUint32(b[4:], action)
	binary.LittleEndian.PutUint32(b[8:], 1)
	return entryPacket{"skin_registered", 1, 507, b}, nil
}
