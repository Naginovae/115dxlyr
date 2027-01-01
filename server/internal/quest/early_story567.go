package quest

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"encoding/binary"
	"fmt"
	"sort"
)

// Prior saved hand-in may be stuck below the only legitimate successor's
// level. As in the old self-repaired build, repair only when no story is
// active or already available; do not invent a quest or skip a prerequisite.
func RepairEarlyStory567(ctx context.Context, store *characters.Store, role characters.Role, qc *catalog.QuestCatalog, starter *catalog.Starter, g *catalog.Gameplay) (characters.Role, bool, error) {
	if role.Mode != characters.CharacterModeOrdinary || role.Level >= 22 || role.Level < 2 {
		return role, false, nil
	}
	prof, err := starter.Profession(role.Profession)
	if err != nil {
		return role, false, err
	}
	qs, err := store.Quests(ctx, role.ID, qc.Source.Checksum)
	if err != nil {
		return role, false, err
	}
	saved := map[uint32]string{}
	for _, q := range qs {
		saved[uint32(q.ID)] = q.Status
		if q.Status == "accepted" && qc.Quests[uint32(q.ID)].Grade == "[epic]" {
			return role, false, nil
		}
	}
	if len(catalog.MainStoryAvailable(qc, role.Level, prof.Job, role.Growth, saved)) > 0 {
		return role, false, nil
	}
	var previous, target uint32
	var level byte
	for id, status := range saved {
		if status != "completed" {
			continue
		}
		next, required, ok := catalog.EarlyStoryHandoff567(qc, id, role.Level, prof.Job, role.Growth, saved)
		if !ok || required <= role.Level || !objective(qc.Quests[next]) {
			continue
		}
		if target != 0 && target != next {
			return role, false, nil
		}
		previous, target, level = id, next, required
	}
	if target == 0 {
		return role, false, nil
	}
	xp, err := store.TotalExperience(ctx, role.ID)
	if err != nil {
		return role, false, err
	}
	minimum := g.ExperienceForLevel(level)
	if xp >= minimum {
		return role, false, nil
	}
	total, applied, err := store.RepairEarlyStoryXP567(ctx, role.ID, qc.Source.Checksum, uint16(previous), uint16(target), xp, minimum, g.Level)
	if err != nil {
		return role, false, err
	}
	if applied {
		role.Level = g.Level(total)
	}
	return role, applied, nil
}

// The prior native server queues the client's actual C33 until the real
// position update enters the objective rectangle. This is not an automatic
// quest finish: only the already accepted objective may be acknowledged.
func (s *Session) earlyRange567(d catalog.QuestDefinition) bool {
	return s.EarlyStory567 && catalog.EarlyStory567(d) && d.Kind == "[reach the range]" && objective(d)
}
func (s *Session) earlyRangeReached567(d catalog.QuestDefinition) bool {
	if s.World == nil || s.World.Transient || s.InDungeon || !s.earlyRange567(d) {
		return false
	}
	p := s.World.Position
	c := d.ObjectiveCells
	return p.Town == uint32(c[0].Value) && p.Area == uint32(c[1].Value) && int64(p.X) >= int64(c[2].Value) && int64(p.X) < int64(c[2].Value)+int64(c[4].Value) && int64(p.Y) >= int64(c[3].Value) && int64(p.Y) < int64(c[3].Value)+int64(c[5].Value)
}
func (s *Session) earlyRangeActive567(q uint16) (bool, uint32, error) {
	qs, err := s.Store.Quests(context.Background(), s.Role.ID, s.Catalog.Source.Checksum)
	if err != nil {
		return false, 0, err
	}
	completed := map[uint32]bool{}
	var accepted bool
	var remaining uint32
	for _, r := range qs {
		if r.Status == "completed" {
			completed[uint32(r.ID)] = true
		}
		if r.ID == q && r.Status == "accepted" {
			accepted = true
			remaining = r.Remaining
		}
	}
	d := s.Catalog.Quests[uint32(q)]
	if !accepted || !s.earlyRange567(d) {
		return false, 0, nil
	}
	for _, group := range d.PrerequisiteGroups {
		ok := len(group) > 0
		for _, v := range group {
			ok = ok && completed[v]
		}
		if ok {
			return true, remaining, nil
		}
	}
	return false, 0, nil
}
func earlyRangeAck567(q uint16) Packet {
	b := make([]byte, 16)
	b[0] = 1
	binary.LittleEndian.PutUint16(b[1:], q)
	return Packet{"early_story_range_confirmed", 1, 33, b}
}
func (s *Session) deferEarlyRange567(q uint16, d catalog.QuestDefinition, p []byte) (bool, error) {
	if !s.earlyRange567(d) {
		return false, nil
	}
	if len(p) != 16 || binary.LittleEndian.Uint32(p[4:]) != 0 || p[8] != 0 || s.World == nil || s.World.Transient || s.InDungeon {
		return false, fmt.Errorf("invalid early story range callback")
	}
	active, _, err := s.earlyRangeActive567(q)
	if err != nil {
		return false, err
	}
	if !active {
		return false, fmt.Errorf("range callback requires active quest and completed predecessor")
	}
	if s.earlyRangeReached567(d) {
		delete(s.pendingEarlyRange567, q)
		return false, nil
	}
	if s.pendingEarlyRange567 == nil {
		s.pendingEarlyRange567 = map[uint16]bool{}
	}
	s.pendingEarlyRange567[q] = true
	return true, nil
}
func (s *Session) ResumeEarlyStoryRanges567() ([]Packet, error) {
	if !s.EarlyStory567 || s.World == nil || s.World.Transient || s.InDungeon || len(s.pendingEarlyRange567) == 0 {
		return nil, nil
	}
	var ids []int
	for id := range s.pendingEarlyRange567 {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	var out []Packet
	for _, id := range ids {
		q := uint16(id)
		d := s.Catalog.Quests[uint32(q)]
		active, remaining, err := s.earlyRangeActive567(q)
		if err != nil {
			return nil, err
		}
		if !active {
			delete(s.pendingEarlyRange567, q)
			continue
		}
		if !s.earlyRangeReached567(d) {
			continue
		}
		if remaining != 0 {
			if err = s.Store.ProgressQuest(context.Background(), s.Role.ID, q, s.Catalog.Source.Checksum); err != nil {
				return nil, err
			}
			s.Dirty = true
		}
		out = append(out, earlyRangeAck567(q))
		delete(s.pendingEarlyRange567, q)
	}
	return out, nil
}
