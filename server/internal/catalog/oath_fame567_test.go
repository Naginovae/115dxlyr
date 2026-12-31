package catalog

import (
	"os"
	"testing"

	"dnflocal/internal/pvf"
)

func TestOathFame567ScriptBands(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE for the CN oath and fame tables")
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r, err := LoadOathFame567(a)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.items) != 239 || len(r.big) != 21 || len(r.remaining) != 140 {
		t.Fatalf("unexpected 567 tables %d/%d/%d", len(r.items), len(r.big), len(r.remaining))
	}
	for _, tc := range []struct{ score, want uint32 }{
		{0, 0}, {24, 0}, {25, 50}, {1199, 2330}, {1200, 2500 + 2530},
		{1935, 11500 + 3745}, {2385, 16000 + 4490}, {2425, 16000 + 4560},
		{2549, 16700 + 4700}, {2550, 18000 + 4850}, {2590, 18000 + 4910},
	} {
		if got := r.Bonus(tc.score); got != tc.want {
			t.Fatalf("score %d: %d, want %d", tc.score, got, tc.want)
		}
	}
	for _, tc := range []struct {
		id    uint32
		level byte
		set   int32
		pts   uint32
	}{
		{100610079, 0, 16203, 655}, {100401606, 0, 16203, 165}, {100401606, 3, 16203, 195},
		{100401607, 0, 16203, 205}, {100401607, 1, 0, 0}, {100610096, 0, -1, 655},
	} {
		if set, p := r.Points(tc.id, tc.level); set != tc.set || p != tc.pts {
			t.Fatalf("points %+v: got %d/%d", tc, set, p)
		}
	}
	pts, err := a.Tokens("etc/115lvability2/oathpointinfo.cos")
	if err != nil {
		t.Fatal(err)
	}
	fame, err := a.Tokens("etc/famevalueinfo.etc")
	if err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"[big node by oath point]", "[remaining oath point]", "[basic oath point]"} {
		bad := append([]pvf.Token(nil), fame...)
		for i, c := range bad {
			if c.Text == tag {
				bad[i+2].Value = -1
				break
			}
		}
		if _, err := parseOathFame567(pts, bad); err == nil {
			t.Fatal("allowed broken", tag)
		}
	}
}
