package main

import (
	"context"
	"database/sql"
	"encoding/binary"
	"errors"
	"fmt"
	"math/bits"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"dnflocal/internal/characters"
)

type localAttendancePlan = characters.LocalAttendancePlan

func loadLocalAttendance(scriptCache string) (*localAttendancePlan, error) {
	open := func(path string) (*sql.DB, error) {
		p, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		source := url.URL{Scheme: "file", Path: "/" + strings.TrimPrefix(filepath.ToSlash(p), "/"), RawQuery: "mode=ro&immutable=1"}
		return sql.Open("sqlite", source.String())
	}
	db, err := open(scriptCache)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var raw []byte
	if err = db.QueryRow("SELECT payload FROM artifacts WHERE name='cn115-catalog-v2:activity-events-v2'").Scan(&raw); err != nil {
		return nil, err
	}
	items, err := open(filepath.Join(filepath.Dir(scriptCache), "items.db"))
	if err != nil {
		return nil, err
	}
	defer items.Close()
	plan, err := characters.DecodeLocalAttendance(raw, items)
	if err != nil {
		return nil, err
	}
	err = db.QueryRow("SELECT payload FROM artifacts WHERE name='cn115-catalog-v2:spec-events-v3'").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return plan, nil
	}
	if err != nil {
		return nil, err
	}
	plan.Band, err = characters.DecodeLocalBand(raw, items)
	if err != nil {
		return nil, err
	}
	return plan, nil
}

type localAttendanceSession struct {
	plan     *localAttendancePlan
	store    *characters.Store
	role     characters.Role
	observed int64
	started  int64
}

type attendanceSender func(byte, uint16, []byte) error

func (s *localAttendanceSession) update(now time.Time, req characters.LocalAttendanceAction) (characters.LocalAttendanceResult, error) {
	until := now.Unix()
	state, err := s.store.UpdateLocalAttendance(context.Background(), s.plan, s.role.ID, s.observed, until, req)
	if err == nil {
		s.observed = until
	}
	return state, err
}

func (s *localAttendanceSession) login(plan *localAttendancePlan, store *characters.Store, role characters.Role, now time.Time, send attendanceSender) error {
	if err := s.stop(now); err != nil {
		return err
	}
	if plan == nil {
		return nil
	}
	if err := store.OpenLocalAttendance(context.Background()); err != nil {
		return err
	}
	*s = localAttendanceSession{plan: plan, store: store, role: role, observed: now.Unix(), started: now.UnixNano()}
	state, err := s.update(now, characters.LocalAttendanceAction{Login: true})
	if err != nil {
		*s = localAttendanceSession{}
		return err
	}
	for _, id := range []uint32{313, 331, 387} {
		if err := sendAttendanceState(id, state, send); err != nil {
			return err
		}
	}
	if plan.Band != nil && state.Band.Edition != "" {
		return sendBandProgress(state.Band, false, send)
	}
	return nil
}

func (s *localAttendanceSession) tick(now time.Time, send attendanceSender) error {
	if s.plan == nil || now.Unix()-s.observed < 30 {
		return nil
	}
	state, err := s.update(now, characters.LocalAttendanceAction{})
	if err != nil || send == nil {
		return err
	}
	return sendAttendanceState(313, state, send)
}

func (s *localAttendanceSession) stop(now time.Time) error {
	if s.plan == nil {
		return nil
	}
	defer func() { *s = localAttendanceSession{} }()
	if now.Unix() <= s.observed {
		return nil
	}
	_, err := s.update(now, characters.LocalAttendanceAction{})
	return err
}

// Call after a committed recommended ordinary dungeon clear only.
func (s *localAttendanceSession) clear(runKey string, now time.Time, send attendanceSender) error {
	if s.plan == nil || runKey == "" {
		return nil
	}
	state, err := s.update(now, characters.LocalAttendanceAction{ClearRun: runKey})
	if err != nil {
		return err
	}
	return sendAttendanceState(387, state, send)
}

