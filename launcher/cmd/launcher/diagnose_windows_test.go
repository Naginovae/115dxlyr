package main

import (
	"strings"
	"testing"
)

func TestLastExitReport(t *testing.T) {
	cfg, err := portableProfileAt(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	const input = `{"event":"client_started","ts":"2026-12-29T16:34:32Z","account":"private-name","cwd":"sensitive","render_mode":"d3d11"}
{"event":"client_exited","ts":"2026-12-29T16:34:33Z","elapsed_ms":128,"exit_code":3221225477}
{"event":"launcher_start"}
broken`
	a, b := lastSession(strings.NewReader(input))
	text := diagnosticText(*cfg, a, b, "")
	if !strings.Contains(text, "0xC0000005") || !strings.Contains(text, "128 毫秒") || strings.Contains(text, "private-name") || strings.Contains(text, "sensitive") {
		t.Fatal(text)
	}
	_, stop := lastSession(strings.NewReader(input + "\n{\"event\":\"client_started\"}"))
	if stop.Exit != 0 {
		t.Fatal("stale crash attached to new session")
	}
}
