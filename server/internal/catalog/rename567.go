package catalog

import (
	"fmt"
	"strings"
	"time"
)

// C135 consumes one real ticket. [need material] is purchase metadata,
// not a second cost when using the ticket (old client source says so).
func (t *UpgradeTicketCatalog) CheckRenameTicket567(item uint32, level int, job string, quantity uint32, state []byte, now time.Time) error {
	if t == nil {
		return fmt.Errorf("missing rename PVF")
	}
	s, e := t.StackableScript(item)
	if e != nil {
		return e
	}
	kind := section(s.Cells, "[stackable type]")
	action := section(s.Cells, "[action type]")
	path := strings.ToLower(s.Path)
	special := path == "stackable/cash/chn_character_rename.stk"
	if len(kind) < 2 || kind[0].Type != 6 || special && kind[0].Text != "[etc]" || !special && (kind[0].Text != "[waste]" || len(action) != 1 || action[0].Type != 6 || action[0].Text != "[character name change]") {
		return fmt.Errorf("not a native rename ticket")
	}
	mats := section(s.Cells, "[need material]")
	if len(mats)%2 != 0 {
		return fmt.Errorf("invalid rename purchase metadata")
	}
	for i := 0; i < len(mats); i += 2 {
		if mats[i].Type != 0 || mats[i+1].Type != 0 || mats[i].Value <= 0 || mats[i+1].Value <= 0 || uint32(mats[i].Value) == item {
			return fmt.Errorf("invalid rename purchase materials")
		}
	}
	for _, k := range []string{"[package data]", "[hp recovery]", "[mp recovery]", "[active status recovery]", "[sanity recovery]", "[action usable dungeon]"} {
		if len(section(s.Cells, k)) != 0 {
			return fmt.Errorf("unsupported compound rename ticket")
		}
	}
	if !t.Source.PermanentItems && len(section(s.Cells, "[usable period]")) > 0 && len(state) != 212 {
		return fmt.Errorf("timed rename ticket instance state unavailable")
	}
	return t.CheckStackableEligibility(s, level, job, quantity, state, now)
}
