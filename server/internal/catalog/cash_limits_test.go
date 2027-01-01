package catalog

import (
	"testing"
	"time"
)

func TestCashLimitWindow(t *testing.T) {
	now := time.Date(2026, 12, 28, 5, 59, 0, 0, time.FixedZone("CN", 8*3600))
	for code, want := range map[int32]string{0: "once", 1: "daily:2026-12-27", 101: "weekly:2026-12-21", 102: "monthly:2026-12"} {
		r := CashLimitRule{Period: code}
		v, e := r.Window(now)
		if e != nil || v != want {
			t.Fatal(code, v, e)
		}
	}
	r := CashLimitRule{Period: 101}
	v, e := r.Window(now.Add(time.Minute))
	if e != nil || v != "weekly:2026-12-28" {
		t.Fatal(v, e)
	}
	if _, e = (CashLimitRule{Period: 30}).Window(now); e == nil {
		t.Fatal("unknown rolling limit guessed")
	}
}
