package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
)

// CN567, C64: four-byte header, 7 x 57 bytes, zero
// aligned to 408. Only services without avatar/option choices are accepted.
func devilCart(p []byte) ([]characters.CeraPurchaseItem, error) {
	if len(p) < 4 || p[0] != 0 || p[1] != 0 || p[2] == 0 || p[2] > 8 || p[3] != 0 {
		return nil, fmt.Errorf("invalid devil cart header")
	}
	size := 4 + int(p[2])*57
	if len(p) != (size+7)&^7 || len(bytes.Trim(p[size:], "\x00")) != 0 {
		return nil, fmt.Errorf("invalid devil cart size")
	}
	var rows []characters.CeraPurchaseItem
	for i := 4; i < size; i += 57 {
		if p[i] != 0 || p[i+1] != 0 || (p[i+2] != 0 && p[i+2] != 255) || p[i+11] != 0 || p[i+12] != 0 {
			return nil, fmt.Errorf("unsupported devil cart payment mode or selection")
		}
		rows = append(rows, characters.CeraPurchaseItem{CommodityID: binary.LittleEndian.Uint32(p[i+3:]), Quantity: binary.LittleEndian.Uint32(p[i+7:])})
	}
	return rows, nil
}

func devilBody(s characters.DevilState) []byte {
	b := make([]byte, 80)
	b[0], b[1] = 1, 1
	for slot, until := range s.Until {
		binary.LittleEndian.PutUint32(b[9+slot*9:], until)
		b[13+slot*9] = s.Used[slot]
	}
	return b
}

type devilSession struct {
	store           *characters.Store
	send            func(byte, uint16, []byte) error
	log             func(map[string]any)
	alarm           func() bool
	lookup          func(uint32) (catalog.Item, bool)
	previous        characters.DevilState
	lastCheck       time.Time
	buffRun         string
	lastRole        int64
	lastOp, lastSeq uint16
	lastAck         []byte
}

// S897 carries absolute account expiry times and this character's counters.
// Ordinary account premiums are sent separately by N66.
func (d *devilSession) refresh(role int64, force bool) bool {
	now := time.Now()
	if !force && now.Sub(d.lastCheck) < 10*time.Second {
		return true
	}
	d.lastCheck = now
	ctx := context.Background()
	state, err := d.store.DevilState(ctx, role, now)
	if err != nil {
		d.log(map[string]any{"kind": "devil_state_error", "role": role, "error": err.Error()})
		return true
	}
	if state.Until[catalog.DevilHelper] != 0 && state.Used[catalog.DevilHelper] == 0 {
		if err = d.store.DevilHelpers(ctx, role, now); err == nil {
			state.Used[catalog.DevilHelper] = 1
			if d.alarm != nil && !d.alarm() {
				return false
			}
		} else {
			d.log(map[string]any{"kind": "devil_helper_deferred", "role": role, "error": err.Error()})
		}
	}
	if !force && state == d.previous {
		return true
	}
	d.previous = state
	return d.send(1, 897, devilBody(state)) == nil
}

func (d *devilSession) buy(role int64, key string, p []byte, w characters.Wallet, town bool) bool {
	ctx := context.Background()
	rows, err := devilCart(p)
	var after, fee uint32
	var replay bool
	if err == nil && !town {
		err = fmt.Errorf("devil purchase requires town")
	}
	if err == nil {
		after, fee, replay, err = d.store.BuyDevil(ctx, role, key, rows, time.Now())
	}
	if err != nil {
		d.log(map[string]any{"kind": "devil_purchase_rejected", "role": role, "error": err.Error()})
		if d.send(1, 64, gamewire.CeraPurchaseFailure()) != nil {
			return false
		}
		msg := shopRefusal(err, 0, shopQuote{cera: fee})
		if !town {
			msg = "请在城镇购买魔王之契约，未扣费。"
		}
		if b, e := gamewire.SystemNotice(uint16(role), msg); e == nil && d.send(0, 12, b) != nil {
			return false
		}
		balance, e := d.store.Cera(ctx, role, w.Cera)
		return e != nil || d.send(0, 53, gamewire.CeraBalance(balance, w.Token, w.HappyToken)) == nil
	}
	d.log(map[string]any{"kind": "devil_purchase_settled", "role": role, "price": fee, "after": after, "replayed": replay, "rows": rows})
	// The cart waits for a separate quantity confirmation per commodity.
	time.Sleep(100 * time.Millisecond)
	for _, r := range rows {
		if d.send(1, 64, shopPurchaseAck(r.CommodityID, r.Quantity, nil)) != nil {
			return false
		}
	}
	return d.send(0, 53, gamewire.CeraBalance(after, w.Token, w.HappyToken)) == nil && d.refresh(role, true)
}

func devilAutoRepair(p []byte) bool {
	return len(p) == 16 && bytes.Equal(p[:8], []byte{0, 255, 255, 255, 255, 255, 1, 0})
}

func (d *devilSession) service(role int64, op, seq uint16, p []byte, town bool, run *tutorial.Session) bool {
	ctx := context.Background()
	if op == 897 {
		action := binary.LittleEndian.Uint16(p[2:])
		if action == catalog.DevilBuff && run != nil && run.Active && run.Role == role && run.Loaded && !run.Completed && run.Run != "" && d.buffRun != run.Run {
			if err := d.store.UseDevilService(ctx, role, catalog.DevilBuff, time.Now(), nil); err == nil {
				d.buffRun = run.Run
			}
		}
		// HP/MP recovery (4) is once per dungeon on the client and has no daily counter.
		return d.refresh(role, true)
	}
	if d.lastRole == role && d.lastOp == op && d.lastSeq == seq {
		return d.send(1, op, d.lastAck) == nil && d.refresh(role, true)
	}
	var repairs map[uint32]uint16
	slot := byte(catalog.DevilStamina)
	gold, err := d.store.Gold(ctx, role)
	if op == 23 && err == nil {
		slot = catalog.DevilRepair
		repairs = map[uint32]uint16{}
		var items []characters.Item
		items, err = d.store.Items(ctx, role)
		for _, i := range items {
			if i.Space == 3 && i.Slot >= 12 && i.Slot <= 25 {
				if item, ok := d.lookup(i.Template); ok && item.Durability > i.Durability {
					repairs[i.Template] = item.Durability
				}
			}
		}
	} else if !town {
		err = characters.ErrDevilUnavailable
	}
	if err == nil {
		err = d.store.UseDevilService(ctx, role, slot, time.Now(), repairs)
	}
	b := make([]byte, 16)
	if err != nil {
		b[1] = 10
	} else {
		b[0] = 1
		binary.LittleEndian.PutUint32(b[1:], gold)
		if op == 23 {
			b[6], b[7], b[8], b[11], b[12], b[13] = 255, 255, 1, 255, 255, 255
		}
	}
	d.lastRole, d.lastOp, d.lastSeq, d.lastAck = role, op, seq, b
	return d.send(1, op, b) == nil && d.refresh(role, true)
}
