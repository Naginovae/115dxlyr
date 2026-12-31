package catalog

import (
	"fmt"
	"slices"
	"strings"

	"dnflocal/internal/pvf"
)

type conquestJob struct {
	tag            string
	normal, legacy []string
}

type conquestWeapon struct {
	kind   string
	jobs   []string
	rarity int32
	legacy bool
}

type conquestWeapons struct {
	jobs map[[2]byte]*conquestJob
	gear map[uint32]conquestWeapon
}

func conquestWeaponKind(tag string) string {
	key := strings.ReplaceAll(strings.Trim(strings.ToLower(tag), "[]"), " ", "")
	switch key {
	case "heavysword":
		return "hsword"
	case "shortsword":
		return "ssword"
	case "lightsword":
		return "beamsword"
	case "handcannon":
		return "hcannon"
	case "blade":
		return "katana"
	case "blunt":
		return "club"
	case "boxingglove":
		return "boxglove"
	case "battleaxe":
		return "axe"
	}
	return key
}

// smartdropjobexpand.etc orders each job's growths from [NONE]. Equipment
// scripts use the .chr job tag, which can differ from the file's basename.
func conquestJobRules(cells []pvf.Token, jobs map[string]byte) (map[[2]byte]*conquestJob, error) {
	out := make(map[[2]byte]*conquestJob)
	growth := make(map[byte]byte)
	for len(cells) > 0 {
		if len(cells) < 4 || cells[0].Type != 3 || cells[1].Type != 3 || !strings.EqualFold(cells[2].Text, "[item]") {
			return nil, fmt.Errorf("invalid conquest smart drop job block")
		}
		job := &conquestJob{tag: strings.ToLower(cells[0].Text)}
		prof, ok := jobs[job.tag]
		n := growth[prof]
		if !ok || n > 5 || strings.EqualFold(cells[1].Text, "[none]") != (n == 0) {
			return nil, fmt.Errorf("invalid smart drop growth %s/%d", job.tag, n)
		}
		cells = cells[3:]
		for len(cells) > 0 && !strings.EqualFold(cells[0].Text, "[/item]") {
			if len(cells) < 2 || cells[0].Type != 3 || cells[1].Type != 3 {
				return nil, fmt.Errorf("invalid smart drop weapon definition")
			}
			kind := conquestWeaponKind(cells[1].Text)
			switch strings.ToLower(cells[0].Text) {
			case "[weapon]":
				job.normal = append(job.normal, kind)
			case "[weapon_legacy]":
				job.legacy = append(job.legacy, kind)
			case "[armor]":
			default:
				return nil, fmt.Errorf("unknown smart drop type %s", cells[0].Text)
			}
			cells = cells[2:]
			for len(cells) > 0 && cells[0].Type == 0 {
				cells = cells[1:]
			}
		}
		if len(cells) == 0 || len(job.normal) == 0 || len(job.legacy) == 0 {
			return nil, fmt.Errorf("incomplete smart drop job %s", job.tag)
		}
		out[[2]byte{prof, n}] = job
		growth[prof]++
		cells = cells[1:]
	}
	return out, nil
}

func loadConquestWeapons(idx *raidRewardIndex) (*conquestWeapons, error) {
	const path = "etc/smartdropjobexpand.etc"
	if _, ok := idx.archive.FindFile(path); !ok {
		return nil, nil
	}
	paths, err := ordinaryIndexedPaths(idx.archive, "list/character.lst")
	if err != nil {
		return nil, err
	}
	tags := make(map[string]byte)
	for id, path := range paths {
		source, err := ResolveScript(idx.archive, path)
		if err != nil {
			return nil, err
		}
		group := section(source.Cells, "[job]")
		if id > 255 || len(group) != 1 || group[0].Text == "" {
			return nil, fmt.Errorf("invalid conquest job %d", id)
		}
		tags[strings.ToLower(group[0].Text)] = byte(id)
	}
	cells, err := idx.archive.Tokens(path)
	if err != nil {
		return nil, err
	}
	jobs, err := conquestJobRules(cells, tags)
	if err != nil {
		return nil, err
	}
	out := &conquestWeapons{jobs: jobs, gear: map[uint32]conquestWeapon{}}
	legacy := map[uint32]bool{}
	for _, tables := range idx.tables {
		for _, g := range tables {
			if target := section(g, "[target]"); len(target) != 1 || target[0].Text != "weapon legacy" {
				continue
			}
			for _, b := range ordinaryBlocks(g) {
				if b.Tag != "[smart drop item]" {
					continue
				}
				pairs, err := textBlockInts(b.Values)
				if err != nil || len(pairs)%2 != 0 {
					return nil, fmt.Errorf("invalid legacy weapon table")
				}
				for ; len(pairs) > 0; pairs = pairs[2:] {
					legacy[uint32(pairs[0])] = true
				}
			}
		}
	}
	for id, item := range idx.items {
		if item.Kind != "[weapon]" {
			continue
		}
		path := idx.equipment[id]
		s, err := ResolveScript(idx.archive, path)
		if err != nil {
			return nil, err
		}
		if level := section(s.Cells, "[minimum level]"); len(level) != 1 || level[0].Value != 115 {
			continue
		}
		parts := strings.Split(path, "/")
		i := slices.Index(parts, "weapon")
		rarity := section(s.Cells, "[rarity]")
		if i < 0 || i+2 >= len(parts) || len(rarity) != 1 || rarity[0].Type != 0 || rarity[0].Value < 0 {
			return nil, fmt.Errorf("invalid smart drop weapon %d", id)
		}
		w := conquestWeapon{kind: parts[i+1], rarity: rarity[0].Value, legacy: legacy[id]}
		for _, v := range section(s.Cells, "[usable job]") {
			w.jobs = append(w.jobs, strings.ToLower(v.Text))
		}
		out.gear[id] = w
	}
	return out, nil
}

// Select the item by its original weight first. Only if the selected
// rarity and legacy class contain both compatible and other weapons do we
// split their odds equally, preserving relative weights within each side.
func (w *conquestWeapons) prefer(rnd OrdinaryRandom, job *conquestJob, selected RaidReward, rows []RaidReward) (RaidReward, error) {
	base, ok := w.gear[selected.Item]
	if !ok {
		return selected, nil
	}
	kinds := job.normal
	if base.legacy {
		kinds = job.legacy
	}
	var pools [2][]RaidReward
	for _, entry := range rows {
		candidate, ok := w.gear[entry.Item]
		if !ok || entry.Weight == 0 || candidate.rarity != base.rarity || candidate.legacy != base.legacy {
			continue
		}
		side := 1
		if slices.Contains(candidate.jobs, job.tag) && slices.Contains(kinds, candidate.kind) {
			side = 0
		}
		pools[side] = append(pools[side], entry)
	}
	if len(pools[0]) == 0 || len(pools[1]) == 0 {
		return selected, nil
	}
	n, err := rnd.NextInt(2)
	if err != nil {
		return RaidReward{}, err
	}
	if n < 0 || n > 1 {
		return RaidReward{}, fmt.Errorf("invalid conquest weapon choice %d", n)
	}
	return pickConquestReward(rnd, pools[n])
}
