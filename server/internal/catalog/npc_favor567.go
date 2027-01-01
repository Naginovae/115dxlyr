package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

type NPCFavorGift567 struct {
	Count    uint32
	Min, Max uint16
}
type NPCFavorRules567 struct {
	Source                   string
	MinimumLevel, DailyLimit byte
	Leaders                  map[uint32]uint32
	Shared                   map[uint32]uint32
	Common                   map[uint32]NPCFavorGift567
	Extra                    map[[2]int64]NPCFavorGift567
	Colors                   map[byte]bool
}

func ImportNPCFavor567(a *pvf.Archive) (NPCFavorRules567, error) {
	r := NPCFavorRules567{Leaders: map[uint32]uint32{}, Shared: map[uint32]uint32{}, Common: map[uint32]NPCFavorGift567{}, Extra: map[[2]int64]NPCFavorGift567{}, Colors: map[byte]bool{}}
	if a == nil {
		return r, fmt.Errorf("missing favor source")
	}
	r.Source = a.Snapshot().Checksum
	s, e := ResolveScript(a, "etc/npcfavorsystem.etc")
	if e != nil {
		return r, e
	}
	ints := func(key string) ([]int32, error) {
		cells := section(s.Cells, key)
		out := []int32{}
		for _, c := range cells {
			if c.Type != 0 {
				return nil, fmt.Errorf("invalid favor field %s", key)
			}
			out = append(out, c.Value)
		}
		return out, nil
	}
	single := func(key string) (int32, error) {
		n, e := ints(key)
		if e != nil || len(n) != 1 || n[0] <= 0 {
			return 0, fmt.Errorf("invalid favor scalar %s", key)
		}
		return n[0], nil
	}
	min, e := single("[favor condition level]")
	if e != nil || min > 255 {
		return r, fmt.Errorf("invalid favor minimum level")
	}
	limit, e := single("[favor gift limit]")
	if e != nil || limit > 255 {
		return r, fmt.Errorf("invalid favor daily limit")
	}
	count, e := single("[favor gift item count]")
	if e != nil {
		return r, e
	}
	r.MinimumLevel, r.DailyLimit = byte(min), byte(limit)
	leaders, e := ints("[total favor leader npc]")
	if e != nil {
		return r, e
	}
	for _, v := range leaders {
		if v <= 0 {
			return r, fmt.Errorf("invalid leader")
		}
		r.Leaders[uint32(v)] = 0
	}
	if len(r.Leaders) == 0 || len(r.Leaders) > 255 {
		return r, fmt.Errorf("invalid leader count")
	}
	gift := func(cnt, lo, hi int32) (NPCFavorGift567, error) {
		if cnt <= 0 || lo <= 0 || hi < lo || hi > 65535 {
			return NPCFavorGift567{}, fmt.Errorf("invalid gift bounds")
		}
		return NPCFavorGift567{uint32(cnt), uint16(lo), uint16(hi)}, nil
	}
	common, e := ints("[favor level point up]")
	if e != nil || len(common)%3 != 0 {
		return r, fmt.Errorf("invalid gift table")
	}
	for i := 0; i < len(common); i += 3 {
		g, e := gift(count, common[i+1], common[i+2])
		if e != nil || common[i] <= 0 {
			return r, fmt.Errorf("invalid common gift")
		}
		id := uint32(common[i])
		if old, ok := r.Common[id]; ok && old != g {
			return r, fmt.Errorf("conflicting gift")
		}
		r.Common[id] = g
	}
	extraCells := section(s.Cells, "[extra favor gift]")
	var extra []int32
	for i, c := range extraCells {
		if i%6 == 5 {
			if c.Type != 6 && c.Type != 8 {
				return r, fmt.Errorf("invalid gift label")
			}
			extra = append(extra, 0)
		} else {
			if c.Type != 0 {
				return r, fmt.Errorf("invalid gift numeric field")
			}
			extra = append(extra, c.Value)
		}
	}
	if len(extra)%6 != 0 {
		return r, fmt.Errorf("invalid extra gift table")
	}
	for i := 0; i < len(extra); i += 6 {
		if extra[i+3] < 0 || extra[i+4] < 0 {
			continue
		}
		g, e := gift(extra[i+2], extra[i+3], extra[i+4])
		if e != nil || extra[i+1] <= 0 || extra[i] < -1 {
			return r, fmt.Errorf("invalid extra gift")
		}
		k := [2]int64{int64(extra[i]), int64(extra[i+1])}
		if old, ok := r.Extra[k]; ok && old != g {
			return r, fmt.Errorf("conflicting extra favor gift")
		}
		r.Extra[k] = g
	}
	paletteCells := section(s.Cells, "[npc color map]")
	var palette []int32
	for i, c := range paletteCells {
		if i%5 == 4 {
			if c.Type != 6 && c.Type != 8 {
				return r, fmt.Errorf("invalid palette label")
			}
			palette = append(palette, 0)
		} else {
			if c.Type != 0 || c.Value < 0 || c.Value > 255 {
				return r, fmt.Errorf("invalid palette numeric")
			}
			palette = append(palette, c.Value)
		}
	}
	if len(palette)%5 != 0 {
		return r, fmt.Errorf("invalid color palette")
	}
	for i := 0; i < len(palette); i += 5 {
		v := palette[i]
		if v < 0 || v > 255 {
			return r, fmt.Errorf("invalid palette ID")
		}
		r.Colors[byte(v)] = true
	}
	idx, e := a.Tokens("list/npc.lst")
	if e != nil {
		return r, e
	}
	paths, e := IndexedPaths(idx)
	if e != nil {
		return r, e
	}
	for id, path := range paths {
		script, e := ResolveScript(a, path)
		if e != nil {
			if _, leader := r.Leaders[id]; leader {
				return r, fmt.Errorf("leader source missing %d", id)
			}
			continue
		}
		if _, leader := r.Leaders[id]; leader {
			v := section(script.Cells, "[favor level point]")
			if len(v) == 0 {
				return r, fmt.Errorf("missing leader thresholds")
			}
			var prev int32
			for _, c := range v {
				if c.Type != 0 || c.Value <= prev {
					return r, fmt.Errorf("invalid leader thresholds")
				}
				prev = c.Value
			}
			r.Leaders[id] = uint32(prev)
		} else if v := section(script.Cells, "[favor sharing]"); len(v) == 1 && v[0].Type == 0 && v[0].Value > 0 {
			if _, ok := r.Leaders[uint32(v[0].Value)]; ok {
				r.Shared[id] = uint32(v[0].Value)
			}
		}
	}
	for id, v := range r.Leaders {
		if v == 0 {
			return r, fmt.Errorf("unresolved favor leader %d", id)
		}
	}
	return r, nil
}
func (r NPCFavorRules567) Recipient(npc uint32, dye bool) (uint32, bool) {
	if r.Leaders[npc] > 0 {
		return npc, true
	}
	if !dye {
		if id := r.Shared[npc]; r.Leaders[id] > 0 {
			return id, true
		}
	}
	return 0, false
}
func (r NPCFavorRules567) Quote(leader, item uint32) (NPCFavorGift567, bool) {
	if r.Leaders[leader] == 0 {
		return NPCFavorGift567{}, false
	}
	if v, ok := r.Extra[[2]int64{int64(leader), int64(item)}]; ok {
		return v, true
	}
	if v, ok := r.Extra[[2]int64{-1, int64(item)}]; ok {
		return v, true
	}
	v, ok := r.Common[item]
	return v, ok
}
