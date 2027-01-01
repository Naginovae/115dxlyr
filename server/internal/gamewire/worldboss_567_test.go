package gamewire

import (
	"encoding/binary"
	"testing"
)

func TestWorldBossReferenceWire(t *testing.T) {
	b := make([]byte, 29)
	b[0] = 1
	binary.LittleEndian.PutUint32(b[1:], 100000755)
	binary.LittleEndian.PutUint64(b[5:], 123)
	binary.LittleEndian.PutUint64(b[13:], 456)
	d, e := DecodeWorldBossDamage(b)
	if e != nil || d.Dungeon != 100000755 || d.Current != 123 || d.Total != 456 {
		t.Fatal(d, e)
	}
	if _, e = DecodeWorldBossDamage(b[:20]); e == nil {
		t.Fatal("short damage")
	}
	g := WorldBossGauge(1, 123, 1, 456)
	if len(g) != 24 || binary.LittleEndian.Uint64(g[4:]) != 123 || binary.LittleEndian.Uint64(g[16:]) != 456 {
		t.Fatal(g)
	}
	r := WorldBossRecord(0, 123, 456, 1000, 2, 3, true, false)
	if len(r) != 38 || r[36] != 1 || r[37] != 0 || binary.LittleEndian.Uint32(r[28:]) != 2 {
		t.Fatal(r)
	}
	result := WorldBossResult(123, 100000755, 300)
	if len(result) != 120 || binary.LittleEndian.Uint64(result[112:]) != 123 {
		t.Fatal(result)
	}
	town := WorldBossTownInfo(1, false, true)
	if len(town) != 502 || town[492] != 0 || town[493] != 1 || town[500] != 0 || town[501] != 0 {
		t.Fatal(town)
	}
}
