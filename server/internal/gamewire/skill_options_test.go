package gamewire

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestSkillEnhancement567Rows(t *testing.T) {
	en := []byte{62, 1, 3, 0, 0, 0, 0, 81, 0, 1, 0, 0, 0, 0, 23, 1, 1, 0, 0, 0, 0}
	page := SkillOptions{Points: 5, Enhancement: en}
	ack, err := AppendSkillPurchaseOptions(nil, 0, page)
	if err != nil || len(ack) != 24 || ack[1] != 1 || !bytes.Equal(ack[2:23], en) || ack[23] != 0 {
		t.Fatalf("56.7 C29 acknowledgement %x: %v", ack, err)
	}
	msg, err := SkillInfoWithOptions(115, [2][]Skill{}, [2]uint16{}, [2]SkillOptions{page})
	if err != nil || !bytes.Contains(msg, []byte{
		42, 7, 8, 0, 16, 190, 2, 24, 3,
		42, 6, 8, 1, 16, 81, 24, 1,
		42, 7, 8, 2, 16, 151, 2, 24, 1,
	}) {
		t.Fatalf("56.7 N19 lost a breakthrough %x: %v", msg, err)
	}
}

func TestSkillOptionsEvolutionAndEnhancementRows(t *testing.T) {
	var pages [2]SkillOptions
	page := SkillOptions{Points: 4, Enhancement: make([]byte, 21), Evolution: make([]byte, 40)}
	copy(page.Enhancement, []byte{15, 0, 1, 0, 0, 0, 0})
	copy(page.Evolution, []byte{248, 0, 2, 0, 0, 0, 1, 0})
	pages[0] = page
	msg, err := SkillInfoWithOptions(115, [2][]Skill{}, [2]uint16{2410, 2410}, pages)
	if err != nil {
		t.Fatal(err)
	}
	if int(binary.LittleEndian.Uint32(msg)) != len(msg)-4 || !bytes.Contains(msg, []byte{32, 4, 42, 6, 8, 0, 16, 15, 24, 1}) ||
		!bytes.Contains(msg, []byte{50, 7, 8, 248, 1, 16, 2, 24, 1}) || bytes.Count(msg, []byte{42, 6, 8}) != 3 || bytes.Count(msg, []byte{50, 6, 8}) != 4 {
		t.Fatalf("wrong page encoding %x", msg)
	}
	ack, err := AppendSkillPurchaseOptions(nil, 1, page)
	if err != nil || len(ack) != 68 || ack[0] != 1 || ack[1] != 1 || !bytes.Equal(ack[2:23], page.Enhancement) || ack[23] != 1 || binary.LittleEndian.Uint32(ack[24:]) != 4 || !bytes.Equal(ack[28:], page.Evolution) {
		t.Fatalf("bad ack %x %v", ack, err)
	}
	page.Enhancement = nil
	ack, err = AppendSkillPurchaseOptions(nil, 0, page)
	if err != nil || len(ack) != 47 || !bytes.Equal(ack[:7], []byte{0, 0, 1, 4, 0, 0, 0}) {
		t.Fatalf("evolution only: %x %v", ack, err)
	}
	page.Evolution = page.Evolution[:32]
	if _, err = AppendSkillPurchaseOptions(nil, 0, page); err == nil {
		t.Fatal("truncated rows accepted")
	}
}
