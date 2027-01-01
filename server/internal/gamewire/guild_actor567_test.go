package gamewire

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

func TestGuildActorIdentity567RealPackets(t *testing.T) {
	root := os.Getenv("DNF_TEST_GUILD_ACTOR_LOGS")
	if root == "" {
		t.Skip("no real 567 packet fixture")
	}
	dirs, e := os.ReadDir(root)
	if e != nil {
		t.Fatal(e)
	}
	var sessions []string
	for _, d := range dirs {
		if d.IsDir() && len(d.Name()) >= 10 && d.Name()[:9] == "cn567-hub" {
			sessions = append(sessions, d.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(sessions)))
	count := 0
	for _, dir := range sessions[:min(5, len(sessions))] {
		names, e := filepath.Glob(filepath.Join(root, dir, "*-kind-0-id-2.bin"))
		if e != nil {
			t.Fatal(e)
		}
		for _, file := range names {
			raw, e := os.ReadFile(file)
			if e != nil {
				t.Fatal(e)
			}
			if len(raw) < 889 || raw[0] != 0 {
				continue
			}
			actor := binary.LittleEndian.Uint16(raw[187:189])
			at, e := GuildActorSuffix567(raw, actor)
			if e != nil {
				t.Fatal("real 567 suffix invalid", len(raw), e)
			}
			old, e := DecodeGuildIdentityCN(raw[at:])
			if e != nil {
				t.Fatal(e)
			}
			if old.GuildID != 0 {
				continue
			}
			v := GuildIdentityCN{GuildID: 42, Name: "\u6d4b\u8bd5\u516c\u4f1a", Mark: 17, Rank: 5}
			out, e := ApplyGuildIdentityActor567(raw, actor, v)
			if e != nil {
				t.Fatal(e)
			}
			if !bytes.Equal(out[:at], raw[:at]) {
				t.Fatal("actor prefix or equipment modified")
			}
			got, e := DecodeGuildIdentityCN(out[at:])
			if e != nil || got != v {
				t.Fatal(got, e)
			}
			restored, e := ApplyGuildIdentityActor567(out, actor, GuildIdentityCN{})
			if e != nil || !bytes.Equal(restored, raw) {
				t.Fatal("revert did not preserve all bytes", e)
			}
			count++
		}
	}
	if count == 0 {
		t.Fatal("no matching real 567 N2 mode0")
	}
	t.Logf("verified %d real 567 actor packets, equipment and all other bytes preserved", count)
}
