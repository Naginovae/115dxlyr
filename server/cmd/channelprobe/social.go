package main

import (
	"context"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/tutorial"
	"encoding/binary"
	"fmt"
	"sort"
	"sync"
	"time"
)

type socialClient struct {
	role               int64
	account            string
	receipts           map[string]socialAck
	id                 characters.SocialIdentity
	server             byte
	channel            uint16
	town, area         uint32
	weddingX, weddingY uint16
	ready              bool
	generation         uint64
	queue              []entryPacket
	lastPeer           *socialClient
	friendDirty        bool
}
type socialParty struct {
	id      uint16
	leader  *socialClient
	opt     gamewire.SocialPartyOptions
	members map[byte]*socialClient
	running bool
	cohort  *tutorial.PartyCohort
}
type socialAck struct {
	body, ack []byte
	until     time.Time
}
type socialPending struct {
	from, to *socialClient
	party    uint16
	until    time.Time
}
type socialHub struct {
	mu      sync.Mutex
	clients map[int64]*socialClient
	parties map[uint16]*socialParty
	member  map[int64]*socialParty
	pending map[int64]socialPending
	next    uint16
	gen     uint64
}

func newSocialHub() *socialHub {
	return &socialHub{clients: map[int64]*socialClient{}, parties: map[uint16]*socialParty{}, member: map[int64]*socialParty{}, pending: map[int64]socialPending{}, next: 1}
}
func (h *socialHub) attach(id characters.SocialIdentity, server byte, channel uint16) *socialClient {
	h.mu.Lock()
	defer h.mu.Unlock()
	if id.Role.ID <= 0 || id.Role.ID >= 65535 || id.Account != "local-stage1" || h.clients[id.Role.ID] != nil {
		return nil
	}
	h.gen++
	c := &socialClient{role: id.Role.ID, account: id.Account, receipts: map[string]socialAck{}, id: id, server: server, channel: channel, generation: h.gen, friendDirty: true}
	h.clients[id.Role.ID] = c
	h.markFriendsLocked()
	return c
}
func (h *socialHub) valid(c *socialClient) bool { return c != nil && h.clients[c.role] == c }
func (h *socialHub) update(c *socialClient, r characters.Role, town, area uint32, ready bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.valid(c) && r.ID == c.role {
		c.id.Role = r
		c.town, c.area, c.ready = town, area, ready
	}
}
func (h *socialHub) markFriendsLocked() {
	for _, c := range h.clients {
		c.friendDirty = true
	}
}
func (h *socialHub) drain(c *socialClient) ([]entryPacket, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(c) {
		return nil, false
	}
	q := c.queue
	c.queue = nil
	dirty := c.friendDirty
	c.friendDirty = false
	return q, dirty
}
func (h *socialHub) enqueue(c *socialClient, p entryPacket) bool {
	if !h.valid(c) || len(c.queue) >= 128 {
		return false
	}
	c.queue = append(c.queue, p)
	return true
}
func (h *socialHub) lookupName(name string) *socialClient {
	for _, c := range h.clients {
		if c.id.Role.Name == name {
			return c
		}
	}
	return nil
}
func socialActorPacket(c *socialClient) (entryPacket, error) {
	r := c.id.Role
	b, e := gamewire.UserInfoBasic565(uint16(r.ID), r.Name, r.Profession, r.PackedGrowth(), r.Level)
	return entryPacket{"social_actor", 0, 2, b}, e
}
func (h *socialHub) whisper(c *socialClient, name string, text []byte) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(c) {
		return false
	}
	var peer *socialClient
	if name == "" || name == c.id.Role.Name {
		if h.valid(c.lastPeer) {
			peer = c.lastPeer
		}
	} else {
		peer = h.lookupName(name)
	}
	if !h.valid(peer) || peer == c || peer.id.Account != c.account || len(peer.queue) >= 128 || len(c.queue) >= 128 {
		return false
	}
	selfName, peerName := c.id.Role.Name, peer.id.Role.Name
	a, e := gamewire.SocialWhisper(selfName, peerName, text)
	if e != nil {
		return false
	}
	b, e := gamewire.SocialWhisper(selfName, selfName, text)
	if e != nil {
		return false
	}
	h.enqueue(c, entryPacket{"social_whisper_echo", 0, 65, a})
	h.enqueue(peer, entryPacket{"social_whisper_incoming", 0, 65, b})
	c.lastPeer, peer.lastPeer = peer, c
	return true
}
func (h *socialHub) online(role int64) (byte, uint16) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c := h.clients[role]
	if !h.valid(c) {
		return 0, 0
	}
	return c.server, c.channel
}
func (h *socialHub) markFriend(role, peer int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c := h.clients[role]; c != nil {
		c.friendDirty = true
	}
	if c := h.clients[peer]; c != nil {
		c.friendDirty = true
	}
}
func (h *socialHub) findFriendTargets(c *socialClient, names []string) []int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []int64
	seen := map[int64]bool{}
	if !h.valid(c) {
		return nil
	}
	for _, n := range names {
		if p := h.lookupName(n); p != nil && p != c && p.id.Account == c.account && !seen[p.id.Role.ID] {
			seen[p.id.Role.ID] = true
			out = append(out, p.id.Role.ID)
		}
	}
	return out
}
func (h *socialHub) sharedPartyLocked(c *socialClient) *socialParty {
	if !h.valid(c) {
		return nil
	}
	return h.member[c.role]
}
func (h *socialHub) members(c *socialClient) ([]int64, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sharedPartyLocked(c)
	if p == nil {
		return nil, false
	}
	var ids []int64
	for _, m := range p.members {
		if h.valid(m) {
			ids = append(ids, m.id.Role.ID)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids, p.leader == c
}
func (h *socialHub) newPartyLocked(c *socialClient, opt gamewire.SocialPartyOptions) *socialParty {
	for i := 0; i < 65534; i++ {
		id := h.next
		h.next++
		if h.next == 65535 || h.next == 0 {
			h.next = 1
		}
		if h.parties[id] == nil {
			p := &socialParty{id: id, leader: c, opt: opt, members: map[byte]*socialClient{0: c}}
			h.parties[id] = p
			h.member[c.role] = p
			return p
		}
	}
	return nil
}
func (h *socialHub) publishLocked(p *socialParty) {
	seats := make([]int, 0, len(p.members))
	for s := range p.members {
		seats = append(seats, int(s))
	}
	sort.Ints(seats)
	var m []gamewire.SocialPartyMember
	leader := byte(0)
	for _, n := range seats {
		p2 := p.members[byte(n)]
		r := p2.id.Role
		if p2 == p.leader {
			leader = byte(n)
		}
		m = append(m, gamewire.SocialPartyMember{Seat: byte(n), Actor: uint16(r.ID), Used: min(r.FatigueUsed, r.Fatigue), Limit: r.Fatigue})
	}
	b, e := gamewire.SocialPartyRoster(p.id, p.leader.server, byte(p.leader.channel), p.opt, m, leader)
	if e != nil {
		return
	}
	for _, dest := range p.members {
		for _, peer := range p.members {
			if peer != dest {
				if pkt, e := socialActorPacket(peer); e == nil {
					h.enqueue(dest, pkt)
				}
			}
		}
		h.enqueue(dest, entryPacket{"social_party_roster", 0, 9, b})
	}
	h.markFriendsLocked()
}
func (h *socialHub) create(c *socialClient, opt gamewire.SocialPartyOptions) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(c) || !c.ready || h.sharedPartyLocked(c) != nil {
		return false
	}
	p := h.newPartyLocked(c, opt)
	if p == nil {
		return false
	}
	h.publishLocked(p)
	return true
}
func (h *socialHub) visible(a, b *socialClient) bool {
	return h.valid(a) && h.valid(b) && a != b && a.ready && b.ready && a.id.Account == b.id.Account && a.server == b.server && a.channel == b.channel && a.town == b.town && a.area == b.area
}
func (h *socialHub) invite(c *socialClient, target int64, req []byte, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	peer := h.clients[target]
	if !h.visible(c, peer) || h.sharedPartyLocked(peer) != nil {
		return false
	}
	p := h.sharedPartyLocked(c)
	var id uint16
	if p != nil {
		if p.leader != c || p.running || len(p.members) >= int(p.opt.Capacity) {
			return false
		}
		id = p.id
	}
	if old, ok := h.pending[target]; ok && old.until.After(now) && old.from != c {
		return false
	}
	b, e := gamewire.SocialPartyInvite(uint16(c.role), c.id.Role.Fame, 0, req)
	if e != nil {
		return false
	}
	actor, e := socialActorPacket(c)
	if e != nil || len(peer.queue) > 126 {
		return false
	}
	h.pending[target] = socialPending{c, peer, id, now.Add(30 * time.Second)}
	h.enqueue(peer, actor)
	h.enqueue(peer, entryPacket{"social_party_invite", 0, 7, b})
	return true
}
func (h *socialHub) answer(c *socialClient, inviter int64, accept bool, now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(c) {
		return false
	}
	q, ok := h.pending[c.role]
	if !ok || q.from.id.Role.ID != inviter || !q.until.After(now) || !h.visible(q.from, c) {
		return false
	}
	delete(h.pending, c.role)
	if !accept {
		h.enqueue(q.from, entryPacket{"social_party_decline", 0, 8, gamewire.SocialPartyDecline(uint16(c.role), 1)})
		return true
	}
	if h.sharedPartyLocked(c) != nil {
		return false
	}
	p := h.sharedPartyLocked(q.from)
	if q.party == 0 && p == nil {
		p = h.newPartyLocked(q.from, gamewire.SocialPartyOptions{Capacity: 4})
	}
	if p == nil || q.party != 0 && p.id != q.party || p.leader != q.from || p.running || len(p.members) >= int(p.opt.Capacity) {
		return false
	}
	for n := byte(0); n < p.opt.Capacity; n++ {
		if p.members[n] == nil {
			p.members[n] = c
			h.member[c.role] = p
			h.publishLocked(p)
			return true
		}
	}
	return false
}
func (h *socialHub) departLocked(c *socialClient, kick bool) {
	p := h.sharedPartyLocked(c)
	if p == nil {
		return
	}
	for n, m := range p.members {
		if m == c {
			delete(p.members, n)
			break
		}
	}
	delete(h.member, c.role)
	h.enqueue(c, entryPacket{"social_party_left", 0, 9, gamewire.SocialPartyDisband(p.id, p.leader.server, byte(p.leader.channel))})
	if kick {
		if b, e := gamewire.SystemNotice(uint16(c.role), "你已被队长移出队伍。"); e == nil {
			h.enqueue(c, entryPacket{"social_party_kicked", 0, 12, b})
		}
	}
	if len(p.members) == 0 {
		delete(h.parties, p.id)
	} else {
		if p.leader == c {
			first := byte(255)
			for seat, m := range p.members {
				if seat < first {
					first = seat
					p.leader = m
				}
			}
		}
		h.publishLocked(p)
	}
	for id, q := range h.pending {
		if q.from == c || q.to == c {
			delete(h.pending, id)
		}
	}
	h.markFriendsLocked()
}
func (h *socialHub) leave(c *socialClient) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sharedPartyLocked(c)
	if p == nil || p.running {
		return false
	}
	h.departLocked(c, false)
	return true
}
func (h *socialHub) moderate(c *socialClient, seat byte, kick bool) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sharedPartyLocked(c)
	if p == nil || p.running || p.leader != c {
		return false
	}
	target := p.members[seat]
	if !h.valid(target) || target == c {
		return false
	}
	if kick {
		h.departLocked(target, true)
	} else {
		p.leader = target
		for id, q := range h.pending {
			if q.party == p.id {
				delete(h.pending, id)
			}
		}
		h.publishLocked(p)
	}
	return true
}
func (h *socialHub) detach(c *socialClient) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.valid(c) {
		return
	}
	if p := h.sharedPartyLocked(c); p != nil && p.cohort != nil {
		p.cohort.Disconnect(c.cohortMember())
		p.cohort = nil
		p.running = false
	}
	h.departLocked(c, false)
	delete(h.clients, c.role)
	for id, q := range h.pending {
		if q.from == c || q.to == c {
			delete(h.pending, id)
		}
	}
	for _, p := range h.clients {
		if p.lastPeer == c {
			p.lastPeer = nil
		}
	}
	h.markFriendsLocked()
}
func socialFriendsSnapshot(ctx context.Context, s *characters.Store, h *socialHub, c *socialClient) ([]entryPacket, error) {
	rs, e := s.SocialFriends(ctx, c.role, time.Now())
	if e != nil {
		return nil, e
	}
	var friends, req []gamewire.SocialFriendRow
	var out []entryPacket
	for _, r := range rs {
		if r.Peer.Account != c.account {
			continue
		}
		srv, ch := h.online(r.Peer.Role.ID)
		if srv == 0 {
			srv = c.server
		}
		row := gamewire.SocialFriendRow{Role: r.Peer.Role, Server: srv, Channel: ch, Fame: r.Peer.Role.Fame, Outgoing: r.Outgoing, Expires: uint32(r.Expires)}
		if r.Accepted {
			friends = append(friends, row)
			if b, e := gamewire.UserInfoBasic565(uint16(r.Peer.Role.ID), r.Peer.Role.Name, r.Peer.Role.Profession, r.Peer.Role.PackedGrowth(), r.Peer.Role.Level); e == nil {
				out = append(out, entryPacket{"social_friend_actor", 0, 2, b})
			}
		} else {
			req = append(req, row)
		}
	}
	a, e := gamewire.SocialFriendRequests(req)
	if e != nil {
		return nil, e
	}
	b, e := gamewire.SocialFriendList(friends)
	if e != nil {
		return nil, e
	}
	out = append(out, entryPacket{"social_requests", 0, 1365, a}, entryPacket{"social_friends", 0, 1364, b})
	return out, nil
}
func dispatchSocialCommand(ctx context.Context, s *characters.Store, h *socialHub, c *socialClient, op uint16, body []byte, key string) (bool, []byte) {
	fail := []byte{0, 1}
	pass := []byte{1}
	switch op {
	case 17:
		if len(body) == 0 || body[0] != 38 {
			return false, nil
		}
		name, text, e := gamewire.DecodeSocialWhisper(body)
		if e != nil || !h.whisper(c, name, text) {
			return true, fail
		}
		return true, pass
	case 1677:
		h.markFriend(c.role, 0)
		return true, nil
	case 1431, 1432, 1433, 1434:
		names, e := gamewire.DecodeFriendFields(op, body)
		if e != nil {
			return true, fail
		}
		ids := h.findFriendTargets(c, names)
		if op != 1431 {
			rs, e := s.SocialFriends(ctx, c.role, time.Now())
			if e != nil {
				return true, fail
			}
			ids = nil
			seen := map[int64]bool{}
			for _, r := range rs {
				for _, name := range names {
					if name == r.Peer.Role.Name && !seen[r.Peer.Role.ID] && r.Peer.Account == c.account {
						seen[r.Peer.Role.ID] = true
						ids = append(ids, r.Peer.Role.ID)
					}
				}
			}
		}
		if len(ids) != 1 {
			return true, fail
		}
		if e = s.SocialFriendAction(ctx, c.role, ids[0], op, key, body, time.Now()); e != nil {
			return true, fail
		}
		h.markFriend(c.role, ids[0])
		return true, pass
	case 10:
		if len(body) < 16 || body[2] != 0 {
			return false, nil
		}
		target := binary.LittleEndian.Uint16(body)
		if !h.invite(c, int64(target), body, time.Now()) {
			return true, []byte{0, 19, 0, 0}
		}
		return true, pass
	case 11:
		if len(body) != 8 || body[2] != 0 {
			return false, nil
		}
		inviter := binary.LittleEndian.Uint16(body)
		decision := binary.LittleEndian.Uint32(body[3:])
		if decision > 1 || !h.answer(c, int64(inviter), decision == 0, time.Now()) {
			return true, []byte{0, 19, 0, 0}
		}
		return true, gamewire.SocialPartyAnswerAck(inviter)
	case 12:
		opt, e := gamewire.DecodeSocialPartyCreate(body)
		if e != nil {
			return false, nil
		}
		if !h.create(c, opt) {
			return true, fail
		}
		return true, pass
	case 13:
		if ids, _ := h.members(c); len(ids) == 0 {
			return false, nil
		}
		if !h.leave(c) {
			return true, fail
		}
		return true, pass
	case 14, 121:
		if ids, _ := h.members(c); len(ids) == 0 {
			return false, nil
		}
		if len(body) == 0 || !h.moderate(c, body[0], op == 14) {
			return true, fail
		}
		return true, pass
	case 2062:
		if ids, leader := h.members(c); len(ids) > 1 && !leader {
			return true, nil
		}
	}
	return false, nil
}

var _ = fmt.Errorf

func socialCommand(ctx context.Context, s *characters.Store, h *socialHub, c *socialClient, op uint16, body []byte, key string) (bool, []byte) {
	now := time.Now()
	for k, v := range c.receipts {
		if !v.until.After(now) {
			delete(c.receipts, k)
		}
	}
	if old, ok := c.receipts[key]; ok {
		if string(old.body) != string(body) {
			return true, []byte{0, 1}
		}
		return true, append([]byte(nil), old.ack...)
	}
	handled, ack := dispatchSocialCommand(ctx, s, h, c, op, body, key)
	if handled && op != 1677 && len(c.receipts) < 4096 {
		c.receipts[key] = socialAck{append([]byte(nil), body...), append([]byte(nil), ack...), now.Add(5 * time.Minute)}
	}
	return handled, ack
}
