package gamewire

import (
	"encoding/binary"
	"fmt"
	"math"

	"dnflocal/internal/characters"
)

// SystemMailCn115 (56.0.21) has separate layouts from the 55 mail composer.
func DecodeCNMailOpen(body []byte) (byte, error) {
	if len(body) != 16 || body[0] > 1 {
		return 0, fmt.Errorf("invalid CN mailbox selection")
	}
	return body[0], nil
}

func CNMailOpen(kind byte) []byte {
	b := make([]byte, 16)
	b[0], b[1] = 1, kind
	return b
}

func DecodeCNMailClaim(body []byte) ([]uint64, error) {
	if len(body) < 16 || body[0] != 0 {
		return nil, fmt.Errorf("unsupported CN mail action")
	}
	n := binary.LittleEndian.Uint32(body[1:])
	if n == 0 || n > characters.CNMailLimit || len(body) != 8+8*int(n) {
		return nil, fmt.Errorf("invalid CN mail count")
	}
	for _, v := range body[len(body)-3:] {
		if v != 0 {
			return nil, fmt.Errorf("invalid CN mail padding")
		}
	}
	seen := make(map[uint64]bool, n)
	ids := make([]uint64, n)
	for i := range ids {
		id := binary.LittleEndian.Uint64(body[5+8*i:])
		if id == 0 || id > math.MaxInt64 || seen[id] {
			return nil, fmt.Errorf("invalid CN mail id")
		}
		seen[id], ids[i] = true, id
	}
	return ids, nil
}

func padCNMail(b []byte) []byte {
	return append(b, make([]byte, (-len(b))&7)...)
}

func CNMailClaim(ids []uint64) []byte {
	b := binary.LittleEndian.AppendUint32([]byte{1, 0}, uint32(len(ids)))
	for _, id := range ids {
		b = binary.LittleEndian.AppendUint64(b, 0)
		b = binary.LittleEndian.AppendUint64(b, id)
		b = binary.LittleEndian.AppendUint32(b, 0)
	}
	return padCNMail(b)
}

func CNMailRemove(ids []uint64) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(len(ids)))
	for _, id := range ids {
		b = binary.LittleEndian.AppendUint64(b, id)
	}
	return padCNMail(b)
}

func CNMailFailure(code uint16) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b[1:], code)
	return b
}

func CNMailAlarm(count int) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint16(b, uint16(count))
	return b
}

// N97 embeds the stack count or equipment data and durability twice. Use
// the very same item state as N13, including permanent-item presentation.
func CNMailList(mails []characters.CNMail) ([]byte, error) {
	if len(mails) > characters.CNMailLimit {
		return nil, fmt.Errorf("CN mailbox exceeds one page")
	}
	b := []byte{byte(len(mails)), 0}
	for _, m := range mails {
		if m.ID == 0 || m.ID > math.MaxInt64 || m.Sender == "" || m.Lifetime == 0 || !m.Supported() {
			return nil, fmt.Errorf("invalid CN attachment for mail %d", m.ID)
		}
		b = binary.LittleEndian.AppendUint64(b, m.ID)
		b = binary.LittleEndian.AppendUint32(b, 0)
		var err error
		if b, err = appendMailText(b, m.Sender, 30); err != nil {
			return nil, err
		}
		a := m.Attachment
		var row ItemRecord
		if a.Equipment {
			slot := uint16(9)
			if a.IsAvatarAttachment() {
				slot = 0
			}
			row = StoredItemRecord(a.EquipmentItem(slot))
		} else if a.Template != 0 {
			first, _, _ := characters.StackableSlotRange(a.Kind)
			row = StoredItemRecord(characters.Item{Slot: first, Template: a.Template, Quantity: a.Count})
		}
		b = binary.LittleEndian.AppendUint32(b, m.Gold)
		b = binary.LittleEndian.AppendUint32(b, a.Template)
		b = append(b, 0)
		b = append(b, row[6:10]...)
		b = append(b, row[11:13]...)
		b = append(b, make([]byte, 9)...)
		b = append(b, row[:]...)
		// Native N97 uses two length-prefixed avatar blocks and a suffix
		// before lifetime. New GM avatars have no socket/dye auxiliary data.
		if a.IsAvatarAttachment() {
			b = append(b, make([]byte, 12)...)
		}
		b = binary.LittleEndian.AppendUint32(b, m.Lifetime)
		b = append(b, make([]byte, 9)...)
	}
	return padCNMail(append(b, 0, 0, 0, 0)), nil
}
