package main

import (
	"context"
	"fmt"
	"time"

	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func (r *destiny3Rules) syncGrowth(store *characters.Store, role int64, now time.Time, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	p, err := store.Destiny3Profile(context.Background(), role, now, r.rewards, r.source, nil)
	if err != nil {
		event(map[string]any{"kind": "destiny3_profile_error", "role": role, "error": err.Error()})
		return true
	}
	event(map[string]any{"kind": "destiny3_profile", "role": role, "total": p.Total, "weekly": p.Weekly, "best_floor": p.BestFloor, "ranks": p.Bless, "equipped": p.Equipped, "owned": p.Owned})
	return send(0, 2047, gamewire.Destiny3Growth(p)) == nil
}

func (r *destiny3Rules) changeGrowth(store *characters.Store, role int64, now time.Time, op uint16, body []byte, town bool, send func(byte, uint16, []byte) error, event func(map[string]any)) bool {
	var p characters.Destiny3Profile
	change, err := gamewire.DecodeDestiny3Change(op, body)
	if err == nil && !town {
		err = fmt.Errorf("destiny III settings require town")
	}
	if err == nil {
		p, err = store.Destiny3Profile(context.Background(), role, now, r.rewards, r.source, &change)
	}
	if err != nil {
		event(map[string]any{"kind": "destiny3_change_rejected", "role": role, "command": op, "error": err.Error()})
		if !r.syncGrowth(store, role, now, send, event) {
			return false
		}
	} else {
		event(map[string]any{"kind": "destiny3_change", "role": role, "command": op, "ranks": p.Bless, "equipped": p.Equipped})
		// C2504 refreshes the view on ACK. Install authoritative ranks first.
		if send(0, 2047, gamewire.Destiny3Growth(p)) != nil {
			return false
		}
	}
	return send(1, op, gamewire.Destiny3ChangeReply(op, body, err == nil)) == nil
}
