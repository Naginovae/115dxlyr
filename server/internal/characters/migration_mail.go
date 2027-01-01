package characters

import (
	"encoding/binary"
	"fmt"
)

// The migration table is a private local database escrow. No raw state can be
// supplied by regular mail/GM JSON. Reject mismatched template, durability,
// count, or container rather than destructively downgrading an attachment.
func attachMigratedMailState(assets *MailAssets, raw []byte) error {
	if raw == nil {
		return nil
	}
	if len(raw) != 212 || len(assets.Items) != 1 {
		return fmt.Errorf("invalid migrated mail state")
	}
	a := &assets.Items[0]
	if !a.Equipment || (!a.IsAvatarAttachment() && (a.Avatar || a.Space != 0)) || a.Count != 1 || a.Template != binary.LittleEndian.Uint32(raw[2:6]) || a.Durability != binary.LittleEndian.Uint16(raw[11:13]) {
		return fmt.Errorf("migrated mail attachment identity mismatch")
	}
	copy(a.migratedState[:], raw)
	a.migrated = true
	return nil
}
