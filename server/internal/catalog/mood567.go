package catalog

import (
	"dnflocal/internal/pvf"
	"fmt"
	"time"
)

type MoodRules567 struct {
	Source string
	IDs    map[uint16]bool
}

func ImportMood567(a *pvf.Archive) (MoodRules567, error) {
	r := MoodRules567{IDs: map[uint16]bool{}}
	if a == nil {
		return r, fmt.Errorf("missing mood source")
	}
	r.Source = a.Snapshot().Checksum
	s, e := ResolveScript(a, "etc/emotionexpressiondata.etc")
	if e != nil {
		return r, e
	}
	in := false
	var row []pvf.Token
	for _, c := range s.Cells {
		if c.Type == 3 && c.Text == "[EMOTION INFO]" {
			in = true
			continue
		}
		if !in {
			continue
		}
		if c.Type == 3 {
			if len(row) != 0 {
				return r, fmt.Errorf("truncated mood row")
			}
			in = false
			continue
		}
		if c.Type == 6 && c.Text == "$END" {
			if len(row) < 3 || row[0].Type != 0 || row[0].Value < 0 || row[0].Value > 65535 {
				return r, fmt.Errorf("invalid mood row")
			}
			id := uint16(row[0].Value)
			if r.IDs[id] {
				return r, fmt.Errorf("duplicate mood")
			}
			r.IDs[id] = true
			row = nil
		} else {
			row = append(row, c)
		}
	}
	if len(row) != 0 || !r.IDs[0] || len(r.IDs) < 2 {
		return r, fmt.Errorf("invalid mood catalog")
	}
	return r, nil
}
func (t *UpgradeTicketCatalog) CheckMoodTicket567(item uint32, r MoodRules567, level int, job string, quantity uint32, state []byte, now time.Time) (uint16, error) {
	if t == nil {
		return 0, fmt.Errorf("missing mood item source")
	}
	s, e := t.StackableScript(item)
	if e != nil {
		return 0, e
	}
	kind := section(s.Cells, "[stackable type]")
	act := section(s.Cells, "[action type]")
	if len(kind) < 2 || kind[0].Text != "[waste]" || len(act) != 2 || act[0].Text != "[use emotion expression]" || act[1].Type != 0 || act[1].Value <= 0 || act[1].Value > 65535 || !r.IDs[uint16(act[1].Value)] {
		return 0, fmt.Errorf("not a current mood unlock")
	}
	for _, c := range section(s.Cells, "[action target]") {
		if c.Text != "[account]" {
			return 0, fmt.Errorf("mood ownership scope")
		}
	}
	expiry := section(s.Cells, "[action expiration info]")
	if len(expiry) != 0 && !(len(expiry) == 1 && expiry[0].Text == "[unlimit]") {
		if !t.Source.PermanentItems || len(expiry) != 2 || expiry[0].Text != "[period]" && expiry[0].Text != "[date]" {
			return 0, fmt.Errorf("unsupported timed mood")
		}
		if expiry[0].Text == "[period]" && (expiry[1].Type != 0 || expiry[1].Value <= 0) {
			return 0, fmt.Errorf("invalid mood period")
		}
		if expiry[0].Text == "[date]" {
			if _, e := time.Parse("2006-01-02 15:04:05", expiry[1].Text); e != nil {
				return 0, e
			}
		}
	}
	for _, k := range []string{"[package data]", "[hp recovery]", "[mp recovery]", "[active status recovery]", "[sanity recovery]"} {
		if len(section(s.Cells, k)) != 0 {
			return 0, fmt.Errorf("compound mood item")
		}
	}
	copyScript := s
	copyScript.Cells = nil
	skip := false
	for _, c := range s.Cells {
		if c.Type == 3 {
			skip = c.Text == "[action target]" || c.Text == "[action expiration info]"
			if c.Text == "[/action target]" || c.Text == "[/action expiration info]" {
				skip = false
				continue
			}
		}
		if !skip {
			copyScript.Cells = append(copyScript.Cells, c)
		}
	}
	if e = t.CheckStackableEligibility(copyScript, level, job, quantity, state, now); e != nil {
		return 0, e
	}
	return uint16(act[1].Value), nil
}
