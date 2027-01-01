package tutorial

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"sync"
)

// PartyMember identifies the particular authenticated connection generation.
// A newly connected character never inherits an old battle merely by role ID.
type PartyMember struct {
	Role       int64
	Generation uint64
	Level      byte
}
type PartyCohort struct {
	mu                          sync.Mutex
	run                         string
	dungeon                     catalog.Dungeon
	leader                      PartyMember
	members                     map[int64]PartyMember
	room                        catalog.Room
	seed                        uint32
	epoch                       uint32
	loaded                      map[int64]bool
	deadPlayers                 map[int64]bool
	retired                     map[uint32]map[uint16]bool
	completed, started, aborted bool
}
type PartySnapshot struct {
	Run                         string
	Room                        uint32
	Epoch                       uint32
	Loaded, Alive               int
	Started, Completed, Aborted bool
}

func ValidatePartySelection(d catalog.Dungeon, b []byte) error {
	if len(b) != 32 || binary.LittleEndian.Uint32(b) != d.ID || b[4] != d.Difficulty || b[9] != 255 || b[10] != 255 || binary.LittleEndian.Uint32(b[16:]) != uint32(d.QuestID) {
		return fmt.Errorf("party selection does not match source")
	}
	for i, v := range b {
		if i < 5 || i == 9 || i == 10 || i >= 16 && i < 20 {
			continue
		}
		if v != 0 {
			return fmt.Errorf("unsupported party selection field %d", i)
		}
	}
	if d.ID == catalog.CoupleDungeonID && (d.Difficulty != 2 || d.QuestID != 0 || !d.NoFatigue || !d.NoExperience) {
		return fmt.Errorf("invalid couple dungeon profile")
	}
	return nil
}

func NewPartyCohort(run string, d catalog.Dungeon, leader PartyMember, members []PartyMember, seed uint32, selection []byte) (*PartyCohort, error) {
	if run == "" || seed == 0 || len(members) < 2 || len(members) > 4 {
		return nil, fmt.Errorf("invalid party identity")
	}
	if e := ValidatePartySelection(d, selection); e != nil {
		return nil, e
	}
	if d.ID == catalog.CoupleDungeonID && len(members) != 2 {
		return nil, fmt.Errorf("couple dungeon requires two humans")
	}
	c := &PartyCohort{run: run, dungeon: d, leader: leader, members: map[int64]PartyMember{}, seed: seed, epoch: 1, loaded: map[int64]bool{}, deadPlayers: map[int64]bool{}, retired: map[uint32]map[uint16]bool{}}
	if d.MinimumLevel > 255 {
		return nil, fmt.Errorf("unsupported party entry level")
	}
	for _, m := range members {
		if m.Role <= 0 || m.Role >= 65535 || m.Generation == 0 || uint32(m.Level) < d.MinimumLevel || c.members[m.Role].Role != 0 {
			return nil, fmt.Errorf("invalid real party member")
		}
		c.members[m.Role] = m
	}
	if c.members[leader.Role] != leader {
		return nil, fmt.Errorf("party leader not present")
	}
	seen := map[uint32]bool{}
	coordinates := map[[2]byte]bool{}
	for _, r := range d.Rooms {
		xy := [2]byte{r.X, r.Y}
		if r.ID == 0 || seen[r.ID] || coordinates[xy] || r.DynamicBoss != 0 || len(r.Layered) != 0 || len(r.AICharacters) > 0 {
			return nil, fmt.Errorf("unported shared scene shape")
		}
		seen[r.ID] = true
		coordinates[xy] = true
		if _, e := gamewire.StartMap(r, seed); e != nil {
			return nil, e
		}
		if xy == d.Start {
			c.room = r
		}
	}
	if c.room.ID == 0 || !coordinates[d.Boss] {
		return nil, fmt.Errorf("shared maze missing entry or boss")
	}
	return c, nil
}
func (c *PartyCohort) owned(m PartyMember) bool { return c.members[m.Role] == m && m.Role != 0 }
func (c *PartyCohort) ready() bool              { return c.started && !c.aborted && len(c.loaded) == len(c.members) }
func (c *PartyCohort) Snapshot() PartySnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return PartySnapshot{Run: c.run, Room: c.room.ID, Epoch: c.epoch, Loaded: len(c.loaded), Alive: len(c.members) - len(c.deadPlayers), Started: c.started, Completed: c.completed, Aborted: c.aborted}
}

// Start creates identical native N28/N29 data for all actual members. It
// validates all packets before invoking the transactional admission charge.
// Failed preparation/charge exposes no active run; successful duplicate
// starts return the original packet plan without consuming another ticket.
func (c *PartyCohort) Start(m PartyMember, charge func() error) ([]Packet, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.owned(m) || m != c.leader || c.aborted || c.completed || c.epoch != 1 {
		return nil, fmt.Errorf("invalid shared start")
	}
	b, e := gamewire.StartMap(c.room, c.seed)
	if e != nil {
		return nil, e
	}
	if !c.started {
		if charge == nil {
			return nil, fmt.Errorf("shared entry transaction missing")
		}
		if e = charge(); e != nil {
			return nil, e
		}
		c.started = true
	}
	return []Packet{{"party_dungeon_info", 0, 28, gamewire.DungeonInfo(c.dungeon, uint64(c.seed))}, {"party_start_map", 0, 29, b}}, nil
}
func (c *PartyCohort) Loaded(m PartyMember, epoch uint32) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.started || c.aborted || !c.owned(m) || epoch != c.epoch {
		return fmt.Errorf("wrong shared room load owner")
	}
	c.loaded[m.Role] = true
	return nil
}

