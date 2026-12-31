package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// This catalog is separate from CMD64: historical menu identifiers never
// take the place of a priced commodity. Walk only children of verified boxes.
type historyChoices567 struct {
	plans   map[uint32]singleSelection
	items   map[uint32]catalog.Item
	jobs    map[byte]string
	cases   map[uint32][]uint16
	tickets *catalog.UpgradeTicketCatalog
	eq      *catalog.PVFEquipmentLookup
}

func historyGroup567(id uint32, c []pvf.Token) (catalog.BoxChoice, int, error) {
	var g catalog.BoxChoice
	if len(c) < 4 || c[1].Type != 0 || c[2].Type != 0 || uint32(c[1].Value) > 255 || uint32(c[2].Value) > 255 {
		return g, 0, fmt.Errorf("bad selection header")
	}
	g.Category, g.Subcategory = byte(c[1].Value), byte(c[2].Value)
	j := 3
	if c[j].Text == "[/booster select category]" {
		return g, 4, nil
	}
	if c[j].Text == "[recommend]" || c[j].Text == "[default select]" {
		if len(c) < 7 || c[4].Type != 0 || c[4].Value < 1 || c[4].Value > 2 || len(c) <= 5+int(c[4].Value) || c[5].Type != 0 || c[3].Text == "[default select]" && (id != 10408715 || c[5].Value != 100333121) {
			return g, 0, fmt.Errorf("invalid recommendation")
		}
		j = 5 + int(c[4].Value)
	}
	g.Group = c[j].Text
	seen := map[int32]bool{}
	for j < len(c) && c[j].Text != "[/booster select category]" {
		tag := c[j].Text
		if tag != g.Group && !(id == 10408715 && tag == "[equipment]") {
			return g, 0, fmt.Errorf("mixed selection")
		}
		stride := 2
		switch tag {
		case "[avatar]":
			stride = 4
		case "[etc]", "[equipment]", "[creature]", "[stackable]":
		default:
			return g, 0, fmt.Errorf("unknown selection group %q", tag)
		}
		j++
		for j < len(c) && c[j].Type == 0 {
			if j+stride > len(c) {
				return g, 0, fmt.Errorf("truncated selection")
			}
			row := make([]int32, stride)
			for k := range row {
				if c[j+k].Type != 0 {
					return g, 0, fmt.Errorf("non-numeric choice")
				}
				row[k] = c[j+k].Value
			}
			if row[0] <= 2 || row[1] <= 0 || seen[row[0]] || row[0] == int32(id) {
				return g, 0, fmt.Errorf("bad selection row %v", row)
			}
			if stride == 4 && (row[1] != 1 || row[2] < 2 || row[2] > 4 || row[3] < -1 || row[3] > 0) {
				return g, 0, fmt.Errorf("bad avatar flags")
			}
			seen[row[0]] = true
			g.Rows = append(g.Rows, row)
			j += stride
		}
		if j >= len(c) || c[j].Text != "[/"+tag[1:] {
			return g, 0, fmt.Errorf("bad selection end")
		}
		j++
	}
	if j >= len(c) || len(g.Rows) == 0 {
		return g, 0, fmt.Errorf("empty selection")
	}
	return g, j + 1, nil
}
func (h *historyChoices567) add(id uint32) error {
	if _, ok := h.plans[id]; ok {
		return nil
	}
	it, ok := h.tickets.StackableDef(id)
	if !ok || it.Kind != "[booster selection]" {
		return fmt.Errorf("unknown selector %d", id)
	}
	n := catalog.SectionTokens(it.Source, "[booster selection num]")
	if len(n) != 1 || n[0].Type != 0 || n[0].Value < 0 || n[0].Value > 2 {
		return fmt.Errorf("unknown selector mode %d", id)
	}
	plan := singleSelection{mode: n[0].Value}
	keys := map[[2]byte]bool{}
	for c := it.Source.Cells; len(c) > 0; {
		if c[0].Text != "[booster select category]" {
			c = c[1:]
			continue
		}
		g, next, err := historyGroup567(id, c)
		if err != nil {
			return fmt.Errorf("selector %d: %w", id, err)
		}
		c = c[next:]
		if len(g.Rows) == 0 {
			continue
		}
		key := [2]byte{g.Category, g.Subcategory}
		if keys[key] || int(plan.mode) > len(g.Rows) {
			return fmt.Errorf("selector %d invalid category %v", id, key)
		}
		keys[key] = true
		plan.groups = append(plan.groups, g)
	}
	if len(plan.groups) == 0 {
		return fmt.Errorf("missing choices %d", id)
	}
	h.plans[id] = plan
	h.items[id] = it
	for _, g := range plan.groups {
		if g.Group == "[avatar]" {
			continue
		}
		for _, r := range g.Rows {
			child := uint32(r[0])
			if h.tickets.HasStackable(child) {
				if x, ok := h.tickets.StackableDef(child); ok && x.Kind == "[booster selection]" {
					if err := h.add(child); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func loadHistoryChoices567(products map[uint32]catalog.HistoryProduct567, passes map[uint32]*characters.PassPlan567, t *catalog.UpgradeTicketCatalog, eq *catalog.PVFEquipmentLookup, starter catalog.Starter, season *seasonShop567) (*historyChoices567, error) {
	h := &historyChoices567{plans: map[uint32]singleSelection{}, items: map[uint32]catalog.Item{}, jobs: map[byte]string{}, tickets: t, eq: eq}
	if season != nil {
		h.cases = season.cases
	}
	for _, job := range starter.Professions {
		h.jobs[job.ID] = job.Job
	}
	for _, p := range products {
		if p.Kind == "[booster selection]" {
			if err := h.add(p.ItemID); err != nil {
				return nil, err
			}
		}
	}
	for _, p := range passes {
		for _, track := range p.Rewards {
			for _, r := range track {
				if x, ok := t.StackableDef(r.Template); ok && x.Kind == "[booster selection]" {
					if err := h.add(r.Template); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	return h, nil
}

func (h *historyChoices567) allowed(id uint32, r characters.Role) bool {
	it, ok := h.items[id]
	if !ok || int32(r.Level) < it.MinimumLevel {
		return false
	}
	job := h.jobs[r.Profession]
	if !packageMatchesJob(it.Source, "[usable job]", "[all]") && !packageMatchesJob(it.Source, "[usable job]", job) {
		return false
	}
	if packageMatchesJob(it.Source, "[impossible jobs]", strings.Trim(job, "[]")) {
		return false
	}
	for _, tag := range []string{"[possible job and grow type]", "[impossible job and grow type]"} {
		v := catalog.SectionTokens(it.Source, tag)
		if len(v) == 0 {
			continue
		}
		matched := false
		for j := 0; j+1 < len(v); j += 2 {
			if v[j].Text == job && v[j+1].Value == int32(r.Growth) {
				matched = true
			}
		}
		if (tag == "[possible job and grow type]") != matched {
			return false
		}
	}
	return true
}

func (h *historyChoices567) reward(row []int32) (characters.BoosterReward, []uint16, error) {
	id := uint32(row[0])
	r := characters.BoosterReward{Template: id, Count: uint32(row[1])}
	if h.tickets.HasStackable(id) {
		x, ok := h.tickets.StackableDef(id)
		if !ok || len(row) != 2 || r.Count > catalog.EffectiveStackLimit(x.StackLimit) {
			return r, nil, fmt.Errorf("unavailable stack %d", id)
		}
		r.SlotMin, r.SlotMax, ok = characters.StackableSlotRange(x.Kind)
		if !ok {
			return r, nil, fmt.Errorf("unsupported stack %d %s", id, x.Kind)
		}
		r.Stackable, r.StackLimit = true, x.StackLimit
		return r, nil, nil
	}
	item, ok := h.eq.Item(id)
	if !ok || r.Count != 1 || item.Stackable {
		return r, nil, fmt.Errorf("unavailable gear %d", id)
	}
	r.Durability = item.Durability
	switch {
	case strings.HasSuffix(item.Kind, " avatar]"):
		r.Avatar = true
		var opts []uint16
		var err error
		if h.cases != nil {
			opts, err = catalog.AvatarOptions(item.Source, h.cases)
		} else {
			opts, err = h.eq.AvatarOptions(item)
			opts = cloneAbility567(id, opts)
		}
		if err != nil || len(opts) == 0 {
			return r, nil, fmt.Errorf("unsupported avatar %d: %v", id, err)
		}
		return r, opts, nil
	case characters.IsCreatureKind(item.Kind):
		r.CreatureKind = item.Kind
	case item.Kind == "[title name]" || item.Kind == "[charm]":
	default:
		return r, nil, fmt.Errorf("unsupported historical equipment %d %s", id, item.Kind)
	}
	return r, nil, nil
}

func (h *historyChoices567) choose(id uint32, r characters.Role, b []byte) (characters.BoosterUse, error) {
	var u characters.BoosterUse
	if len(b) < 16 || binary.LittleEndian.Uint32(b[2:]) != 1 || !h.allowed(id, r) {
		return u, fmt.Errorf("historical selector level, job or quantity mismatch")
	}
	lo, hi, _ := characters.StackableSlotRange("[booster selection]")
	slot := binary.LittleEndian.Uint16(b)
	if slot < lo || slot > hi {
		return u, fmt.Errorf("invalid selector slot")
	}
	u = characters.BoosterUse{Role: r.ID, Slot: slot, Template: id, Count: 1, Origin: fmt.Sprintf("history567:%d:%d", r.ID, time.Now().UnixNano())}
	plan := h.plans[id]
	for _, g := range plan.groups {
		if g.Category != b[6] || g.Subcategory != b[7] {
			continue
		}
		n := int(plan.mode)
		if n == 0 {
			n = len(g.Rows)
		}
		end := 8 + 4*n
		if n <= 0 || n > 32 || len(b) <= end {
			return u, fmt.Errorf("invalid choice size")
		}
		ids := make([]uint32, 0, n)
		var options [][]uint16
		for j := 0; j < n; j++ {
			key := binary.LittleEndian.Uint32(b[8+4*j:])
			i := slices.IndexFunc(g.Rows, func(x []int32) bool { return uint32(x[0]) == key })
			if i < 0 || slices.Contains(ids, key) {
				return u, fmt.Errorf("unknown or repeated historical choice %d", key)
			}
			reward, opts, err := h.reward(g.Rows[i])
			if err != nil {
				return u, err
			}
			if g.Group == "[avatar]" && !reward.Avatar {
				return u, fmt.Errorf("invalid avatar choice")
			}
			u.Rewards = append(u.Rewards, reward)
			options = append(options, opts)
			ids = append(ids, key)
		}
		if id == 10408715 && !slices.Contains(ids, 100333121) {
			return u, fmt.Errorf("missing fixed title")
		}
		if b[end] != 0 {
			req, err := gamewire.DecodeAvatarBox(b, ids)
			if err != nil {
				return u, err
			}
			for i, op := range req.Options {
				if !u.Rewards[i].Avatar || !slices.Contains(options[i], op) {
					return u, fmt.Errorf("invalid avatar option")
				}
				u.Rewards[i].Durability = op
			}
		} else {
			if len(b) != (end+2+7)&^7 || slices.ContainsFunc(b[end:], func(v byte) bool { return v != 0 }) {
				return u, fmt.Errorf("unexpected selector trailer")
			}
			for i, opts := range options {
				if u.Rewards[i].Avatar {
					if len(opts) != 1 {
						return u, fmt.Errorf("choose an avatar ability")
					}
					u.Rewards[i].Durability = opts[0]
				}
			}
		}
		return u, nil
	}
	return u, fmt.Errorf("historical selector category absent")
}
func (h *historyChoices567) open(s *characters.Store, r characters.Role, id uint32, b []byte) (characters.Item, []characters.BoosterGranted, error) {
	u, err := h.choose(id, r, b)
	if err != nil {
		return characters.Item{}, nil, err
	}
	return s.UseBooster(context.Background(), u)
}
