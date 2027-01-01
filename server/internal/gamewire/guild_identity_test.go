package gamewire

import (
	"bytes"
	"dnflocal/internal/characters"
	"encoding/binary"
	"testing"
)

func TestGuildIdentityCNPreservesPetAndWorldTail(t *testing.T) {
	pet := ordinaryPetForWire(26, 81)
	pet.Space = 3
	pet.Creature.Name = "\u5c0f\u732b"
	for _, items := range [][]characters.Item{nil, {pet, {Space: 3, Slot: 12, Template: 401040095}}} {
		basic, err := UserInfoBasic565WithEquipment(3, "214", 0, 0x31, 115, items)
		if err != nil {
			t.Fatal(err)
		}
		at := 198
		tail := bytes.Clone(basic[at+1+int(basic[at])*35:])
		nameAt, _, err := guildIdentityOffsets(tail)
		if err != nil {
			t.Fatal(err)
		}
		if old, err := DecodeGuildIdentityCN(tail); err != nil || old.GuildID != 0 {
			t.Fatal(old, err)
		}
		tail[nameAt+16] = 77
		tail[nameAt+19] = 99
		orig := bytes.Clone(tail)
		id := GuildIdentityCN{GuildID: 19, Name: "\u6d4b\u8bd5\u516c\u4f1a", Mark: 17, Rank: 5, Emblem: 4}
		wire, err := ApplyGuildIdentityCN(tail, id)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodeGuildIdentityCN(wire)
		if err != nil || got != id {
			t.Fatal(got, err)
		}
		if !bytes.Equal(tail, orig) || !bytes.Equal(wire[31:nameAt], tail[31:nameAt]) {
			t.Fatal("source/pet changed")
		}
		newer, err := ApplyGuildIdentityCN(wire, GuildIdentityCN{GuildID: 20, Name: "A", Rank: 1})
		if err != nil {
			t.Fatal(err)
		}
		if got, err = DecodeGuildIdentityCN(newer); err != nil || got.GuildID != 20 || got.Name != "A" {
			t.Fatal(got, err)
		}
		cleared, err := ApplyGuildIdentityCN(newer, GuildIdentityCN{})
		if err != nil || !bytes.Equal(cleared, orig) {
			t.Fatalf("guild clear corrupted world suffix: %v", err)
		}
		bad := bytes.Clone(tail)
		binary.LittleEndian.PutUint32(bad[nameAt:], 99999)
		if _, err = ApplyGuildIdentityCN(bad, id); err == nil {
			t.Fatal("bad guild length accepted")
		}
	}
}
