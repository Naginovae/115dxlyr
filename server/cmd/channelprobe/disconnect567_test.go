package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDisconnect567RosterLatency(t *testing.T) {
	var d disconnect567
	at := time.Unix(12345, 0)
	list := make([]byte, 25)
	list[0] = 2
	d.written(0, 2, false, list, nil, at)
	for i := 1; i <= 90; i++ {
		now := at.Add(time.Duration(i) * 10 * time.Second)
		d.received(1, 1716, now)
		d.written(1, 1716, false, nil, nil, now)
	}
	d.written(0, 2, false, list, nil, at.Add(15*time.Minute))
	d.end("read", io.EOF, at.Add(901*time.Second))
	var v map[string]any
	d.report(22, func(m map[string]any) { v = m })
	if v["phase"] != "character_list" || v["roster_at"] != at.UTC() || v["town_placement_at"] != nil ||
		v["duration_ms"] != int64(901000) || d.echo1716.count != 90 || d.heartbeat1716.count != 90 {
		t.Fatalf("incomplete roster diagnostics: %+v", v)
	}
	d.written(0, 23, true, make([]byte, 16), nil, at.Add(902*time.Second))
	if !d.lobby.IsZero() || d.placement.IsZero() || d.echo1716.count != 0 || d.heartbeat1716.count != 0 {
		t.Fatal("roster activity leaked into town")
	}
}

func TestDisconnectCN56ActivityBeforeExit(t *testing.T) {
	for _, legacy := range []bool{true, false} {
		d := disconnect567{legacy: legacy}
		start := time.Unix(12345, 0)
		d.written(0, 2, false, append([]byte{2}, make([]byte, 24)...), nil, start)
		d.written(0, 23, true, make([]byte, 16), nil, start.Add(8*time.Second))
		d.received(1, 680, start.Add(589*time.Second))
		for _, sec := range []int{590, 600, 610, 620} {
			at := start.Add(time.Duration(sec) * time.Second)
			d.received(1, 1270, at)
			d.received(1, 1716, at)
			d.written(1, 1716, true, nil, nil, at.Add(3*time.Millisecond))
		}
		end := start.Add(632 * time.Second)
		for _, id := range []uint16{1566, 744, 1419, 194, 1280, 1134, 250, 279, 585, 3} {
			d.received(1, id, end)
		}
		d.exitCommand = 3
		d.end("read", io.EOF, end)
		var v map[string]any
		d.report(22, func(report map[string]any) { v = report })
		kind := "game_disconnect_567"
		if legacy {
			kind = "game_disconnect_565"
		}
		last, ok := v["last_non_settings_rx"].(map[string]any)
		if v["kind"] != kind || v["since_first_roster_ms"] != int64(632000) ||
			v["duration_ms"] != int64(624000) || v["max_c1716_gap_ms"] != int64(10000) ||
			v["max_s1716_handler_us"] != int64(3000) || !ok || last["command"] != uint16(680) ||
			last["ago_ms"] != int64(43000) || v["reason"] != "client_exit" {
			t.Fatalf("missing connection timeline: %+v", v)
		}
	}
}

func TestDisconnect567WaitsForTown(t *testing.T) {
	var d disconnect567
	at := time.Unix(12345, 0)
	area := make([]byte, 16)
	d.received(1, 1270, at)
	d.written(0, 23, false, area, nil, at)
	d.written(0, 23, true, area[:9], nil, at)
	d.written(1, 23, true, area, nil, at)
	binary.LittleEndian.PutUint32(area[6:], 255)
	d.written(0, 23, true, area, nil, at)
	d.end("read", io.EOF, at)
	d.report(22, func(map[string]any) { t.Fatal("logged a connection without a town placement") })
	if !d.placement.IsZero() || d.rx.count != 0 || d.tx.count != 0 {
		t.Fatal("pre-town traffic counted")
	}
}

