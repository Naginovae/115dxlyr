package gamewire

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestGuildLegacyBaseStatsPreviewOnly(t *testing.T) {
	attrs := map[string]float32{"[hp max]": 520, "[mp max]": 480, "[physical attack]": 100, "[physical defense]": 200, "[magical attack]": 300, "[magical defense]": 400}
	base, e := UserInfoAddition565(23, attrs)
	if e != nil {
		t.Fatal(e)
	}
	original := bytes.Clone(base)
	out, e := WithGuildLegacyBaseStats567(base, 23, 120)
	if e != nil {
		t.Fatal(e)
	}
	again, e := WithGuildLegacyBaseStats567(base, 23, 120)
	if e != nil || !bytes.Equal(again, out) || !bytes.Equal(base, original) {
		t.Fatal("persistent or accumulated mutation", e)
	}
	for i := range base {
		at := actorDetail565CombatLengthOffset + 4 + 8
		if i >= at && i < at+8 {
			continue
		}
		if base[i] != out[i] {
			t.Fatalf("noncombat byte %d changed", i)
		}
	}
	for i := 0; i < 4; i++ {
		at := actorDetail565CombatLengthOffset + 4 + 8 + 2*i
		if n := binary.LittleEndian.Uint16(out[at:]); n != uint16((i+1)*1000+1200) {
			t.Fatal(i, n)
		}
	}
	none, e := WithGuildLegacyBaseStats567(base, 23, 0)
	if e != nil || !bytes.Equal(none, original) {
		t.Fatal("zero bonus changed base", e)
	}
	if _, e = WithGuildLegacyBaseStats567(base, 24, 120); e == nil {
		t.Fatal("another role accepted")
	}
}

func TestGuildLegacyBaseStatsReal567Packets(t *testing.T) {
	root := os.Getenv("DNF_TEST_GUILD_ACTOR_LOGS")
	if root == "" {
		t.Skip("no actual 567 logs")
	}
	files, e := filepath.Glob(filepath.Join(root, "cn567-hub*", "*-kind-0-id-2.bin"))
	if e != nil {
		t.Fatal(e)
	}
	tested := 0
	for _, f := range files {
		raw, e := os.ReadFile(f)
		if e != nil {
			t.Fatal(e)
		}
		if !IsEntry565ActorDetail(raw) {
			continue
		}
		role := binary.LittleEndian.Uint16(raw[257:])
		out, e := WithGuildLegacyBaseStats567(raw, role, 120)
		if e != nil {
			t.Fatal(e)
		}
		at := actorDetail565CombatLengthOffset + 4 + 8
		if !bytes.Equal(raw[:at], out[:at]) || !bytes.Equal(raw[at+8:], out[at+8:]) {
			t.Fatal("real actor state/gear altered")
		}
		for i := 0; i < 4; i++ {
			base := int(binary.LittleEndian.Uint16(raw[at+2*i:]))
			got := int(binary.LittleEndian.Uint16(out[at+2*i:]))
			if got != min(65535, base+1200) {
				t.Fatal(i, base, got)
			}
		}
		tested++
		if tested == 100 {
			break
		}
	}
	if tested == 0 {
		t.Fatal("no actual 567 actor details")
	}
	t.Logf("actual mode1 %d frames, unchanged non-base-stat bytes", tested)
}
