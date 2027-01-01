package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/world"
	"encoding/binary"
	"fmt"
	"time"
)

type weddingFeatureOptions567 struct{ ceremony, capsule, visit bool }

func (o weddingFeatureOptions567) enabled(op uint16, p []byte) bool {
	return o.ceremony && gamewire.IsWeddingReservation567(op, p) || o.capsule && op >= 1046 && op <= 1048 || o.visit && (op == 1037 || op == 1038)
}

type weddingVisitQuote567 struct {
	peer    int64
	gen     uint64
	channel uint16
	pos     characters.Position
	expires time.Time
}
type weddingFeatureSession567 struct {
	role        int64
	seenBooking int64
	capsuleRole int64
	quote       weddingVisitQuote567
	clock       func() time.Time
}

func (w *weddingFeatureSession567) now() time.Time {
	if w.clock != nil {
		return w.clock()
	}
	return time.Now()
}
func (h *socialHub) updateWeddingPosition567(c *socialClient, p characters.Position) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.valid(c) && c.town == p.Town && c.area == p.Area {
		c.weddingX, c.weddingY = p.X, p.Y
	}
}
func (h *socialHub) weddingPeersLocked(c *socialClient, target int64) (*socialClient, bool) {
	peer := h.clients[target]
	if !h.valid(c) || !h.valid(peer) || c == peer || c.account != peer.account || !c.ready || !peer.ready || c.channel == 0 || c.channel != peer.channel || c.server != peer.server {
		return nil, false
	}
	return peer, true
}
func weddingPos567(t *world.Session, p characters.Position, send func(byte, uint16, []byte) error) error {
	if t == nil || t.Transient {
		return fmt.Errorf("wedding travel requires normal town")
	}
	if e := t.Validate(p); e != nil {
		return e
	}
	if e := t.Store.SavePosition(context.Background(), t.Role.ID, t.Catalog.Source.Checksum, p); e != nil {
		return e
	}
	t.Position = p
	for _, v := range t.Placement() {
		if e := send(v.Kind, v.ID, v.Body); e != nil {
			return e
		}
	}
	return nil
}
func weddingHallPosition567(hall uint32) characters.Position {
	return characters.Position{Town: 39, Area: hall, X: 323, Y: 332}
}
func weddingHallList567(t *world.Session) []uint32 {
	var h []uint32
	if t == nil {
		return h
	}
	for i := uint32(6); i <= 35; i++ {
		if t.Validate(weddingHallPosition567(i)) == nil {
			h = append(h, i)
		}
	}
	return h
}
func weddingOrderRoles567(store *characters.Store, r characters.MarriageRelation, b characters.WeddingBooking567) (characters.Role, characters.Role, error) {
	roles, e := store.List(context.Background())
	var a, c characters.Role
	if e != nil {
		return a, c, e
	}
	for _, v := range roles {
		if v.ID == b.Proposer {
			a = v
		}
		if v.ID == r.Partner(b.Proposer) {
			c = v
		}
	}
	if a.ID == 0 || c.ID == 0 {
		return a, c, fmt.Errorf("ceremony partners absent")
	}
	return a, c, nil
}
func weddingWalletPacket567(store *characters.Store, role int64) (entryPacket, error) {
	ctx := context.Background()
	items, e := store.Items(ctx, role)
	if e != nil {
		return entryPacket{}, e
	}
	gold, e := store.Gold(ctx, role)
	if e != nil {
		return entryPacket{}, e
	}
	return entryPacket{"wedding_wallet", 0, 13, gamewire.MainInventorySnapshot(items, gold)}, nil
}
func (w *weddingFeatureSession567) tick(o weddingFeatureOptions567, store *characters.Store, role characters.Role, town *world.Session, ready bool, hub *socialHub, c *socialClient, send func(byte, uint16, []byte) error) error {
	if role.ID != w.role {
		w.role, w.seenBooking, w.capsuleRole = role.ID, 0, 0
		w.quote = weddingVisitQuote567{}
	}
	ctx := context.Background()
	r, e := store.Marriage(ctx, role.ID)
	if e != nil {
		return e
	}
	if r.State != 4 {
		w.capsuleRole = 0
	}
	if o.capsule && ready && r.State == 4 && w.capsuleRole != role.ID {
		v, e := store.WeddingCapsule567(ctx, role.ID, w.now())
		if e != nil {
			return e
		}
		if e = send(0, 1006, gamewire.WeddingCapsuleNotify567(v, false)); e != nil {
			return e
		}
		w.capsuleRole = role.ID
	}
	if !o.ceremony || r.ID == 0 {
		return nil
	}
	b, e := store.WeddingBooking567(ctx, role.ID)
	if e != nil {
		return e
	}
	if b.State != 1 || b.Couple == 0 {
		if b.State == 3 && ready && town != nil && town.Position.Town == 39 && town.Position.Area == b.Hall && b.Hall >= 6 {
			return weddingPos567(town, characters.Position{Town: 39, Area: 0, X: 2165, Y: 180}, send)
		}
		return nil
	}
	now := w.now()
	if now.Unix() < b.StartAt {
		if ready && c != nil && c.channel == uint16(b.Channel) && w.seenBooking != b.StartAt {
			a, peer, e := weddingOrderRoles567(store, r, b)
			if e != nil {
				return e
			}
			left := uint16(10) // historical N995 remaining field, exact old capture
			pkt, e := gamewire.WeddingReservationNotify567(r, b, a, peer, left)
			if e != nil {
				return e
			}
			if e = send(0, 991, gamewire.WeddingCeremonyInfo567(r, b)); e != nil {
				return e
			}
			if e = send(0, 995, pkt); e != nil {
				return e
			}
			if town.Position.Town != 39 || town.Position.Area != b.Hall {
				if e = weddingPos567(town, weddingHallPosition567(b.Hall), send); e != nil {
					return e
				}
			}
			hub.update(c, role, town.Position.Town, town.Position.Area, ready)
			hub.updateWeddingPosition567(c, town.Position)
			w.seenBooking = b.StartAt
		}
		return nil
	}
	// Resolve with both actual online generations under the same hub lock.
	if hub == nil {
		return nil
	}
	hub.mu.Lock()
	defer hub.mu.Unlock()
	if !hub.valid(c) {
		return nil
	}
	// Another connection may have completed the same booking before the lock.
	fresh, e := store.WeddingBooking567(ctx, role.ID)
	if e != nil {
		return e
	}
	if fresh != b {
		return nil
	}
	peer, ok := hub.weddingPeersLocked(c, r.Partner(role.ID))
	both := ok && c.channel == uint16(b.Channel) && c.town == 39 && c.area == b.Hall && peer.town == 39 && peer.area == b.Hall
	if both && (len(c.queue) > 123 || len(peer.queue) > 123) {
		return nil
	}
	done, e := store.FinishWedding567(ctx, role.ID, b, both, now, true)
	if e != nil {
		return e
	}
	if done.State == 2 {
		updated, e := store.Marriage(ctx, role.ID)
		if e != nil {
			return e
		}
		a, p, e := weddingOrderRoles567(store, updated, done)
		if e != nil {
			return e
		}
		body, e := gamewire.WeddingBeginNotify567(updated, done, a, p)
		if e != nil {
			return e
		}
		for _, target := range []*socialClient{c, peer} {
			member, e := store.Marriage(ctx, target.role)
			if e != nil {
				return e
			}
			hub.enqueue(target, entryPacket{"ceremony_complete", 0, 991, gamewire.MarriageInfo(member)})
			hub.enqueue(target, entryPacket{"ceremony_begin", 0, 998, body})
		}
	} else {
		member, e := store.Marriage(ctx, role.ID)
		if e != nil {
			return e
		}
		hub.enqueue(c, entryPacket{"ceremony_refund", 0, 991, gamewire.MarriageInfo(member)})
		if wallet, e := weddingWalletPacket567(store, c.role); e == nil {
			hub.enqueue(c, wallet)
		}
		if p := hub.clients[r.Partner(role.ID)]; hub.valid(p) {
			m, e := store.Marriage(ctx, p.role)
			if e == nil {
				hub.enqueue(p, entryPacket{"ceremony_refund", 0, 991, gamewire.MarriageInfo(m)})
				if wallet, e := weddingWalletPacket567(store, p.role); e == nil {
					hub.enqueue(p, wallet)
				}
			}
		}
	}
	return nil
}
func (w *weddingFeatureSession567) handle(o weddingFeatureOptions567, store *characters.Store, role characters.Role, op uint16, p []byte, key string, ready bool, town *world.Session, hub *socialHub, c *socialClient, rules *catalog.WeddingCeremonyRules567, lookup func(uint32) (catalog.Item, bool), send func(byte, uint16, []byte) error, event func(map[string]any)) (bool, error) {
	if !o.enabled(op, p) {
		return false, nil
	}
	ctx := context.Background()
	r, e := store.Marriage(ctx, role.ID)
	if e != nil {
		return true, e
	}
	now := w.now()
	// Key includes opcode even for no-payload feature requests.
	identity := binary.LittleEndian.AppendUint16(nil, op)
	identity = append(identity, p...)
	if op == 1026 || op == 1027 {
		req, e := gamewire.DecodeWeddingReservation567(op, p)
		if e != nil {
			event(map[string]any{"kind": "wedding_reservation_shape_unknown", "op": op, "request_hex": fmt.Sprintf("%x", p)})
			return true, nil
		}
		var result int32
		if !ready || hub == nil || c == nil || c.role != role.ID {
			result = -4
		} else {
			hub.mu.Lock()
			peer, ok := hub.weddingPeersLocked(c, int64(req.Target))
			if !ok || r.State != 1 || r.Partner(role.ID) != int64(req.Target) || len(peer.queue) > 123 {
				result = -2
			} else if op == 1026 {
				e = store.OfferWedding567(ctx, role.ID, int64(req.Target), req.Kind, req.Minute, rules, now, key, identity, true)
				if e == nil {
					hub.enqueue(peer, entryPacket{"wedding_invitation", 0, 988, gamewire.WeddingInvitation567(uint32(role.ID), req)})
				} else {
					result = -3
				}
			} else {
				_, e = store.AcceptWedding567(ctx, role.ID, int64(req.Target), req.Response == 0, req.Kind, req.Minute, uint32(c.channel), weddingHallList567(town), rules, now, key, identity, true)
				if e == nil {
					hub.enqueue(peer, entryPacket{"wedding_response", 0, 989, gamewire.MarriageResponse(0, uint32(role.ID), 2, req.Kind, req.Minute, req.Response)})
					if wallet, e := weddingWalletPacket567(store, peer.role); e == nil {
						hub.enqueue(peer, wallet)
					}
				} else {
					result = -3
				}
			}
			hub.mu.Unlock()
		}
		if e != nil {
			event(map[string]any{"kind": "wedding_reservation_rejected", "error": e.Error()})
		}
		var ack []byte
		if op == 1026 {
			ack = gamewire.MarriageProposalAck(result, req.Target, 2, req.Kind, req.Minute)
		} else {
			ack = append([]byte{1}, gamewire.MarriageResponse(result, req.Target, 2, req.Kind, req.Minute, req.Response)...)
		}
		if e = send(1, op, ack); e != nil {
			return true, e
		}
		return true, nil
	}
	if !gamewire.WeddingFeatureRequest567(p) {
		event(map[string]any{"kind": "wedding_feature_shape_unknown", "op": op, "request_hex": fmt.Sprintf("%x", p)})
		return true, nil
	}
	if op >= 1046 && op <= 1048 {
		if !ready {
			return true, send(1, op, gamewire.MarriageResult(-6))
		}
		if r.State != 4 {
			return true, send(1, op, gamewire.MarriageResult(-2))
		}
		v, e := store.WeddingCapsuleAction567(ctx, role.ID, op, now, key, identity, lookup, true)
		if e != nil {
			code := int32(-4)
			if op == 1046 && v.Owned >= 10 {
				code = -5
			}
			if op == 1048 && v.Taken >= 10 {
				code = -7
			}
			return true, send(1, op, gamewire.MarriageResult(code))
		}
		if e = send(1, op, gamewire.WeddingCapsuleAck567(op, v)); e != nil {
			return true, e
		}
		if e = send(0, 1006, gamewire.WeddingCapsuleNotify567(v, false)); e != nil {
			return true, e
		}
		if op == 1048 {
			items, e := store.Items(ctx, role.ID)
			if e != nil {
				return true, e
			}
			gold, e := store.Gold(ctx, role.ID)
			if e != nil {
				return true, e
			}
			if e = send(0, 13, gamewire.MainInventorySnapshot(items, gold)); e != nil {
				return true, e
			}
		}
		if op == 1047 && hub != nil && c != nil && c.role == role.ID {
			peerID := r.Partner(role.ID)
			p, e := store.WeddingCapsule567(ctx, peerID, now)
			if e == nil {
				hub.mu.Lock()
				if peer := hub.clients[peerID]; hub.valid(peer) && peer.account == c.account {
					hub.enqueue(peer, entryPacket{"wedding_capsule_gift", 0, 1006, gamewire.WeddingCapsuleNotify567(p, true)})
				}
				hub.mu.Unlock()
			}
		}
		return true, nil
	}
	if op == 1037 {
		w.quote = weddingVisitQuote567{}
		partner := r.Partner(role.ID)
		if !ready || r.State != 4 || hub == nil || c == nil || c.role != role.ID {
			return true, send(1, op, gamewire.WeddingPartnerQuote567(-1, 0, uint32(max(0, partner)), characters.Position{}))
		}
		hub.mu.Lock()
		peer, ok := hub.weddingPeersLocked(c, partner)
		var pos characters.Position
		var ch uint16
		code := int32(-1)
		if ok && peer.town != 39 && peer.town != 101 {
			pos = characters.Position{Town: peer.town, Area: peer.area, X: peer.weddingX, Y: peer.weddingY}
			if town.Validate(pos) == nil {
				w.quote = weddingVisitQuote567{peer.role, peer.generation, peer.channel, pos, now.Add(120 * time.Second)}
				ch = peer.channel
				code = 0
			}
		}
		hub.mu.Unlock()
		if code != 0 {
			pos = characters.Position{}
			ch = 0
		}
		return true, send(1, op, gamewire.WeddingPartnerQuote567(code, ch, uint32(max(0, partner)), pos))
	}
	// C1038 never trusts a client-provided destination; one-shot quote comes
	// from currently connected spouse, and source walkable/quest validation.
	quote := w.quote
	w.quote = weddingVisitQuote567{}
	if !ready || r.State != 4 || hub == nil || c == nil || c.role != role.ID || quote.peer != r.Partner(role.ID) || !now.Before(quote.expires) {
		return true, send(1, op, []byte{0})
	}
	hub.mu.Lock()
	peer, ok := hub.weddingPeersLocked(c, quote.peer)
	if !ok || peer.generation != quote.gen || peer.channel != quote.channel || peer.town != quote.pos.Town || peer.area != quote.pos.Area || peer.weddingX != quote.pos.X || peer.weddingY != quote.pos.Y {
		hub.mu.Unlock()
		return true, send(1, op, []byte{0})
	}
	if e = town.Validate(quote.pos); e != nil {
		hub.mu.Unlock()
		return true, send(1, op, []byte{0})
	}
	if e = town.Store.SavePosition(ctx, role.ID, town.Catalog.Source.Checksum, quote.pos); e != nil {
		hub.mu.Unlock()
		return true, send(1, op, []byte{0})
	}
	town.Position = quote.pos
	c.town, c.area, c.weddingX, c.weddingY = quote.pos.Town, quote.pos.Area, quote.pos.X, quote.pos.Y
	hub.mu.Unlock()
	if e = send(1, op, []byte{1}); e != nil {
		return true, e
	}
	for _, pkt := range town.Placement() {
		if e = send(pkt.Kind, pkt.ID, pkt.Body); e != nil {
			return true, e
		}
	}
	return true, nil
}