func sendAttendanceState(id uint32, r characters.LocalAttendanceResult, send attendanceSender) error {
	put := binary.LittleEndian.PutUint32
	switch id {
	case 331:
		b := make([]byte, 40)
		if r.Popup {
			b[0] = 1
		}
		put(b[1:], r.Daily.Days)
		for i := uint32(0); i < r.Daily.Days; i++ {
			b[5+i] = 1 + byte((r.Daily.Claimed>>i)&1)
		}
		return send(0, 1379, b)
	case 313:
		h := r.Honey
		// N1294 has two group masks followed by popcounts and the
		// display clock. A claimed tier need not be the first one.
		b := make([]byte, 64)
		put(b, h.Today)
		put(b[5:], h.DailyMask)
		put(b[9:], h.Period)
		put(b[14:], h.PeriodMask)
		b[18] = 1
		put(b[20:], h.Period)
		put(b[35:], uint32(bits.OnesCount32(h.DailyMask)))
		put(b[39:], uint32(bits.OnesCount32(h.PeriodMask)))
		put(b[52:], h.Today)
		if r.Weekend {
			b[56] = 1
		}
		return send(0, 1294, b)
	case 387:
		if !r.WeeklyEnabled {
			return nil
		}
		w := r.Weekly
		b := make([]byte, 32)
		put(b, w.Reached)
		b[4] = w.Week
		put(b[5:], w.Seconds)
		put(b[9:], w.Signed)
		put(b[13:], w.Claimed)
		return send(0, 1753, b)
	case 388:
		return sendBandProgress(r.Band, true, send)
	case 2833:
		return sendBandBoard(r.Band, send)
	}
	return nil
}

func attendanceReply(op uint16, req characters.LocalAttendanceAction, code uint16) []byte {
	put := binary.LittleEndian.PutUint32
	if code != 0 {
		n := 8
		if op == 681 {
			n = 48
		}
		b := make([]byte, n)
		binary.LittleEndian.PutUint16(b[1:], code)
		put(b[3:], req.Event)
		return b
	}
	b := make([]byte, 48)
	b[0] = 1
	put(b[1:], req.Event)
	if req.Event == 331 {
		put(b[5:], req.Group)
	}
	if req.Event == 313 && req.Group != 0 || req.Event == 387 && req.Group == 2 {
		put(b[5:], req.Group)
		put(b[9:], req.Index)
	}
	if req.Event == 388 {
		put(b[5:], req.Group)
		put(b[13:], req.Group)
	}
	if req.Event == 2833 {
		put(b[5:], req.Group)
		if req.Group == 0 {
			put(b[9:], req.Index)
			put(b[13:], req.Confirm)
		}
	}
	return b
}

// C681 is shared with destiny and other live events. Leave unrelated IDs
// untouched, including requests for another activity on the same connection.
func (s *localAttendanceSession) handle(op uint16, body []byte, now time.Time, send attendanceSender, sequence ...uint16) (bool, error) {
	if s.plan == nil || (op != 680 && op != 681) || len(body) < 4 {
		return false, nil
	}
	read := binary.LittleEndian.Uint32
	req := characters.LocalAttendanceAction{Event: read(body)}
	band := s.plan.Band != nil && (req.Event == 388 || req.Event == 2833)
	if req.Event != 313 && req.Event != 331 && req.Event != 387 && !band {
		return false, nil
	}
	align := 8
	if op == 681 {
		align = 16
	}
	if len(body) < 8 || len(body) > 64 || len(body)%align != 0 || (op == 681 && req.Event != 313 && req.Event != 2833) || (op == 680 && req.Event == 2833) {
		return true, send(1, op, attendanceReply(op, req, 8))
	}
	req.Group = read(body[4:])
	if len(body) >= 16 {
		req.Index = read(body[8:])
		req.Confirm = read(body[12:])
	}
	if req.Event == 2833 && len(sequence) > 0 {
		req.ExchangeKey = fmt.Sprintf("frame:%d:%d", s.started, sequence[0])
	}
	// In a short C680 HoneyTime request an omitted tier is slot zero.
	if len(body) < 16 && req.Event == 387 && req.Group == 2 {
		return true, send(1, op, attendanceReply(op, req, 8))
	}
	state, err := s.update(now, req)
	code := uint16(8)
	if errors.Is(err, characters.ErrCNMailCapacity) {
		code = 118
	} else if err != nil {
		return true, errors.Join(err, send(1, op, attendanceReply(op, req, code)))
	} else {
		if err = sendAttendanceState(req.Event, state, send); err != nil {
			return true, err
		}
		if state.Accepted {
			code = 0
		}
	}
	if err = send(1, op, attendanceReply(op, req, code)); err != nil {
		return true, err
	}
	if code == 0 && req.Event == 388 {
		return true, sendBandBoard(state.Band, send)
	}
	// The connection loop sends a de-duplicated N99 after every handled request.
	if state.Mailed && code == 0 && req.Event == 313 && req.Group == 1 && s.plan.Band != nil {
		return true, sendBandProgress(state.Band, false, send)
	}
	return true, nil
}
