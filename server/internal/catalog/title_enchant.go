package catalog

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"dnflocal/internal/pvf"
)

// TitleEnchant is the [auto enchant] channel. Both item definitions are
// resolved from the server's PVF indexes, independently of any client fields.
type TitleEnchant struct {
	archive       *pvf.Archive
	beads, titles map[uint32]string
	pools         map[uint16][]titleEnchantEntry
}

type titleEnchantEntry struct {
	index  byte
	weight uint64
	jobs   []string
}

func ImportTitleEnchant(a *pvf.Archive) (*TitleEnchant, error) {
	if a == nil {
		return nil, fmt.Errorf("title enchant: missing script archive")
	}
	cells, err := a.Tokens("etc/randomtitleenchant.etc")
	if err != nil {
		return nil, err
	}
	pools, err := parseTitleEnchantPools(cells)
	if err != nil {
		return nil, err
	}
	beads, err := ordinaryIndexedPaths(a, "list/stackable.lst")
	if err != nil {
		return nil, err
	}
	titles, err := ordinaryIndexedPaths(a, "list/equipment.lst")
	if err != nil {
		return nil, err
	}
	return &TitleEnchant{archive: a, beads: beads, titles: titles, pools: pools}, nil
}

// Each entry contains index, effect count, weight, then one or more
// (job, skill, level) triples. A multi-job entry has only one probability.
// Keep the script's original index even when adjacent entries are excluded.
func parseTitleEnchantPools(cells []pvf.Token) (map[uint16][]titleEnchantEntry, error) {
	pools := make(map[uint16][]titleEnchantEntry)
	for i := 0; i < len(cells); i++ {
		if cells[i].Type != 3 || cells[i].Text != "[index]" {
			continue
		}
		i++
		if i >= len(cells) || cells[i].Type != 0 || cells[i].Value <= 0 || cells[i].Value > math.MaxUint16 {
			return nil, fmt.Errorf("invalid title enchant pool at cell %d", i)
		}
		id := uint16(cells[i].Value)
		if _, ok := pools[id]; ok {
			return nil, fmt.Errorf("duplicate title enchant pool %d", id)
		}
		i++
		var entries []titleEnchantEntry
		var seen [256]bool
		for i < len(cells) && cells[i].Type != 3 {
			if len(cells)-i < 3 || cells[i].Type != 0 || cells[i+1].Type != 0 || cells[i+2].Type != 0 {
				return nil, fmt.Errorf("invalid title enchant row in pool %d", id)
			}
			index, count, weight := cells[i].Value, int(cells[i+1].Value), cells[i+2].Value
			i += 3
			if index <= 0 || index > math.MaxUint8 || seen[index] || count <= 0 || count > (len(cells)-i)/3 || weight < 0 {
				return nil, fmt.Errorf("invalid title enchant entry %d/%d", id, index)
			}
			seen[index] = true
			entry := titleEnchantEntry{index: byte(index), weight: uint64(weight)}
			for range count {
				job, skill, level := cells[i], cells[i+1], cells[i+2]
				i += 3
				if job.Type != 6 || job.Text == "" || skill.Type != 0 || level.Type != 0 {
					return nil, fmt.Errorf("invalid title enchant effect %d/%d", id, index)
				}
				// The CN115 auto-enchant path accepts only byte-sized skills.
				if skill.Value > 0 && skill.Value <= math.MaxUint8 && level.Value >= 0 && level.Value <= math.MaxUint8 {
					entry.jobs = append(entry.jobs, strings.ToLower(job.Text))
				}
			}
			if entry.weight > 0 && len(entry.jobs) > 0 {
				entries = append(entries, entry)
			}
		}
		if i >= len(cells) || cells[i].Text != "[/index]" {
			return nil, fmt.Errorf("unterminated title enchant pool %d", id)
		}
		pools[id] = entries
	}
	if len(pools) == 0 {
		return nil, fmt.Errorf("empty title enchant table")
	}
	return pools, nil
}

