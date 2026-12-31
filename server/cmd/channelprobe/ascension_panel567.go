package main

import (
	"context"
	"encoding/binary"
	"errors"
	"time"
)

// sendMissionRewardRequest writes event 2799, accumulated mission group 3,
// mission 0. The 12-byte payload is 16 bytes on both 8- and 16-byte framing.
// No other mission exists in this edition's [accum mission] list.
func (s *activitySession) isAscensionClaim567(body []byte) bool {
	return s.v567 && s.role > 0 && len(body) == 16 &&
		binary.LittleEndian.Uint32(body) == 2799 &&
		binary.LittleEndian.Uint32(body[4:]) == 3 &&
		binary.LittleEndian.Uint32(body[8:]) == 0 &&
		binary.LittleEndian.Uint32(body[12:]) == 0
}

// CN 56.7.15 N3036. The ten [entry list] rows open by event day, independent
// of the single "Clear Quest" reward. The client compares each row's day to
// the first trailing word and formats dates relative to the second word.
func (s *activitySession) syncAscension567(source string, now time.Time) error {
	start := time.Date(2026, 12, 24, 6, 0, 0, 0, cnTime567)
	if !s.v567 || s.role <= 0 || now.Before(start) || !now.Before(start.AddDate(0, 0, 14)) {
		return nil
	}
	if s.store == nil || s.send == nil {
		return errors.New("missing ascension panel session")
	}
	complete, mailed, err := s.store.Ascension567Progress(context.Background(), s.role, source)
	if err != nil {
		return err
	}
	body := make([]byte, 92)
	// Accumulated mission 0 starts at byte 28. Keep unused rows and the
	// remaining fields at their zero-initialized client defaults.
	if complete {
		binary.LittleEndian.PutUint32(body[30:], 1)
		if mailed {
			body[29] = 1 // isMissionRewarded
		} else {
			body[28] = 1 // isMissionRewardable, e.g. mail delivery failed
		}
	}
	binary.LittleEndian.PutUint32(body[84:], uint32(now.Sub(start)/(24*time.Hour))+1)
	binary.LittleEndian.PutUint32(body[88:], uint32(start.Unix()))
	return s.send(0, 3036, body)
}
