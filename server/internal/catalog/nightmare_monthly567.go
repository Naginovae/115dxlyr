package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
)

// NightmareMonthlyRules567 is an authored reward/phase descriptor only.
// No award may be inferred from a provisional known score: full native hit
// and phase telemetry, ranking cutoffs and closed-period settlement still
// need independent confirmation. This parser preserves all tiers, rather
// than the legacy implementation's unconditional first-place bundle.
type NightmareMonthlyRules567 struct {
	Rate, Minimum      []NightmareRewardTier567
	Best               map[uint32]NightmareBestTier567
	Phases             map[uint32][]NightmarePhaseRate567
	RateMail, BestMail [2]string
}
type NightmareRewardItem567 struct{ Item, Count uint32 }
type NightmareRewardTier567 struct {
	Cutoff uint32
	Reward NightmareRewardItem567
}
type NightmareBestTier567 struct {
	Cutoffs []uint32
	Rewards []NightmareRewardItem567
}
type NightmarePhaseRate567 struct {
	Phase uint32
	Rate  float64
}

func ReadNightmareMonthlyRules567(a *pvf.Archive) (NightmareMonthlyRules567, error) {
	var out NightmareMonthlyRules567
	if a == nil {
		return out, fmt.Errorf("missing current Nightmare archive")
	}
	table, e := a.CachedCompiledTable("contents/2025/unshacklednightmare/etc/challenge.ctp")
	if e != nil {
		return out, e
	}
	if table.SHA256 != Nightmare567CTP {
		return out, fmt.Errorf("unverified Nightmare monthly CTP")
	}
	return parseNightmareMonthlyRules567(table)
}
func parseNightmareMonthlyRules567(t pvf.CompiledTable) (NightmareMonthlyRules567, error) {
	out := NightmareMonthlyRules567{Best: map[uint32]NightmareBestTier567{}, Phases: map[uint32][]NightmarePhaseRate567{}}
	rows := func(parent int, name string) []pvf.CompiledRecord {
		var found []pvf.CompiledRecord
		for _, r := range t.Records {
			if r.Parent == parent && r.Name == name {
				found = append(found, r)
			}
		}
		return found
	}
	one := func(parent int, name string) (pvf.CompiledRecord, error) {
		v := rows(parent, name)
		if len(v) != 1 {
			return pvf.CompiledRecord{}, fmt.Errorf("invalid Nightmare %s under %d", name, parent)
		}
		return v[0], nil
	}
	integer := func(c pvf.CompiledCell) (uint32, error) {
		if c.Type != 4 && c.Type != 5 || c.Number < 0 || c.Number > 4294967295 || float64(uint32(c.Number)) != c.Number {
			return 0, fmt.Errorf("invalid Nightmare integer")
		}
		return uint32(c.Number), nil
	}
	reward := func(a, b pvf.CompiledCell) (NightmareRewardItem567, error) {
		x, e := integer(a)
		if e != nil || x == 0 {
			return NightmareRewardItem567{}, fmt.Errorf("invalid Nightmare reward item")
		}
		y, e := integer(b)
		if e != nil || y == 0 {
			return NightmareRewardItem567{}, fmt.Errorf("invalid Nightmare reward quantity")
		}
		return NightmareRewardItem567{x, y}, nil
	}
	ladder := func(name string) ([]NightmareRewardTier567, error) {
		r, e := one(-1, name)
		if e != nil {
			return nil, e
		}
		if len(r.Cells) == 0 || len(r.Cells)%3 != 0 {
			return nil, fmt.Errorf("invalid Nightmare ladder")
		}
		var tiers []NightmareRewardTier567
		var prior uint32
		for k := 0; k < len(r.Cells); k += 3 {
			v, e := integer(r.Cells[k])
			if e != nil || v <= prior || v > 100 {
				return nil, fmt.Errorf("invalid Nightmare ranked cutoff")
			}
			p, e := reward(r.Cells[k+1], r.Cells[k+2])
			if e != nil {
				return nil, e
			}
			tiers = append(tiers, NightmareRewardTier567{v, p})
			prior = v
		}
		return tiers, nil
	}
	var e error
	if out.Rate, e = ladder("[rate ranking reward]"); e != nil {
		return out, e
	}
	if out.Minimum, e = ladder("[minimum ranking reward]"); e != nil {
		return out, e
	}
	best, e := one(-1, "[best ranking reward]")
	if e != nil {
		return out, e
	}
	for _, v := range rows(best.Index, "[info]") {
		d, e := one(v.Index, "[dungeon index]")
		if e != nil || len(d.Cells) != 1 {
			return out, fmt.Errorf("invalid Nightmare best dungeon")
		}
		id, e := integer(d.Cells[0])
		if e != nil || id == 0 || len(out.Best[id].Rewards) != 0 {
			return out, fmt.Errorf("duplicate or invalid Nightmare best dungeon")
		}
		c, e := one(v.Index, "[best]")
		if e != nil || len(c.Cells) == 0 {
			return out, fmt.Errorf("missing Nightmare best cutoffs")
		}
		var tier NightmareBestTier567
		var prior uint32
		for _, x := range c.Cells {
			n, e := integer(x)
			if e != nil || n <= prior {
				return out, fmt.Errorf("invalid Nightmare best cutoff")
			}
			tier.Cutoffs = append(tier.Cutoffs, n)
			prior = n
		}
		r, e := one(v.Index, "[reward]")
		if e != nil || len(r.Cells) == 0 || len(r.Cells)%2 != 0 {
			return out, fmt.Errorf("invalid Nightmare best reward")
		}
		for k := 0; k < len(r.Cells); k += 2 {
			p, e := reward(r.Cells[k], r.Cells[k+1])
			if e != nil {
				return out, e
			}
			tier.Rewards = append(tier.Rewards, p)
		}
		if len(tier.Cutoffs) != len(tier.Rewards) {
			return out, fmt.Errorf("unpaired Nightmare best values")
		}
		out.Best[id] = tier
	}
	if len(out.Best) == 0 {
		return out, fmt.Errorf("missing Nightmare best reward dungeons")
	}
	ph, e := one(-1, "[monster phase info]")
	if e != nil {
		return out, e
	}
	for _, v := range rows(ph.Index, "[info]") {
		m, e := one(v.Index, "[monster index]")
		if e != nil || len(m.Cells) != 1 {
			return out, fmt.Errorf("invalid Nightmare phase monster")
		}
		id, e := integer(m.Cells[0])
		if e != nil || id == 0 || len(out.Phases[id]) != 0 {
			return out, fmt.Errorf("invalid Nightmare phase monster")
		}
		r, e := one(v.Index, "[phase kill monster point rate]")
		if e != nil || len(r.Cells) == 0 || len(r.Cells)%2 != 0 {
			return out, fmt.Errorf("invalid Nightmare phase rates")
		}
		var total float64
		for k := 0; k < len(r.Cells); k += 2 {
			n, e := integer(r.Cells[k])
			x := r.Cells[k+1]
			if e != nil || x.Type != 4 && x.Type != 5 || x.Number <= 0 || x.Number > 1 || k > 0 && n <= out.Phases[id][k/2-1].Phase {
				return out, fmt.Errorf("invalid Nightmare phase rate")
			}
			out.Phases[id] = append(out.Phases[id], NightmarePhaseRate567{n, x.Number})
			total += x.Number
		}
		if total < 0.9999999 || total > 1.0000001 {
			return out, fmt.Errorf("Nightmare phase score does not sum to one")
		}
	}
	mail := func(name string) ([2]string, error) {
		var r [2]string
		v, e := one(-1, name)
		if e != nil || len(v.Cells) != 2 {
			return r, fmt.Errorf("invalid Nightmare ranking mail")
		}
		for j, x := range v.Cells {
			if x.Type != 2 || x.Text == "" {
				return r, fmt.Errorf("invalid Nightmare ranking mail reference")
			}
			r[j] = x.Text
		}
		return r, nil
	}
	if out.RateMail, e = mail("[mail rate ranking reward]"); e != nil {
		return out, e
	}
	if out.BestMail, e = mail("[mail best ranking reward]"); e != nil {
		return out, e
	}
	return out, nil
}
