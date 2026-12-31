package catalog

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"dnflocal/internal/pvf"
)

// OrdinaryEnchant resolves [enchant waste] and its monster cards. An
// [auto enchant] bead uses the independent random title enchantment table.
type OrdinaryEnchant struct {
	archive   *pvf.Archive
	equipment *PVFEquipmentLookup
	paths     map[uint32]string
	romeo567  map[uint32][]pvf.Token
	cards     sync.Map // uint32 -> *ordinaryEnchantCard
}

func ImportOrdinaryEnchant(a *pvf.Archive, equipment *PVFEquipmentLookup) (*OrdinaryEnchant, error) {
	if a == nil || equipment == nil || equipment.archive != a {
		return nil, fmt.Errorf("ordinary enchant: missing or mismatched script archive")
	}
	paths, err := ordinaryIndexedPaths(a, "list/stackable.lst")
	if err != nil {
		return nil, err
	}
	return &OrdinaryEnchant{archive: a, equipment: equipment, paths: paths}, nil
}

// BindOrbs567 runs after BindActivities567, before game sessions start.
// Validate the complete set in isolation so a bad event script leaves the
// original enchantments and their fame lookup available.
func (e *OrdinaryEnchant) BindOrbs567(t *UpgradeTicketCatalog) error {
	if e == nil || e.equipment == nil || t == nil || e.archive != t.archive || !t.Source.PermanentItems || e.romeo567 != nil {
		return fmt.Errorf("ordinary enchant: expected matching CN catalogs before binding Romeo orbs")
	}
	staged := &OrdinaryEnchant{archive: e.archive, equipment: e.equipment, paths: e.paths, romeo567: make(map[uint32][]pvf.Token)}
	// The remaining six cards come from the existing CN stackable index.
	for _, id := range []uint32{490044830, 490044831, 490044472, 490044473, 490044474, 490044475, 490044476, 490044477, 490044479, 490044480} {
		if e.paths[id] != "" {
			return fmt.Errorf("ordinary enchant: Romeo item %d conflicts with base catalog", id)
		}
		s, err := t.StackableScript(id)
		if err != nil {
			return err
		}
		staged.romeo567[id] = slices.Clone(s.Cells)
		if id == 490044830 || id == 490044831 {
			if _, err = staged.card(id); err != nil {
				return err
			}
			continue
		}
		cells, err := staged.stackable(id, "[enchant waste]")
		if err != nil {
			return err
		}
		// All eight scripts have a single fixed card, at tier zero.
		_, weighted := ordinarySectionTokens(cells, "[monster card id drop prob]")
		if weighted || len(section(cells, "[monster card id]")) != 1 {
			return fmt.Errorf("Romeo orb %d: expected one fixed card", id)
		}
		card, err := drawEnchantCard(cells, func(uint64) uint64 { return 0 })
		if err != nil {
			return fmt.Errorf("Romeo orb %d: %w", id, err)
		}
		c, err := staged.card(card)
		if err != nil {
			return fmt.Errorf("Romeo orb %d: %w", id, err)
		}
		if _, ok := c.tiers[0]; !ok {
			return fmt.Errorf("Romeo orb %d: card %d lacks base tier", id, card)
		}
	}
	e.romeo567 = staged.romeo567
	return nil
}

// BindRoadOrbs registers the three weapon beads in the same supplemental
// lookup as imported event cards. Resolve their targets before publishing.
func (e *OrdinaryEnchant) BindRoadOrbs(l *PrimevalRoadLoot) error {
	if e == nil || l == nil {
		return fmt.Errorf("missing road orb data")
	}
	additions := map[uint32][]pvf.Token{}
	for _, id := range []uint32{490044462, 490044463, 490044464} {
		it := l.Items[id]
		cells := it.Source.Cells
		if it.Kind != "[enchant waste]" || len(section(cells, "[monster card id]")) != 1 {
			return fmt.Errorf("invalid road orb %d", id)
		}
		card, err := drawEnchantCard(cells, func(uint64) uint64 { return 0 })
		if err != nil {
			return err
		}
		c, err := e.card(card)
		if err != nil {
			return err
		}
		if _, ok := c.tiers[0]; !ok {
			return fmt.Errorf("invalid road card %d", card)
		}
		additions[id] = slices.Clone(cells)
	}
	if e.romeo567 == nil {
		e.romeo567 = make(map[uint32][]pvf.Token)
	}
	for id, cells := range additions {
		e.romeo567[id] = cells
	}
	return nil
}

func (e *OrdinaryEnchant) IsTitle(target uint32) bool {
	if e == nil {
		return false
	}
	t, ok := e.equipment.Item(target)
	return ok && t.Kind == "[title name]"
}

