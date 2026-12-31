package gamewire

import (
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"strings"
	"unicode"
)

// C17 type 0x4e is the only observed outgoing speaker request. An incoming
// broadcast with a different type does not identify another paid request.
const ServerMegaphoneChat byte = 0x4e

// ServerMegaphone builds and validates the entire message before payment.
// The explicit local shortcut uses CN56's N12 chat display independently of
// the native N118 format, whose text-only layout is from the 115US sample.
func ServerMegaphone(kind, server, channel byte, speaker characters.Role, text string) (uint16, []byte, error) {
	if speaker.ID < 1 || speaker.ID > 65535 || speaker.Name == "" ||
		strings.TrimSpace(text) == "" || strings.IndexFunc(text, unicode.IsControl) >= 0 {
		return 0, nil, fmt.Errorf("invalid megaphone message")
	}
	if kind == 0 || kind == 3 {
		body, err := SystemNotice(uint16(speaker.ID), "[服务器喇叭] "+speaker.Name+"："+text)
		return 12, body, err
	}
	if kind != ServerMegaphoneChat {
		return 0, nil, fmt.Errorf("unknown megaphone chat type")
	}
	// Origin, speaker, message and a final adventure name (unset on local).
	out := binary.LittleEndian.AppendUint16([]byte{kind, 1, server, channel}, uint16(speaker.ID))
	out, err := appendMailText(out, speaker.Name, 20)
	if err != nil {
		return 0, nil, err
	}
	out, err = appendMailText(out, text, 256)
	if err != nil {
		return 0, nil, err
	}
	out, err = appendMailText(out, "", 17)
	return 118, out, err
}
