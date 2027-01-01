package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"strings"
	"time"
)

// The actual current CN string table confirms the limit for exactly two
// tickets. The eight placeholder translations cannot establish a cap.
func (t *UpgradeTicketCatalog) CheckAvatarPresetTicket567(id uint32, level int, job string, qty uint32, state []byte, now time.Time) (byte, time.Duration, error) {
	max := map[uint32]byte{490704493: 10, 490716173: 6}[id]
	if t == nil || max == 0 || !strings.EqualFold(t.Source.Checksum, "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7") {
		return 0, 0, fmt.Errorf("unverified preset limit source")
	}
	s, e := t.StackableScript(id)
	if e != nil {
		return 0, 0, e
	}
	kind, action, packet, cool := section(s.Cells, "[stackable type]"), section(s.Cells, "[action type]"), section(s.Cells, "[use action packet]"), section(s.Cells, "[cool time]")
	if len(kind) != 2 || kind[0].Text != "[etc]" || len(action) != 1 || action[0].Text != "[add avatar preset]" || len(packet) != 1 || packet[0].Type != 0 || packet[0].Value != 0 || len(cool) != 1 || cool[0].Type != 0 || cool[0].Value != 5000 {
		return 0, 0, fmt.Errorf("unverified preset item rule")
	}
	explain := section(s.Cells, "[explain]")
	if len(explain) != 1 || explain[0].Reference != fmt.Sprintf("<13::chn_explain_%d>", id) {
		return 0, 0, fmt.Errorf("unverified localized explanation")
	}
	copied := s
	copied.Cells = nil
	skip := false
	for _, c := range s.Cells {
		if c.Type == 3 {
			skip = c.Text == "[use action packet]"
		}
		if !skip {
			copied.Cells = append(copied.Cells, c)
		}
	}
	if t.Source.PermanentItems {
		copied.Cells = pvf.PermanentItemTokens(copied.Cells)
	}
	if e = t.CheckStackableEligibility(copied, level, job, qty, state, now); e != nil {
		return 0, 0, e
	}
	return max, 5 * time.Second, nil
}