func (e *OrdinaryEnchant) stackable(id uint32, want string) ([]pvf.Token, error) {
	if e == nil || e.archive == nil || id == 0 {
		return nil, fmt.Errorf("unknown enchantment item %d", id)
	}
	cells, ok := e.romeo567[id]
	if !ok {
		if e.paths[id] == "" {
			return nil, fmt.Errorf("unknown enchantment item %d", id)
		}
		var err error
		cells, err = e.archive.Tokens(e.paths[id])
		if err != nil {
			return nil, err
		}
	}
	kind := section(cells, "[stackable type]")
	if len(kind) != 2 || kind[0].Type != 6 || kind[0].Text != want || kind[1].Type != 0 {
		return nil, fmt.Errorf("enchantment item %d: expected %s", id, want)
	}
	return cells, nil
}

func (e *OrdinaryEnchant) IsBead(bead uint32) bool {
	_, err := e.stackable(bead, "[enchant waste]")
	return err == nil
}

// Unlike tier and effect blocks, these top-level sections are single-valued.
// An identical redeclaration is harmless. Taking only the first of two
// conflicting declarations could bypass a job restriction or alter the odds.
func checkEnchantSections(cells []pvf.Token) error {
	seen := make(map[string][]pvf.Token)
	for i, t := range cells {
		if t.Type != 3 {
			continue
		}
		switch t.Text {
		case "[stackable type]", "[equipment type]", "[usable job]", "[minimum level]", "[rarity]",
			"[monster card id]", "[monster card id drop prob]", "[string data]", "[unable use rarity]",
			"[bead limited usable item]", "[check usable itemlevel]", "[possible job and grow type]":
			j := i + 1
			for j < len(cells) && cells[j].Type != 3 {
				j++
			}
			values := cells[i+1 : j]
			if first, exists := seen[t.Text]; exists && !slices.Equal(first, values) {
				return fmt.Errorf("ambiguous enchantment section %s", t.Text)
			}
			seen[t.Text] = values
		}
	}
	return nil
}

// A weighted list has priority. Never silently fall back to the uniform
// list or reroll a missing or incompatible card.
func drawEnchantCard(cells []pvf.Token, draw func(uint64) uint64) (uint32, error) {
	if err := checkEnchantSections(cells); err != nil {
		return 0, err
	}
	rows, weighted := ordinarySectionTokens(cells, "[monster card id drop prob]")
	stride := 2
	if !weighted {
		rows = section(cells, "[monster card id]")
		stride = 1
	}
	if len(rows) == 0 || len(rows)%stride != 0 {
		return 0, fmt.Errorf("invalid enchantment pool")
	}
	var total uint64
	for i := 0; i < len(rows); i += stride {
		if rows[i].Type != 0 || rows[i].Value < 0 {
			return 0, fmt.Errorf("invalid enchantment card id")
		}
		if weighted {
			if rows[i+1].Type != 0 {
				return 0, fmt.Errorf("invalid enchantment weight")
			}
			if rows[i].Value > 0 && rows[i+1].Value > 0 {
				total += uint64(rows[i+1].Value)
			}
		} else if rows[i].Value == 0 {
			return 0, fmt.Errorf("empty enchantment card id")
		}
	}
	if !weighted {
		return uint32(rows[draw(uint64(len(rows)))].Value), nil
	}
	if total == 0 {
		return 0, fmt.Errorf("empty enchantment weights")
	}
	n := draw(total)
	for i := 0; i < len(rows); i += 2 {
		if rows[i].Value == 0 || rows[i+1].Value <= 0 {
			continue
		}
		w := uint64(rows[i+1].Value)
		if n < w {
			return uint32(rows[i].Value), nil
		}
		n -= w
	}
	return 0, fmt.Errorf("invalid enchantment draw")
}

type ordinaryEnchantCard struct {
	cells    []pvf.Token
	tiers    map[byte]fameKey
	fameRows []fameKey
	flatFame uint32
}

