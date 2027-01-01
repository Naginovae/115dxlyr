package gamewire

import (
	"encoding/binary"
	"fmt"
)

// WithArtifactAvatar567 updates the shared mode-0 body before ActorBasic567.
// 56.7.15.0: 0x143cf2f32 copies 0x14F421E85/86 to +0x66a/66b.
// 0x143d3fc49 reads the pair and checks the -1 sentinel and default form.
// These state offsets precede the four bytes inserted at wire offset 183.
func WithArtifactAvatar567(body []byte, form, kind byte) ([]byte, error) {
	if !IsEntry565ActorBasic(body) {
		return nil, fmt.Errorf("artifact avatar: invalid actor profile")
	}
	actor := binary.LittleEndian.Uint16(body[183:])
	if actor == 0 || actor == 0xffff {
		return nil, fmt.Errorf("artifact avatar: invalid actor")
	}
	if form == 0 && kind != 0xff || form != 0 && (form > 3 || kind > 127) {
		return nil, fmt.Errorf("artifact avatar: invalid form %d and type %d", form, kind)
	}
	out := append([]byte(nil), body...)
	out[5+133], out[5+134] = form, kind
	return out, nil
}

// ParseArtifactAvatar567 reads C1787. The 56.7.15 client sent a non-zero,
// opaque prefix for both observed forms, so only the second DWORD specifies
// the requested appearance. No equipment identity comes from this message.
func ParseArtifactAvatar567(body []byte) (byte, bool) {
	if len(body) != 16 || binary.LittleEndian.Uint64(body[8:]) != 0 {
		return 0, false
	}
	form := binary.LittleEndian.Uint32(body[4:])
	if form < 1 || form > 3 {
		return 0, false
	}
	return byte(form), true
}

// ArtifactAvatarAck567 follows Cn115ArtifactAvatarHandler. Send the refreshed
// mode-0 appearance first, then a 16-byte success. Rejections have no sourced
// response body and callers must skip sending nil.
func ArtifactAvatarAck567(ok bool) []byte {
	if !ok {
		return nil
	}
	out := make([]byte, 16)
	out[0] = 1
	return out
}

// WithTownArtifactCloneVisual565 is a display-only equivalent of the
// C# TownArtifactAppearance. A complete artifact outfit must have already
// resolved all owned source pieces. Verify the same link from the emitted
// mode-0 row before substituting the visible template.
func WithTownArtifactCloneVisual565(body []byte, clones, looks [8]uint32) ([]byte, error) {
	if !IsEntry565ActorBasic(body) {
		return nil, fmt.Errorf("invalid artifact clone appearance body")
	}
	if clones == ([8]uint32{}) {
		return body, nil
	}
	n := int(binary.LittleEndian.Uint32(body[185:189]))
	countPos := 195 + n
	if countPos < 0 || countPos >= len(body) {
		return nil, fmt.Errorf("invalid artifact avatar row count")
	}
	count := int(body[countPos])
	end := countPos + 1 + count*actorBasic565EquipmentRowSize
	if end > len(body) {
		return nil, fmt.Errorf("invalid artifact avatar row range")
	}
	out := append([]byte(nil), body...)
	for off := countPos + 1; off < end; off += actorBasic565EquipmentRowSize {
		row := out[off : off+35]
		slot := row[0]
		// Current mode0 writer always uses zero extension. A different
		// extension shape is not this projection and remains untouched.
		if binary.LittleEndian.Uint32(row[5:9]) != 0 {
			return body, nil
		}
		if slot >= 8 || clones[slot] == 0 {
			continue
		}
		if looks[slot] == 0 || binary.LittleEndian.Uint32(row[1:5]) != clones[slot] || binary.LittleEndian.Uint32(row[22:26]) != looks[slot] {
			return body, nil
		}
		binary.LittleEndian.PutUint32(row[1:5], looks[slot])
		// The primary template remains the real artifact model used to
		// recognize its set. Preserve the verified existing source ID too:
		// native 56.7 UI checks charinfo+0x1c0 (row look) against the
		// source item before consulting N1437. Clearing it makes all
		// currently-used source markers disappear on the eighth piece.
	}
	return out, nil
}
