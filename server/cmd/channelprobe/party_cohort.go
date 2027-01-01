package main

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/tutorial"
	"fmt"
	"sort"
)

type socialCohortPlan struct {
	party   *socialParty
	leader  *socialClient
	members []*socialClient
	run     *tutorial.PartyCohort
	request []byte
	id      string
}

func (c *socialClient) cohortMember() tutorial.PartyMember {
	return tutorial.PartyMember{Role: c.role, Generation: c.generation, Level: c.id.Role.Level}
}
func (h *socialHub) prepareCohort(c *socialClient, d catalog.Dungeon, request []byte, run string, seed uint32, check func([]int64) error) (*socialCohortPlan, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.sharedPartyLocked(c)
	if p == nil || p.leader != c || p.running || len(p.members) < 2 || check == nil {
		return nil, fmt.Errorf("party not eligible for shared entry")
	}
	if d.ID == catalog.CoupleDungeonID && len(p.members) != 2 {
		return nil, fmt.Errorf("couple dungeon requires exactly two humans")
	}
	plan := &socialCohortPlan{party: p, leader: c, id: run, request: append([]byte(nil), request...)}
	seats := make([]int, 0, len(p.members))
	for n := range p.members {
		seats = append(seats, int(n))
	}
	sort.Ints(seats)
	var roles []int64
	var ms []tutorial.PartyMember
	for _, n := range seats {
		m := p.members[byte(n)]
		if !h.valid(m) || !m.ready || m != c && !h.visible(c, m) {
			return nil, fmt.Errorf("party member is not ready in current town")
		}
		roles = append(roles, m.role)
		ms = append(ms, m.cohortMember())
		plan.members = append(plan.members, m)
	}
	if e := check(roles); e != nil {
		return nil, e
	}
	r, e := tutorial.NewPartyCohort(run, d, c.cohortMember(), ms, seed, request)
	if e != nil {
		return nil, e
	}
	plan.run = r
	return plan, nil
}
func (h *socialHub) prepareCouple(ctx context.Context, s *characters.Store, c *socialClient, d catalog.Dungeon, request []byte, run string, seed uint32) (*socialCohortPlan, error) {
	if d.ID != catalog.CoupleDungeonID {
		return nil, fmt.Errorf("wrong marriage dungeon")
	}
	return h.prepareCohort(c, d, request, run, seed, func(ids []int64) error {
		if len(ids) != 2 {
			return fmt.Errorf("exactly two spouses required")
		}
		r, e := s.Marriage(ctx, c.role)
		if e != nil {
			return e
		}
		for _, id := range ids {
			if id != c.role && (r.State != 4 || r.Partner(c.role) != id) {
				return fmt.Errorf("actual spouse must be in the party")
			}
		}
		return nil
	})
}

// Commit checks the frozen real roster/connection generations and capacity
// again while holding the directory lock. The transport must have been
// explicitly validated by an independent caller. Until then no tickets or
// packet queues are touched. All map packets are prepared before charging;
// after a successful atomic charge, the exact same packets are queued to
// both bound peers without another fallible operation.
func (h *socialHub) commitCohort(plan *socialCohortPlan, transportReady bool, charge func([]int64) error) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !transportReady || plan == nil || charge == nil {
		return fmt.Errorf("real shared dungeon transport has not been validated")
	}
	p, c := plan.party, plan.leader
	if h.sharedPartyLocked(c) != p || p.leader != c {
		return fmt.Errorf("party changed before shared entry")
	}
	if p.running {
		if p.cohort == plan.run {
			return nil
		}
		return fmt.Errorf("another shared run already active")
	}
	if len(p.members) != len(plan.members) {
		return fmt.Errorf("party roster changed before shared entry")
	}
	var ids []int64
	for _, m := range plan.members {
		if !h.valid(m) || h.sharedPartyLocked(m) != p || !m.ready || m != c && !h.visible(c, m) || len(m.queue) > 125 {
			return fmt.Errorf("party peer is no longer ready")
		}
		ids = append(ids, m.role)
	}
	packets, e := plan.run.Start(c.cohortMember(), func() error { return charge(ids) })
	if e != nil {
		return e
	}
	p.running, p.cohort = true, plan.run
	for _, m := range plan.members {
		if m == c {
			h.enqueue(m, entryPacket{"party_dungeon_entry_ack", 1, 16, []byte{1}})
		}
		for _, pkt := range packets {
			h.enqueue(m, entryPacket{pkt.Name, pkt.Kind, pkt.ID, append([]byte(nil), pkt.Body...)})
		}
	}
	return nil
}
func (h *socialHub) commitCouple(ctx context.Context, s *characters.Store, plan *socialCohortPlan, transportReady bool) error {
	return h.commitCohort(plan, transportReady, func(ids []int64) error {
		if len(ids) != 2 {
			return fmt.Errorf("marriage requires two humans")
		}
		other := ids[0]
		if other == plan.leader.role {
			other = ids[1]
		}
		return s.ChargeMarriageDungeon(ctx, plan.leader.role, other, plan.id, plan.request)
	})
}
