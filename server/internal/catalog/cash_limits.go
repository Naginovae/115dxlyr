package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"time"
)

type CashLimitRule struct {
	Commodity, Maximum     uint32
	Period                 int32
	AccountWide, Supported bool
}

func ImportCashLimitRules(a *pvf.Archive) (map[uint32]CashLimitRule, error) {
	if a == nil {
		return nil, fmt.Errorf("cash shop restriction source absent")
	}
	c, e := a.Tokens("etc/(r)cerashop.etc")
	if e != nil {
		return nil, e
	}
	rows := section(c, "[buy restrict item]")
	if len(rows) == 0 || len(rows)%5 != 0 {
		return nil, fmt.Errorf("invalid cash shop restriction rows")
	}
	out := map[uint32]CashLimitRule{}
	for i := 0; i < len(rows); i += 5 {
		v := rows[i : i+5]
		for _, t := range v {
			if t.Type != 0 {
				return nil, fmt.Errorf("invalid cash shop restriction")
			}
		}
		if v[1].Value <= 0 || v[3].Value <= 0 || v[4].Value < 0 || v[4].Value > 1 {
			return nil, fmt.Errorf("invalid cash shop restriction")
		}
		id := uint32(v[1].Value)
		if _, ok := out[id]; ok {
			return nil, fmt.Errorf("ambiguous cash shop restriction")
		}
		period := v[2].Value
		out[id] = CashLimitRule{id, uint32(v[3].Value), period, v[4].Value == 1, period == 0 || period == 1 || period == 101 || period == 102}
	}
	return out, nil
}
func (r CashLimitRule) Window(now time.Time) (string, error) {
	day := now.In(time.FixedZone("CN", 8*3600)).Add(-6 * time.Hour)
	switch r.Period {
	case 0:
		return "once", nil
	case 1:
		return "daily:" + day.Format("2006-01-02"), nil
	case 101:
		return "weekly:" + day.AddDate(0, 0, -(int(day.Weekday())+6)%7).Format("2006-01-02"), nil
	case 102:
		return "monthly:" + day.Format("2006-01"), nil
	default:
		return "", fmt.Errorf("unverified purchase limit period %d", r.Period)
	}
}
