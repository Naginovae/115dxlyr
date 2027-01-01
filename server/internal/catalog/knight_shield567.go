package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type KnightShieldFeature567 struct {
	Rules    map[uint32]KnightShieldRule567
	verified bool
	Items    map[uint32]Item
	physical bool
}

func (f *KnightShieldFeature567) Verified() bool { return f != nil && f.verified }
func LoadKnightShieldFeature567(a *pvf.Archive) (*KnightShieldFeature567, error) {
	if a == nil || a.Snapshot().Checksum != "74dbf5424fa01c0336f8c5b9528b09ebd01fb2d9313a38957aecff22b12c508f" {
		return nil, fmt.Errorf("shield source mismatch")
	}
	sc, e := ReadScript(a, KnightShieldsPath567)
	if e != nil || sc.SHA256 != "05e3a07f321530754b6194cbea8cf257c73256d11fe4b6b59269870e9877fc5f" {
		return nil, fmt.Errorf("shield rule digest mismatch: %v", e)
	}
	rules, e := ParseKnightShields567(sc.Cells)
	if e != nil || len(rules) != 25 {
		return nil, fmt.Errorf("invalid shield rules: %v", e)
	}
	return &KnightShieldFeature567{Rules: rules, verified: true}, nil
}
func (f *KnightShieldFeature567) Physical() bool { return f.Verified() && f.physical }
func (f *KnightShieldFeature567) BindPhysical(a *pvf.Archive, eq *PVFEquipmentLookup) error {
	if !f.Verified() || a == nil || eq == nil {
		return fmt.Errorf("physical shield source unavailable")
	}
	items := map[uint32]Item{}
	for id, src := range knightShieldItems567 {
		if _, ok := f.Rules[id]; !ok {
			return fmt.Errorf("invalid physical shield")
		}
		s, e := ReadScript(a, src.Path)
		if e != nil || s.SHA256 != src.SHA {
			return fmt.Errorf("physical shield digest %d: %v", id, e)
		}
		k := section(s.Cells, "[equipment type]")
		if len(k) != 2 || k[0].Text != "[support weapon]" || k[1].Value != 21 || !roadInts(section(s.Cells, "[sub type]"), 3) {
			return fmt.Errorf("unsupported shield equipment type")
		}
		jobs := section(s.Cells, "[usable job]")
		if len(jobs) != 1 || jobs[0].Text != "[knight]" {
			return fmt.Errorf("shield profession mismatch")
		}
		if len(section(s.Cells, "[durability]")) != 0 {
			return fmt.Errorf("unexpected shield durability")
		}
		items[id] = Item{ID: id, Kind: "[support weapon]", MinimumLevel: 1, Source: s}
	}
	if len(items) != 25 {
		return fmt.Errorf("incomplete physical shield source")
	}
	eq.mu.Lock()
	defer eq.mu.Unlock()
	for id, v := range items {
		eq.paths[id] = v.Source.Path
		eq.cache[id] = pvfEquipmentCacheEntry{item: v, done: true, ok: true}
	}
	f.Items = items
	f.physical = true
	return nil
}