// Retire is a single shared monster-death ledger. Repeated C39 reports from
// another member cannot generate another drop or reward. Completion follows
// actual source-ranked bosses in the authored clear room.
func (c *PartyCohort) Retire(m PartyMember, epoch uint32, entity uint16) (newDeath, completed bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ready() || !c.owned(m) || epoch != c.epoch || c.deadPlayers[m.Role] {
		return false, false, fmt.Errorf("invalid shared death member")
	}
	var valid bool
	for _, x := range c.room.Monsters {
		valid = valid || uint32(entity) == 4096+x.Row
	}
	if !valid {
		return false, false, fmt.Errorf("unknown source entity")
	}
	deaths := c.retired[c.room.ID]
	if deaths == nil {
		deaths = map[uint16]bool{}
		c.retired[c.room.ID] = deaths
	}
	if deaths[entity] {
		return false, c.completed, nil
	}
	if c.completed {
		return false, true, fmt.Errorf("shared run already completed")
	}
	deaths[entity] = true
	if [2]byte{c.room.X, c.room.Y} == c.dungeon.Boss && (c.dungeon.ClearMap == 0 || c.room.ID == c.dungeon.ClearMap) {
		has, all := false, true
		for _, x := range c.room.Monsters {
			if x.Rank == 3 {
				has = true
				all = all && deaths[uint16(4096+x.Row)]
			}
		}
		c.completed = has && all
	}
	return true, c.completed, nil
}

// Every connection changes to the same source room/seed. Room-specific deaths
// survive revisits, and no old-epoch request can affect the replacement room.
// Only the currently loaded leader can issue the transition.
func (c *PartyCohort) Move(m PartyMember, epoch uint32, to [2]byte, seed uint32) (Packet, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var nilPacket Packet
	if !c.ready() || !c.owned(m) || m != c.leader || c.deadPlayers[m.Role] || c.completed || epoch != c.epoch || seed == 0 {
		return nilPacket, fmt.Errorf("invalid shared room transition")
	}
	dx, dy := int(c.room.X)-int(to[0]), int(c.room.Y)-int(to[1])
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx+dy != 1 {
		return nilPacket, fmt.Errorf("closed shared room exit")
	}
	for _, r := range c.dungeon.Rooms {
		if [2]byte{r.X, r.Y} != to {
			continue
		}
		snapshot := r
		snapshot.Monsters = nil
		for _, x := range r.Monsters {
			if !c.retired[r.ID][uint16(4096+x.Row)] {
				snapshot.Monsters = append(snapshot.Monsters, x)
			}
		}
		body, e := gamewire.StartMap(r, seed)
		if len(snapshot.Monsters) != len(r.Monsters) {
			body, e = gamewire.StartMap(snapshot, seed)
		}
		if e != nil {
			return nilPacket, e
		}
		c.room, c.seed = r, seed
		c.epoch++
		c.loaded = map[int64]bool{}
		return Packet{"party_move_map", 0, 29, body}, nil
	}
	return nilPacket, fmt.Errorf("source room absent")
}
func (c *PartyCohort) PlayerDeath(m PartyMember, epoch uint32) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ready() || !c.owned(m) || epoch != c.epoch || c.completed {
		return fmt.Errorf("invalid shared player death")
	}
	c.deadPlayers[m.Role] = true
	if len(c.deadPlayers) == len(c.members) {
		c.aborted = true
	}
	return nil
}
func (c *PartyCohort) PlayerRevive(m PartyMember, epoch uint32, commit func() error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ready() || !c.owned(m) || epoch != c.epoch || !c.deadPlayers[m.Role] || c.completed || commit == nil {
		return fmt.Errorf("invalid shared player revive")
	}
	if e := commit(); e != nil {
		return e
	}
	delete(c.deadPlayers, m.Role)
	return nil
}
func (c *PartyCohort) Disconnect(m PartyMember) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.owned(m) {
		c.aborted = true
	}
}

// A retry is a newly authorized paid admission, never a second result from
// the same run. The caller must revalidate all live bindings and source costs.
func (c *PartyCohort) Retry(m PartyMember, newRun string, seed uint32, b []byte) (*PartyCohort, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.owned(m) || m != c.leader || !c.completed || c.aborted || newRun == c.run {
		return nil, fmt.Errorf("shared retry refused")
	}
	ms := make([]PartyMember, 0, len(c.members))
	for _, v := range c.members {
		ms = append(ms, v)
	}
	return NewPartyCohort(newRun, c.dungeon, m, ms, seed, b)
}
