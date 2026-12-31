package main

import (
	"dnflocal/internal/gamewire"
	"errors"
	"time"
)

var (
	errTownMedicine     = errors.New("town medicine requires an ordinary town")
	errSpeedActive      = errors.New("town speed is already active")
	errRepeatedMedicine = errors.New("duplicate medicine use")
)

// One actor on one channel. Character selection and channel switches reset it.
// 'published' tracks the last movement scalar we actually sent, so the
// original is restored on a dungeon transition as well as on expiry.
type medicineSession struct {
	lastRole     int64
	lastSeq      uint16
	speedRole    int64
	speedPercent uint32
	until        time.Time
	published    bool
}

func (m *medicineSession) active(role int64, now time.Time) bool {
	return m.speedRole == role && now.Before(m.until)
}

func (m *medicineSession) detail(body []byte, role int64, town bool, now time.Time) []byte {
	if m.speedRole != role || !gamewire.IsEntry565ActorDetail(body) {
		return body
	}
	if town && m.active(role, now) {
		out, ok := gamewire.WithTownSpeed565(body, uint16(role), m.speedPercent)
		if ok {
			m.published = true
			return out
		}
	}
	m.published = false
	return body
}

func (m *medicineSession) reconcile(role int64, town bool, now time.Time, refresh func() bool) bool {
	if m.speedRole == 0 {
		return true
	}
	if m.speedRole != role {
		*m = medicineSession{}
		return true
	}
	if m.published != (town && m.active(role, now)) {
		if !refresh() {
			return false
		}
	}
	if !now.Before(m.until) {
		m.speedRole, m.speedPercent, m.until = 0, 0, time.Time{}
		m.published = false
	}
	return true
}
