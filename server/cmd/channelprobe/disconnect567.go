package main

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"time"
)

// Owned by the connection loop. Keep only timestamps and packet numbers.
// No extra reads, timers, deadlines or per-packet log writes.
type connection567 struct {
	firstRoster, lastProbe          time.Time
	rosters, towns, probes, replies int
	maxGap, maxHandler              time.Duration
}

type disconnect567 struct {
	whole                   connection567
	legacy                  bool
	lastAction              packetTime567
	maxProbeGap, maxReply   time.Duration
	lobby, placement, ended time.Time
	signal, rx, tx          packetTime567
	nonHeartbeat            packetTime567
	heartbeat1270           packetTime567
	heartbeat1716           packetTime567
	echo1716                packetTime567
	exitCommand             uint16
	channelChange           bool
	transport               string
}

type packetTime567 struct {
	at    time.Time
	kind  byte
	id    uint16
	count int
}

func (p *packetTime567) record(kind byte, id uint16, now time.Time) {
	p.kind, p.id, p.at = kind, id, now
	p.count++
}

func (p packetTime567) details(end time.Time) any {
	if p.at.IsZero() {
		return nil
	}
	return map[string]any{"at": p.at.UTC(), "ago_ms": end.Sub(p.at).Milliseconds(),
		"type": p.kind, "command": p.id, "count": p.count}
}

// Area 255 is an instance transition. N23 only proves that the server sent
// a landing. Record the first subsequent town request separately.
func (d *disconnect567) written(kind byte, id uint16, selected bool, body []byte, err error, now time.Time) {
	if err != nil {
		d.end("write", err, now)
		return
	}
	// The client can time out while waiting on the roster, before the first
	// town placement. A repeated character-list refresh must not reset it.
	if !selected && kind == 0 && id == 2 && len(body) >= 15 && body[0] == 2 && d.lobby.IsZero() {
		if d.whole.firstRoster.IsZero() {
			d.whole.firstRoster = now
		}
		d.whole.rosters++
		*d = disconnect567{legacy: d.legacy, whole: d.whole, lobby: now}
	}
	if (d.placement.IsZero() || d.exitCommand == 7) && selected && kind == 0 && id == 23 &&
		len(body) >= 16 && binary.LittleEndian.Uint32(body[6:]) != 255 {
		d.whole.towns++
		*d = disconnect567{legacy: d.legacy, whole: d.whole, placement: now}
	}
	if !d.placement.IsZero() || !d.lobby.IsZero() {
		// Optional sends may recover from an earlier write failure.
		d.transport, d.ended = "", time.Time{}
		d.tx.record(kind, id, now)
		if kind == 1 && id == 1716 {
			if d.heartbeat1716.at.After(d.echo1716.at) {
				d.maxReply = max(d.maxReply, now.Sub(d.heartbeat1716.at))
			}
			if d.whole.probes > d.whole.replies && !d.whole.lastProbe.IsZero() {
				d.whole.maxHandler = max(d.whole.maxHandler, now.Sub(d.whole.lastProbe))
			}
			d.whole.replies++
			d.echo1716.record(kind, id, now)
		}
	}
}

func (d *disconnect567) received(kind byte, id uint16, now time.Time) {
	if d.placement.IsZero() && d.lobby.IsZero() {
		return
	}
	d.transport, d.ended = "", time.Time{}
	d.rx.record(kind, id, now)
	switch {
	case kind == 1 && id == 1270:
		d.heartbeat1270.record(kind, id, now)
	case kind == 1 && id == 1716:
		if !d.heartbeat1716.at.IsZero() {
			d.maxProbeGap = max(d.maxProbeGap, now.Sub(d.heartbeat1716.at))
		}
		if !d.whole.lastProbe.IsZero() {
			d.whole.maxGap = max(d.whole.maxGap, now.Sub(d.whole.lastProbe))
		}
		d.whole.lastProbe = now
		d.whole.probes++
		d.heartbeat1716.record(kind, id, now)
	default:
		d.nonHeartbeat.record(kind, id, now)
		// The client saves preferences in a burst before C3. Keep the
		// previous request as well, without treating it as proof of input.
		if kind == 1 {
			switch id {
			case 3, 7, 194, 250, 279, 585, 744, 1134, 1280, 1419, 1566:
			default:
				d.lastAction.record(kind, id, now)
			}
		}
	}
	if !d.placement.IsZero() && d.signal.at.IsZero() && d.exitCommand == 0 && kind == 1 && (id == 35 || id == 36 || id == 2420 || id == 2423) {
		d.signal.record(kind, id, now)
	}
}