func parseOrdinaryEnchantCard(cells []pvf.Token) (*ordinaryEnchantCard, error) {
	if err := checkEnchantSections(cells); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(section(cells, "[string data]"), func(t pvf.Token) bool {
		return t.Type == 6 && strings.HasPrefix(t.Text, "[") && strings.HasSuffix(t.Text, "]")
	}) {
		return nil, fmt.Errorf("missing enchantment targets")
	}
	c := &ordinaryEnchantCard{cells: cells, tiers: make(map[byte]fameKey)}
	var table, legacy, legacyAttributes bool
	current := -1
	for _, b := range ordinaryBlocks(cells) {
		switch b.Tag {
		case "[enchant table]":
			if table || legacy {
				return nil, fmt.Errorf("nested enchantment table")
			}
			table = true
		case "[/enchant table]":
			if !table || current != -1 {
				return nil, fmt.Errorf("unmatched enchantment table")
			}
			table = false
		case "[enchant index]":
			// [buff character single enchant table] has its own indices.
			if !table {
				continue
			}
			if current != -1 || len(b.Values) != 1 || b.Values[0].Type != 0 || b.Values[0].Value < 0 || b.Values[0].Value > math.MaxUint8 {
				return nil, fmt.Errorf("invalid enchantment tier")
			}
			current = int(b.Values[0].Value)
			if _, ok := c.tiers[byte(current)]; ok {
				return nil, fmt.Errorf("duplicate enchantment tier %d", current)
			}
			c.tiers[byte(current)] = fameKey{}
		case "[/enchant index]":
			if !table {
				continue
			}
			if current == -1 {
				return nil, fmt.Errorf("unmatched enchantment tier")
			}
			current = -1
		case "[enchant]":
			if table || legacy {
				return nil, fmt.Errorf("nested legacy enchantment")
			}
			legacy = true
		case "[/enchant]":
			if !legacy {
				return nil, fmt.Errorf("unmatched legacy enchantment")
			}
			legacy = false
		default:
			if legacy && !strings.HasPrefix(b.Tag, "[/") {
				legacyAttributes = true
			}
			if b.Tag == "[fame table]" && len(b.Values) == 2 && b.Values[0].Type == 6 && b.Values[0].Text != "" && b.Values[1].Type == 0 && b.Values[1].Value >= 0 {
				key := fameKey{b.Values[0].Text, b.Values[1].Value}
				if current != -1 {
					c.tiers[byte(current)] = key
				}
				c.fameRows = append(c.fameRows, key)
			}
		}
	}
	if len(c.tiers) == 0 && legacyAttributes {
		c.tiers[0] = fameKey{}
	}
	if legacy || table || len(c.tiers) == 0 {
		return nil, fmt.Errorf("invalid enchantment table")
	}
	if row := section(cells, "[add fame value]"); len(row) > 0 && row[0].Type == 0 && row[0].Value > 0 {
		c.flatFame = uint32(row[0].Value)
	}
	return c, nil
}

func (e *OrdinaryEnchant) card(id uint32) (*ordinaryEnchantCard, error) {
	if e == nil {
		return nil, fmt.Errorf("missing ordinary enchantment rules")
	}
	if c, ok := e.cards.Load(id); ok {
		return c.(*ordinaryEnchantCard), nil
	}
	cells, err := e.stackable(id, "[material expert job]")
	if err != nil {
		return nil, err
	}
	c, err := parseOrdinaryEnchantCard(cells)
	if err != nil {
		return nil, fmt.Errorf("card %d: %w", id, err)
	}
	e.cards.Store(id, c)
	return c, nil
}

// An existing item can reference an old tier after a script update.
// Prefer the nearest lower tier, then the lowest one. A new enchantment
// must always match an exact tier in Roll.
func (c *ordinaryEnchantCard) fame(tier byte, resolve func(fameKey) (uint32, error)) uint32 {
	best := -1
	for index, key := range c.tiers {
		if key.name == "" {
			continue
		}
		i := int(index)
		if best < 0 || best > int(tier) && i < best || i <= int(tier) && i > best {
			best = i
		}
	}
	if best >= 0 {
		if v, err := resolve(c.tiers[byte(best)]); err == nil {
			return v
		}
	}
	if len(c.fameRows) > 0 {
		if v, err := resolve(c.fameRows[min(int(tier), len(c.fameRows)-1)]); err == nil {
			return v
		}
	}
	return c.flatFame
}

func (e *OrdinaryEnchant) CardFame(card uint32, tier byte) uint32 {
	if card == 0 {
		return 0
	}
	c, err := e.card(card)
	if err != nil {
		return 0
	}
	return c.fame(tier, e.equipment.fameValue)
}

var enchantRarities = map[string]int32{
	"common": 0, "normal": 0, "uncommon": 1, "rare": 2, "unique": 3, "epic": 4,
	"chronicle": 5, "legendary": 6, "myth": 7, "mythology": 7, "primeval": 8,
}

func enchantRestrictions(cells []pvf.Token, target Item, profession, growth byte, job string) error {
	if banned := section(cells, "[unable use rarity]"); len(banned) > 0 {
		rarity, exists, valid := ordinarySingleInt(target.Source.Cells, "[rarity]")
		if !exists || !valid {
			return fmt.Errorf("unknown enchantment target rarity")
		}
		for _, t := range banned {
			value, ok := t.Value, t.Type == 0
			if t.Type == 6 {
				name := strings.Trim(strings.ToLower(strings.TrimSpace(t.Text)), "[]")
				value, ok = enchantRarities[name]
			}
			if !ok || int64(value) == rarity {
				return fmt.Errorf("enchantment rarity restriction")
			}
		}
	}
	if jobs := section(cells, "[possible job and grow type]"); len(jobs) > 0 {
		if len(jobs)%2 != 0 {
			return fmt.Errorf("invalid enchantment job list")
		}
		match := false
		for i := 0; i < len(jobs); i += 2 {
			j, g := jobs[i], jobs[i+1]
			if (j.Type != 0 && j.Type != 6) || g.Type != 0 {
				return fmt.Errorf("invalid enchantment job row")
			}
			if g.Value >= 0 && g.Value != int32(growth) {
				continue
			}
			if j.Type == 0 && j.Value == int32(profession) || j.Type == 6 && (j.Text == "[all]" || strings.EqualFold(j.Text, job)) {
				match = true
			}
		}
		if !match {
			return fmt.Errorf("enchantment profession or growth restriction")
		}
	}
	return nil
}

