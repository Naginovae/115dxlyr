package main

import (
	"context"
	"dnflocal/internal/characters"
	"encoding/binary"
	"path/filepath"
	"testing"
	"time"
)

func TestRoleDisplayGearChangeSuppression567(t *testing.T) {
	s, e := characters.Open(filepath.Join(t.TempDir(), "display.sqlite"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	r, e := s.Create(ctx, "EffectsFixture", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.SaveCharacterDisplaySettings567(ctx, r.ID, map[uint16]uint16{1: 3}); e != nil {
		t.Fatal(e)
	}
	body := make([]byte, 16)
	body[1] = 1
	body[2] = 1
	binary.LittleEndian.PutUint32(body[4:8], 1)
	binary.LittleEndian.PutUint16(body[8:10], 1)
	binary.LittleEndian.PutUint16(body[10:12], 1)
	now := time.Now()
	result, e := saveRoleDisplayCN(ctx, s, r.ID, body, now.Add(-500*time.Millisecond), now)
	if e != nil || !result.suppressed || result.next != 3 || len(result.reply) != 0 {
		t.Fatal("gear default overwrote role", result, e)
	}
	result, e = saveRoleDisplayCN(ctx, s, r.ID, body, now.Add(-2*time.Second), now)
	if e != nil || result.suppressed || result.next != 1 || len(result.reply) == 0 {
		t.Fatal("manual selection denied", e)
	}
}
