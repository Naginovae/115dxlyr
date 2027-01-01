package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"math/big"
	"strconv"
)

type ExplorerWalletOffer struct{ Item, Level, Price, Limit uint32 }
type ExplorerWalletRule struct {
	Shop                                       byte
	Maximum, ExperiencePerPoint, PointsPerStep uint32
	Reset                                      bool
	Offers                                     map[uint32]ExplorerWalletOffer
}
type ExplorerWalletCatalog struct {
	MaximumLevel                   uint32
	RateNumerator, RateDenominator uint64
	Costs                          []uint64
	Shops                          map[byte]ExplorerWalletRule
}

func ImportExplorerWallet(a *pvf.Archive) (*ExplorerWalletCatalog, error) {
	if a == nil {
		return nil, fmt.Errorf("explorer source absent")
	}
	c, e := a.Tokens("etc/adventurersystem/adventurersystem2018.etc")
	if e != nil {
		return nil, e
	}
	out := &ExplorerWalletCatalog{Shops: map[byte]ExplorerWalletRule{}}
	max, _, ok := ordinarySingleInt(c, "[max adventure level]")
	if !ok || max <= 0 || max > 65535 {
		return nil, fmt.Errorf("invalid explorer maximum")
	}
	out.MaximumLevel = uint32(max)
	rate := section(c, "[adventure exp rate]")
	if len(rate) != 1 || rate[0].Type != 2 || rate[0].Number <= 0 {
		return nil, fmt.Errorf("invalid explorer rate")
	}
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(float64(rate[0].Number), 'g', 7, 32))
	if !ok || !r.Num().IsUint64() || !r.Denom().IsUint64() {
		return nil, fmt.Errorf("invalid explorer rate fraction")
	}
	out.RateNumerator, out.RateDenominator = r.Num().Uint64(), r.Denom().Uint64()
	levels := section(c, "[adventure exp table]")
	if len(levels)%2 != 0 || len(levels)/2 < int(max) {
		return nil, fmt.Errorf("invalid explorer exp chart")
	}
	for i := 0; i < len(levels); i += 2 {
		v, e := strconv.ParseUint(levels[i+1].Text, 10, 64)
		if e != nil || levels[i].Type != 0 || levels[i].Value != int32(i/2+1) || levels[i+1].Type != 6 || i == 0 && v != 0 || i > 0 && v <= out.Costs[i/2-1] {
			return nil, fmt.Errorf("invalid explorer exp row")
		}
		out.Costs = append(out.Costs, v)
	}
	shops, e := textBlocks(c, "shop")
	if e != nil {
		return nil, e
	}
	for _, b := range shops {
		shop, _, ok := ordinarySingleInt(b, "[index]")
		cap, _, ok2 := ordinarySingleInt(b, "[max shop point]")
		if !ok || !ok2 || shop < 0 || shop > 4 || cap < 0 {
			return nil, fmt.Errorf("invalid explorer shop")
		}
		k := ExplorerWalletRule{Shop: byte(shop), Maximum: uint32(cap), Reset: hasSection(b, "[reset point]"), Offers: map[uint32]ExplorerWalletOffer{}}
		earn := section(b, "[exp to get shop point]")
		if len(earn) != 0 {
			if len(earn) != 2 || earn[0].Type != 0 || earn[1].Type != 0 || earn[0].Value <= 0 || earn[1].Value <= 0 {
				return nil, fmt.Errorf("invalid explorer earning rule")
			}
			k.ExperiencePerPoint, k.PointsPerStep = uint32(earn[0].Value), uint32(earn[1].Value)
		}
		offers := section(b, "[adventurer shop purchase info]")
		if len(offers)%5 != 0 {
			return nil, fmt.Errorf("invalid explorer offers")
		}
		for i := 0; i < len(offers); i += 5 {
			v := offers[i : i+5]
			for _, t := range v {
				if t.Type != 0 {
					return nil, fmt.Errorf("invalid explorer offer data")
				}
			}
			if v[0].Value <= 0 || v[1].Value <= 0 || int64(v[1].Value) > max || v[2].Value < 0 || v[3].Value <= 0 || v[4].Value != 3 {
				return nil, fmt.Errorf("invalid explorer offer")
			}
			id := uint32(v[0].Value)
			if _, ok := k.Offers[id]; ok {
				return nil, fmt.Errorf("duplicate explorer item")
			}
			k.Offers[id] = ExplorerWalletOffer{id, uint32(v[1].Value), uint32(v[2].Value), uint32(v[3].Value)}
		}
		if _, ok := out.Shops[k.Shop]; ok {
			return nil, fmt.Errorf("duplicate explorer shop")
		}
		out.Shops[k.Shop] = k
	}
	if len(out.Shops) == 0 {
		return nil, fmt.Errorf("missing explorer shops")
	}
	return out, nil
}
func (c *ExplorerWalletCatalog) Project(xp uint64) (uint32, uint64, error) {
	if c == nil || c.RateDenominator == 0 || len(c.Costs) < int(c.MaximumLevel) {
		return 0, 0, fmt.Errorf("invalid explorer catalog")
	}
	val := new(big.Int).SetUint64(xp)
	val.Mul(val, new(big.Int).SetUint64(c.RateNumerator))
	val.Div(val, new(big.Int).SetUint64(c.RateDenominator))
	if !val.IsUint64() {
		return 0, 0, fmt.Errorf("explorer experience overflow")
	}
	left := val.Uint64()
	level := uint32(1)
	for level < c.MaximumLevel && left >= c.Costs[level] {
		left -= c.Costs[level]
		level++
	}
	if level == c.MaximumLevel {
		left = 0
	}
	return level, left, nil
}