// Only call for terminal errors. Socket deadlines that trigger the normal
// simulation timers are not disconnects. Never log the raw network error.
func (d *disconnect567) end(op string, err error, now time.Time) {
	d.ended = now
	var ne net.Error
	switch {
	case op == "read" && errors.Is(err, io.EOF):
		d.transport = "eof"
	case op == "read" && errors.Is(err, io.ErrUnexpectedEOF):
		d.transport = "unexpected_eof"
	case errors.As(err, &ne) && ne.Timeout():
		d.transport = op + "_timeout"
	default:
		d.transport = op + "_error"
	}
}

func (d *disconnect567) summary(now time.Time) map[string]any {
	if !d.ended.IsZero() {
		now = d.ended
	}
	reason := d.transport
	switch {
	case d.exitCommand == 3 && d.channelChange:
		reason = "client_channel_change"
	case d.exitCommand == 3:
		reason = "client_exit"
	case d.exitCommand == 7:
		reason = "client_return_to_selection"
	case reason == "":
		reason = "server_return"
	}
	phase, start := "town", d.placement
	if !d.lobby.IsZero() {
		phase, start = "character_list", d.lobby
	}
	v := map[string]any{
		"reason": reason, "transport_end": d.transport, "exit_command": d.exitCommand,
		"phase": phase, "first_town_signal": d.signal.details(now),
		"observed_until": now.UTC(), "duration_ms": now.Sub(start).Milliseconds(),
		"last_rx": d.rx.details(now), "last_tx": d.tx.details(now),
		"last_non_heartbeat_rx": d.nonHeartbeat.details(now),
		"last_non_settings_rx":  d.lastAction.details(now),
		"max_c1716_gap_ms":      d.maxProbeGap.Milliseconds(),
		"max_s1716_handler_us":  d.maxReply.Microseconds(),
		"c1270":                 d.heartbeat1270.details(now),
		"c1716":                 d.heartbeat1716.details(now),
		"s1716":                 d.echo1716.details(now),
	}
	if !d.whole.firstRoster.IsZero() {
		v["first_roster_at"] = d.whole.firstRoster.UTC()
		v["since_first_roster_ms"] = now.Sub(d.whole.firstRoster).Milliseconds()
	}
	v["connection"] = map[string]any{
		"roster_visits": d.whole.rosters, "town_visits": d.whole.towns,
		"c1716": d.whole.probes, "s1716": d.whole.replies,
		"max_c1716_gap_ms":     d.whole.maxGap.Milliseconds(),
		"max_s1716_handler_us": d.whole.maxHandler.Microseconds(),
	}
	if phase == "town" {
		v["town_placement_at"] = start.UTC()
	} else {
		v["roster_at"] = start.UTC()
	}
	return v
}

// Runs after the socket closes. A menu acknowledgement may end a character
// session without ending the TCP connection.
func (d *disconnect567) report(channelType uint32, log func(map[string]any)) {
	if d.placement.IsZero() && d.lobby.IsZero() {
		return
	}
	v := d.summary(time.Now())
	v["kind"], v["channel_type"] = "game_disconnect_567", channelType
	if d.legacy {
		v["kind"] = "game_disconnect_565"
	}
	log(v)
}
