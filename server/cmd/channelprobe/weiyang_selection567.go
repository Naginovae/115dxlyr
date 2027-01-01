package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
)

// Only the old selection and cancellation semantics are implemented here.
// Mode2 must never debit a ticket before the current scene wire is known.
type weiyangSelection567 struct {
	role     int64
	selected *characters.Item
	seeded   bool
}

func (w *weiyangSelection567) seed(store *characters.Store, role int64, ready bool, c *catalog.WeiyangCatalog567, send func(byte, uint16, []byte) error) error {
	if !ready || role != w.role {
		*w = weiyangSelection567{role: role}
	}
	if !ready || w.seeded {
		return nil
	}
	if _, e := store.RestoreWeiyangCompasses567(context.Background(), role, c); e != nil {
		return e
	}
	items, e := store.Items(context.Background(), role)
	if e != nil {
		return e
	}
	p, e := gamewire.CompassInventorySnapshot567(items)
	if e != nil {
		return e
	}
	if e = send(0, 13, p); e != nil {
		return e
	}
	w.seeded = true
	return nil
}
func (w *weiyangSelection567) handle(store *characters.Store, role int64, ready bool, c *catalog.WeiyangCatalog567, p []byte, send func(byte, uint16, []byte) error, event func(map[string]any)) error {
	if (len(p) != 6 && len(p) != 8) || len(p) == 8 && (p[6] != 0 || p[7] != 0) || p[1] > 2 {
		event(map[string]any{"kind": "weiyang567_unknown_request", "bytes": len(p)})
		return nil
	}
	mode := p[1]
	slot := int32(binary.LittleEndian.Uint32(p[2:]))
	reject := func(reason string) error {
		event(map[string]any{"kind": "weiyang567_rejected", "role": role, "mode": mode, "reason": reason})
		return send(1, 1783, []byte{0, 1, 0})
	}
	if !ready || c == nil {
		return reject("outside genuine loaded Weiyang town")
	}
	if e := w.seed(store, role, ready, c, send); e != nil {
		return e
	}
	if mode == 2 {
		return reject("current client scene protocol not verified; no ticket or fatigue removed")
	}
	if mode == 0 {
		if slot < 0 || slot >= 100 {
			return reject("outside compass bag")
		}
		it, _, e := store.InspectWeiyangCompass567(context.Background(), role, uint16(slot), c)
		if e != nil {
			return reject(fmt.Sprint(e))
		}
		w.selected = &it
		if e = send(0, 2043, make([]byte, 12)); e != nil {
			return e
		}
	} else {
		w.selected = nil
	}
	ack := make([]byte, 10)
	ack[0] = 1
	ack[5] = mode
	binary.LittleEndian.PutUint32(ack[6:], uint32(slot))
	return send(1, 1783, ack)
}