func titleEnchantJob(cells []pvf.Token, job string) bool {
	allowed := false
	for _, c := range section(cells, "[usable job]") {
		if c.Type != 6 {
			return false
		}
		if c.Text == "[all]" || strings.EqualFold(c.Text, job) {
			allowed = true
		}
	}
	return allowed
}

func titleEnchantPool(source, target []pvf.Token, title uint32, job string, level byte, now time.Time) (uint16, error) {
	kind := section(source, "[stackable type]")
	equip := section(target, "[equipment type]")
	if len(kind) < 2 || kind[0].Type != 6 || kind[0].Text != "[auto enchant]" || kind[1].Type != 0 || len(equip) == 0 || equip[0].Type != 6 || equip[0].Text != "[title name]" {
		return 0, fmt.Errorf("expected auto-enchant bead and title")
	}
	minLevel, hasLevel, valid := ordinarySingleInt(source, "[minimum level]")
	if !hasLevel || !valid || minLevel < 0 || int64(level) < minLevel || !titleEnchantJob(source, job) || !titleEnchantJob(target, job) {
		return 0, fmt.Errorf("title enchant job or level mismatch")
	}
	// The archive omits this field when the local permanent-item policy is on.
	if date, present := ordinarySectionTokens(source, "[expiration date]"); present {
		if len(date) != 1 || date[0].Type != 6 {
			return 0, fmt.Errorf("invalid title bead expiration")
		}
		deadline, err := time.ParseInLocation(time.DateTime, strings.TrimSpace(date[0].Text), time.FixedZone("CN", 8*3600))
		if err != nil || !now.Before(deadline) {
			return 0, fmt.Errorf("invalid or expired title bead")
		}
	}
	allowed := false
	for _, id := range section(source, "[bead limited usable item]") {
		if id.Type != 0 || id.Value <= 0 {
			return 0, fmt.Errorf("invalid title bead whitelist")
		}
		if uint32(id.Value) == title {
			allowed = true
		}
	}
	if !allowed {
		return 0, fmt.Errorf("bead does not allow title %d", title)
	}
	pool, present, valid := ordinarySingleInt(source, "[random title enchant]")
	if !present || !valid || pool <= 0 || pool > math.MaxUint16 {
		return 0, fmt.Errorf("missing or invalid random title enchant pool")
	}
	return uint16(pool), nil
}

func pickTitleEnchant(entries []titleEnchantEntry, job string, draw func(uint64) uint64) (byte, error) {
	eligible := func(row titleEnchantEntry) bool {
		return slices.Contains(row.jobs, job) || slices.Contains(row.jobs, "[all]")
	}
	var total uint64
	for _, row := range entries {
		if eligible(row) {
			total += row.weight
		}
	}
	if total == 0 {
		return 0, fmt.Errorf("no title enchant for job %s", job)
	}
	value := draw(total)
	for _, row := range entries {
		if !eligible(row) {
			continue
		}
		if value < row.weight {
			return row.index, nil
		}
		value -= row.weight
	}
	return 0, fmt.Errorf("invalid title enchant draw")
}

// Roll returns the pool ID and the original one-byte PVF row index for
// state[97:100]. The title's own [skill data up] is unrelated to this roll.
func (e *TitleEnchant) Roll(bead, title uint32, job string, level byte) (uint16, byte, error) {
	job = strings.ToLower(strings.TrimSpace(job))
	if e == nil || e.archive == nil || bead == 0 || title == 0 || e.beads[bead] == "" || e.titles[title] == "" || job == "" || job == "[all]" || level == 0 {
		return 0, 0, fmt.Errorf("invalid title enchant request")
	}
	source, err := e.archive.Tokens(e.beads[bead])
	if err != nil {
		return 0, 0, err
	}
	target, err := e.archive.Tokens(e.titles[title])
	if err != nil {
		return 0, 0, err
	}
	pool, err := titleEnchantPool(source, target, title, job, level, time.Now())
	if err != nil {
		return 0, 0, err
	}
	index, err := pickTitleEnchant(e.pools[pool], job, rand.Uint64N)
	if err != nil {
		return 0, 0, fmt.Errorf("pool %d: %w", pool, err)
	}
	return pool, index, nil
}
