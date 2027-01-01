package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
)

// Both C44 and C507 carry their source slot at bytes 0..2 (space at 2).
// C507 bytes 7..11 are an action, not a template. Resolve ownership first;
// the client cannot bypass the protection with a zero/forged item ID.
func protectedDelezieVoucherUse567(store *characters.Store, role int64, source *catalog.UpgradeTicketCatalog, op uint16, p []byte) (bool, error) {
	if op != 44 && op != 507 {
		return false, nil
	}
	if len(p) < 11 || p[2] != 0 {
		return false, nil
	}
	if op == 44 && source.IsDelezieUpgradeVoucher567(binary.LittleEndian.Uint32(p[7:])) {
		return true, nil
	}
	slot := binary.LittleEndian.Uint16(p)
	template, e := store.BagStackableTemplate567(context.Background(), role, slot)
	if e != nil {
		return false, e
	}
	return template != 0 && source.IsDelezieUpgradeVoucher567(template), nil
}
