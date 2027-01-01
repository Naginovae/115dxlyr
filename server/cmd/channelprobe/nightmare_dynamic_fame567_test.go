package main

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNightmareDynamicFameMonthly567(t *testing.T) {
	before := time.Date(2027, 1, 1, 5, 59, 59, 0, time.FixedZone("CN", 8*3600))
	after := before.Add(time.Second)
	if nightmareFamePeriod567(before) != "2026-12" || nightmareFamePeriod567(after) != "2027-01" {
		t.Fatal("wrong CN boundary")
	}
	members := make([]nightmareFameMember567, 71)
	for i := range members {
		members[i] = nightmareFameMember567{int64(i + 1), 128354}
	}
	members[0].Fame = 164446
	members[1].Fame = 139854
	members[2].Fame = 135306
	members[3].Fame = 135306
	calls := 0
	sample := func() ([]nightmareFameMember567, error) { calls++; return members, nil }
	dir := t.TempDir()
	s := &nightmareDynamicFame567{dir: dir, sample: sample}
	snap, e := s.resolve(before)
	if e != nil || snap.Fame != 135306 || snap.CutoffRank != 3 || len(snap.Members) != 71 {
		t.Fatal(snap, e)
	}
	members[0].Fame = 79802
	members[1].Fame = 79802
	members[2].Fame = 79802
	same, e := s.resolve(before)
	if e != nil || same.Fame != 135306 || calls != 1 {
		t.Fatal("temporary clothing change shifted current month", same, e, calls)
	}
	restart := &nightmareDynamicFame567{dir: dir, sample: sample}
	same, e = restart.resolve(before)
	if e != nil || same.Fame != 135306 || calls != 1 {
		t.Fatal("restart changed threshold", same, e, calls)
	}
	next, e := restart.resolve(after)
	if e != nil || next.Fame != 128354 || calls != 2 {
		t.Fatal("next month", next, e, calls)
	}
	if _, e = os.Stat(filepath.Join(dir, "2026-11.json")); !os.IsNotExist(e) {
		t.Fatal("fabricated historical sample", e)
	}
	if _, e = newNightmareFameSnapshot567(after, []nightmareFameMember567{{1, 100000}, {1, 120000}}); e == nil {
		t.Fatal("duplicate sample accepted")
	}
	if _, e = newNightmareFameSnapshot567(after, nil); e == nil {
		t.Fatal("no sample accepted")
	}
	low, e := newNightmareFameSnapshot567(after, []nightmareFameMember567{{1, 45000}})
	if e != nil || low.Fame != 71179 {
		t.Fatal("authored floor", low, e)
	}
	corrupt := filepath.Join(dir, "2027-01.json")
	if e = os.WriteFile(corrupt, []byte(`{"fame":1}`), 0600); e != nil {
		t.Fatal(e)
	}
	bad := &nightmareDynamicFame567{dir: dir, sample: sample}
	if _, e = bad.resolve(after); e == nil {
		t.Fatal("tampered month accepted")
	}
}
func TestNightmareDynamicFameAdmission567(t *testing.T) {
	now := time.Now()
	course := &conquestCourse{rule: catalog.Conquest{Content: 32, MinimumLevel: 115, Fame: 71179, Name: "nightmare"}, nightmareDynamicFame: &nightmareDynamicFame567{dir: t.TempDir(), sample: func() ([]nightmareFameMember567, error) { return []nightmareFameMember567{{1, 135306}}, nil }}}
	r := characters.Role{ID: 1, Level: 115, Fame: 135305}
	c := conquestClient{course: course, role: &r}
	if e := c.eligible(now); e == nil {
		t.Fatal("below dynamic boundary accepted")
	}
	r.Fame = 135306
	if e := c.eligible(now); e != nil {
		t.Fatal(e)
	}
	r.Fame = 79802
	if e := c.eligible(now); e == nil {
		t.Fatal("low clothing accepted")
	}
	course.rule.Content = 31
	if e := c.eligible(now); e != nil {
		t.Fatal("weekly gate changed", e)
	}
	course.rule.Content = 32
	course.nightmareDynamicFame = nil
	if e := c.eligible(now); e != nil {
		t.Fatal("default changed", e)
	}
}
func TestNightmareDynamicFameNativePacket567(t *testing.T) {
	baseline, e := gamewire.DungeonFameRows567(map[uint32][5]uint32{100004530: {71179, 71179, 71179, 71179, 71179}, 100004531: {71179, 71179, 71179, 71179, 71179}, 100005062: {34749, 2147483647, 2147483647, 2147483647, 2147483647}})
	if e != nil {
		t.Fatal(e)
	}
	got, e := withNightmareMonthlyFame567(baseline, 135306)
	if e != nil || len(got) != 88 {
		t.Fatal(e, len(got))
	}
	for i := 4; i < 60; i += 28 {
		for j := 0; j < 5; j++ {
			if binary.LittleEndian.Uint32(got[i+4+j*4:]) != 135306 {
				t.Fatal("missing configured gate")
			}
		}
	}
	if !bytes.Equal(baseline[60:], got[60:]) || binary.LittleEndian.Uint32(baseline[8:]) != 71179 {
		t.Fatal("changed unrelated static row or base")
	}
	if _, e = withNightmareMonthlyFame567(baseline, 1); e == nil {
		t.Fatal("invalid threshold")
	}
	if _, e = withNightmareMonthlyFame567(baseline[:60], 135306); e == nil {
		t.Fatal("wrong packet extent accepted")
	}
}
func TestNightmareDynamicFameActualRoster567(t *testing.T) {
	p := os.Getenv("DNF_TEST_NIGHTMARE_ROSTER")
	if p == "" {
		t.Skip("actual captured roster")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	if b[0] != 2 || len(b) < 20 {
		t.Fatal("not a roster")
	}
	n := int(binary.LittleEndian.Uint16(b[13:]))
	at := 15
	var members []nightmareFameMember567
	for i := 0; i < n; i++ {
		if len(b) < at+6 {
			t.Fatal("truncated roster")
		}
		slot := binary.LittleEndian.Uint16(b[at:])
		nlen := int(binary.LittleEndian.Uint32(b[at+2:]))
		p := at + 6 + nlen
		if p+8 > len(b) {
			t.Fatal("bad roster name extent")
		}
		rows := int(b[p+7])
		tail := p + 8 + rows*35
		at = tail + 9 + 97
		if at > len(b) {
			t.Fatal("bad roster equipment extent")
		}
		if b[p+4] >= 115 {
			members = append(members, nightmareFameMember567{int64(slot) + 1, binary.LittleEndian.Uint32(b[tail+9+68:])})
		}
	}
	if at+10 != len(b) || len(members) != 71 {
		t.Fatal("actual roster extent")
	}
	snap, e := newNightmareFameSnapshot567(time.Now(), members)
	if e != nil || snap.Fame != 135306 || snap.CutoffRank != 3 {
		t.Fatal(fmt.Sprintf("actual local cutoff %d rank %d: %v", snap.Fame, snap.CutoffRank, e))
	}
	t.Logf("actual 71 role cutoff %d top three=%v", snap.Fame, snap.Members[:3])
}
