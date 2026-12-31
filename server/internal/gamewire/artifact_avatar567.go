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
	// The town summon uses the eight visible models directly. Only project
	// completed sets here; mode 1 and the bag keep the actual clone items.
	if form != 0 {
		countPos := 195 + int(binary.LittleEndian.Uint32(body[185:189]))
		if countPos >= len(out) || countPos+1+int(out[countPos])*actorBasic565EquipmentRowSize > len(out) {
			return nil, fmt.Errorf("artifact avatar: invalid appearance rows")
		}
		for i := 0; i < int(out[countPos]); i++ {
			row := out[countPos+1+i*actorBasic565EquipmentRowSize:]
			if row[0] < 8 && binary.LittleEndian.Uint32(row[22:26]) != 0 {
				copy(row[1:5], row[22:26])
				clear(row[22:26])
			}
		}
	}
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