func checkEnchantBead(cells []pvf.Token, target Item, profession, growth, level byte, job string, now time.Time) error {
	minLevel, _, valid := ordinarySingleInt(cells, "[minimum level]")
	if !valid || minLevel < 0 || int64(level) < minLevel || level == 0 || job == "" || job == "[all]" {
		return fmt.Errorf("invalid bead level or character")
	}
	if len(section(cells, "[usable job]")) > 0 && !titleEnchantJob(cells, job) {
		return fmt.Errorf("bead job mismatch")
	}
	// Permanent-item mode strips these dates before the catalog sees them.
	for _, b := range ordinaryBlocks(cells) {
		if b.Tag != "[expiration date]" {
			continue
		}
		if len(b.Values) != 1 || b.Values[0].Type != 6 {
			return fmt.Errorf("invalid bead expiration")
		}
		deadline, err := time.ParseInLocation(time.DateTime, strings.TrimSpace(b.Values[0].Text), time.FixedZone("CN", 8*3600))
		if err != nil || !now.Before(deadline) {
			return fmt.Errorf("invalid or expired bead")
		}
	}
	if ids := section(cells, "[bead limited usable item]"); len(ids) > 0 {
		ok := false
		for _, id := range ids {
			if id.Type != 0 || id.Value <= 0 {
				return fmt.Errorf("invalid bead item list")
			}
			if uint32(id.Value) == target.ID {
				ok = true
			}
		}
		if !ok {
			return fmt.Errorf("bead cannot be used on equipment %d", target.ID)
		}
	}
	if limits := section(cells, "[check usable itemlevel]"); len(limits) > 0 {
		lv, exists, valid := ordinarySingleInt(target.Source.Cells, "[minimum level]")
		if !valid || !exists || len(limits) != 2 || limits[0].Type != 0 || limits[1].Type != 0 || lv < int64(limits[0].Value) || lv > int64(limits[1].Value) {
			return fmt.Errorf("bead equipment level mismatch")
		}
	}
	return enchantRestrictions(cells, target, profession, growth, job)
}

func (c *ordinaryEnchantCard) allows(target Item, tier, profession, growth byte, job string) error {
	if _, ok := c.tiers[tier]; !ok {
		return fmt.Errorf("unknown enchantment tier %d", tier)
	}
	if !slices.ContainsFunc(section(c.cells, "[string data]"), func(t pvf.Token) bool {
		return t.Type == 6 && t.Text == target.Kind
	}) {
		return fmt.Errorf("incompatible enchantment slot %s", target.Kind)
	}
	for _, b := range ordinaryBlocks(target.Source.Cells) {
		if b.Tag != "[impossible contents]" {
			continue
		}
		for _, tok := range b.Values {
			switch tok.Text {
			case "enchant upgrade", "enchant", "[enchant]":
				return fmt.Errorf("equipment cannot be enchanted")
			}
		}
	}
	return enchantRestrictions(c.cells, target, profession, growth, job)
}

// Roll uses the server's item IDs, the bead's stored tier and the current
// character. The card ID never comes from the incoming request.
func (e *OrdinaryEnchant) Roll(bead, target uint32, tier, profession, growth, level byte, job string) (uint32, error) {
	source, err := e.stackable(bead, "[enchant waste]")
	if err != nil {
		return 0, err
	}
	item, ok := e.equipment.Item(target)
	if !ok {
		return 0, fmt.Errorf("unknown enchantment target %d", target)
	}
	if err := checkEnchantSections(item.Source.Cells); err != nil {
		return 0, err
	}
	job = strings.TrimSpace(job)
	if err := checkEnchantBead(source, item, profession, growth, level, job, time.Now()); err != nil {
		return 0, err
	}
	id, err := drawEnchantCard(source, rand.Uint64N)
	if err != nil {
		return 0, err
	}
	c, err := e.card(id)
	if err != nil {
		return 0, err
	}
	if err := c.allows(item, tier, profession, growth, job); err != nil {
		return 0, err
	}
	return id, nil
}
