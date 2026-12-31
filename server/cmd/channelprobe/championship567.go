package main

import (
	"math/rand/v2"
	"time"
)

// These phases describe the server clock, not the client's packet values.
type championshipPhase567 uint8

const (
	championshipClosed567 championshipPhase567 = iota
	championshipWait567
	championshipVote567
	championshipLock567
	championshipFight567
	championshipResults567
)

type championshipMatch567 struct {
	Left, Right, Winner byte // IDs from [npc name], 1..16. Zero means undecided.
	Start, End          time.Time
}

type championshipBoard567 struct {
	Active         bool
	Session, Round int // zero-based, sessions 0..2 and rounds 0..3
	Phase          championshipPhase567
	Next           time.Time
	Remain         uint32
	Rounds         [4][]championshipMatch567
}

// The script lists participants but supplies no daily draw. A local PCG per
// China date and session keeps the draw independent of role, reconnects and
// process lifetime. Settle local event tickets only after the round ends.
// The complete draw includes future winners. Send championshipAt567 instead.
func championshipDraw567(day time.Time, session int) (rounds [4][]championshipMatch567) {
	if session < 0 || session > 2 {
		return rounds
	}
	y, m, d := day.In(cnTime567).Date()
	start := time.Date(y, m, d, 12+4*session, 0, 0, 0, cnTime567)
	rng := rand.New(rand.NewPCG(uint64(y*10000+int(m)*100+d), 2877*10+uint64(session)))
	var players [16]byte
	for i := range players {
		players[i] = byte(i + 1)
	}
	rng.Shuffle(len(players), func(i, j int) {
		players[i], players[j] = players[j], players[i]
	})
	for r := range rounds {
		end := start.Add(time.Hour)
		rounds[r] = make([]championshipMatch567, 8>>r)
		for i := range rounds[r] {
			winner := players[2*i+rng.IntN(2)]
			rounds[r][i] = championshipMatch567{
				Left: players[2*i], Right: players[2*i+1], Winner: winner,
				Start: start, End: end,
			}
			players[i] = winner
		}
		start = end
	}
	return rounds
}

// [match data load hour] is 08:00. Show the previous evening's results
// until the new draw, except on opening day when no previous results exist.
// event_ac_n15 settles each round on the hour. At 16:00 and 20:00 the next
// session immediately replaces the preceding final.
func championshipAt567(now time.Time) championshipBoard567 {
	now = now.In(cnTime567)
	open := time.Date(2026, 12, 10, 6, 0, 0, 0, cnTime567)
	closeAt := time.Date(2027, 1, 7, 6, 0, 0, 0, cnTime567)
	if now.Before(open) || !now.Before(closeAt) {
		return championshipBoard567{}
	}

	b := championshipBoard567{Active: true}
	day := now
	draw := time.Date(now.Year(), now.Month(), now.Day(), 8, 0, 0, 0, cnTime567)
	switch {
	case now.Before(draw):
		b.Next = draw
		if draw.AddDate(0, 0, -1).Before(open) {
			b.Phase = championshipWait567
		} else {
			day = now.AddDate(0, 0, -1)
			b.Session, b.Round, b.Phase = 2, 3, championshipResults567
		}
	case now.Hour() < 12:
		b.Phase, b.Next = championshipWait567, draw.Add(4*time.Hour)
	default:
		b.Session, b.Round = (now.Hour()-12)/4, (now.Hour()-12)%4
		start := time.Date(now.Year(), now.Month(), now.Day(), now.Hour(), 0, 0, 0, cnTime567)
		switch {
		case now.Minute() < 45:
			b.Phase, b.Next = championshipVote567, start.Add(45*time.Minute)
		case now.Minute() < 55:
			b.Phase, b.Next = championshipLock567, start.Add(55*time.Minute)
		default:
			b.Phase, b.Next = championshipFight567, start.Add(time.Hour)
		}
	}
	if b.Next.After(closeAt) {
		b.Next = closeAt
	}
	b.Remain = uint32((b.Next.Sub(now) + time.Second - 1) / time.Second)
	if now.Before(draw) && b.Phase == championshipWait567 {
		return b
	}
	b.Rounds = championshipDraw567(day, b.Session)
	for r, matches := range b.Rounds {
		for i := range matches {
			m := &matches[i]
			if now.Before(m.End) {
				m.Winner = 0
			}
			if r > 0 && now.Before(m.Start) {
				m.Left, m.Right = 0, 0
			}
		}
	}
	return b
}