func TestDisconnect567Timestamps(t *testing.T) {
	var d disconnect567
	start := time.Unix(12345, 0)
	ms := func(n int) time.Time { return start.Add(time.Duration(n) * time.Millisecond) }
	d.written(0, 23, true, make([]byte, 16), nil, start)
	if d.summary(start)["first_town_signal"] != nil {
		t.Fatal("placement alone treated as a client response")
	}
	d.written(0, 53, true, nil, io.ErrShortWrite, ms(90))
	d.received(1, 2420, ms(100))
	if !d.ended.IsZero() || d.transport != "" {
		t.Fatal("recovered optional write failure treated as terminal")
	}
	d.written(0, 23, true, make([]byte, 16), nil, ms(110))
	d.received(1, 35, ms(120))
	d.received(1, 1270, ms(140))
	d.received(1, 1270, ms(160))
	d.received(1, 1716, ms(170))
	d.written(0, 14, true, []byte("private-data"), nil, ms(190))
	d.end("read", fmt.Errorf("private-data: %w", io.EOF), ms(210))
	var v map[string]any
	d.report(22, func(m map[string]any) { v = m })
	if v["kind"] != "game_disconnect_567" || v["reason"] != "eof" || v["duration_ms"] != int64(210) || v["channel_type"] != uint32(22) {
		t.Fatalf("unexpected report: %v", v)
	}
	check := func(name string, command uint16, count int, ago int64) {
		t.Helper()
		field, ok := v[name].(map[string]any)
		if !ok || field["command"] != command || field["count"] != count || field["ago_ms"] != ago || field["at"] != ms(210-int(ago)).UTC() {
			t.Fatalf("%s: %v", name, v[name])
		}
	}
	check("first_town_signal", 2420, 1, 110)
	check("last_rx", 1716, 5, 40)
	check("last_tx", 14, 3, 20)
	check("last_non_heartbeat_rx", 35, 2, 90)
	check("c1270", 1270, 2, 50)
	check("c1716", 1716, 1, 40)
	if b, err := json.Marshal(v); err != nil || strings.Contains(string(b), "private-data") {
		t.Fatalf("report must contain only metadata: %v", err)
	}
}

func TestDisconnect567ExitAndReadEnd(t *testing.T) {
	for _, tc := range []struct {
		exit              uint16
		channel           bool
		err               error
		reason, transport string
	}{
		{0, false, nil, "server_return", ""},
		{0, false, io.EOF, "eof", "eof"},
		{0, false, io.ErrUnexpectedEOF, "unexpected_eof", "unexpected_eof"},
		{0, false, os.ErrDeadlineExceeded, "read_timeout", "read_timeout"},
		{0, false, errors.New("socket error"), "read_error", "read_error"},
		{3, false, io.EOF, "client_exit", "eof"},
		{3, true, os.ErrDeadlineExceeded, "client_channel_change", "read_timeout"},
		{7, false, io.EOF, "client_return_to_selection", "eof"},
	} {
		at := time.Unix(12345, 0)
		d := disconnect567{placement: at, exitCommand: tc.exit, channelChange: tc.channel}
		if tc.err != nil {
			d.end("read", fmt.Errorf("wrapped: %w", tc.err), at)
		}
		v := d.summary(at)
		if v["reason"] != tc.reason || v["transport_end"] != tc.transport {
			t.Errorf("exit %+v: %v", tc, v)
		}
	}
}

func TestDisconnect567MenuAndFailedWrite(t *testing.T) {
	var d disconnect567
	at := time.Unix(12345, 0)
	d.written(0, 23, true, make([]byte, 16), nil, at)
	d.received(1, 1716, at)
	d.received(1, 7, at)
	d.exitCommand = 7
	d.written(1, 7, true, nil, nil, at)
	menu := d.summary(at)
	at = at.Add(time.Minute)
	d.written(0, 23, true, make([]byte, 16), nil, at)
	d.written(0, 108, true, nil, os.ErrDeadlineExceeded, at.Add(time.Second))
	if d.exitCommand != 0 || d.placement != at || d.rx.count != 0 || d.heartbeat1716.count != 0 ||
		d.tx.id != 23 || d.tx.count != 1 || d.transport != "write_timeout" || menu["exit_command"] != uint16(7) {
		t.Fatalf("selection or failed write contaminated packet history: %+v", d)
	}
}

func TestDisconnect567WholeConnectionAcrossReselection(t *testing.T) {
	var d disconnect567
	start := time.Unix(12345, 0)
	for i := 0; i < 9; i++ {
		at := start.Add(time.Duration(i) * 20 * time.Second)
		list := append([]byte{2}, make([]byte, 16)...)
		d.written(0, 2, false, list, nil, at)
		d.written(0, 2, false, list, nil, at)
		d.received(1, 1716, at)
		d.written(1, 1716, false, nil, nil, at.Add(7*time.Millisecond))
		at = at.Add(5 * time.Second)
		d.written(0, 23, true, make([]byte, 16), nil, at)
		d.received(1, 1716, at)
		d.written(1, 1716, true, nil, nil, at.Add(2*time.Millisecond))
		if i < 8 {
			d.exitCommand = 7
		}
	}
	v := d.summary(start.Add(180 * time.Second))
	c := v["connection"].(map[string]any)
	if v["first_roster_at"] != start.UTC() || v["since_first_roster_ms"] != int64(180000) || v["duration_ms"] != int64(15000) || d.echo1716.count != 1 || c["roster_visits"] != 9 || c["town_visits"] != 9 || c["c1716"] != 18 || c["s1716"] != 18 || c["max_c1716_gap_ms"] != int64(15000) || c["max_s1716_handler_us"] != int64(7000) {
		t.Fatalf("lost history or contaminated last town: %+v", v)
	}
}
