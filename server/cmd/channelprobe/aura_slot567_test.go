package main

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"path/filepath"
	"testing"
)

func TestAuraAppearanceC19IndependentSlot567(t *testing.T) {
	ctx := t.Context()
	p := filepath.Join(t.TempDir(), "aura.sqlite")
	s, e := characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.Create(ctx, "Aura", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if e = s.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e = s.EquipmentSlotFlags(ctx, r.ID); e != nil {
		t.Fatal(e)
	}
	s.Close()
	db, e := sql.Open("sqlite", p)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,3,9,401590491,0,'aura-attributes'),(?,1,13,401590114,0,'aura-appearance')`, r.ID, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	_, e = db.Exec(`INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,152,490700411,1)`, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	db.Close()
	s, e = characters.Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	prev := itemByTemplate
	defer func() { itemByTemplate = prev }()
	itemByTemplate = func(id uint32) (catalog.Item, bool) {
		return catalog.Item{ID: id, Kind: "[aurora avatar]"}, id == 401590491 || id == 401590114
	}
	entry, e := gamewire.UserInfoAddition565(uint16(r.ID), map[string]float32{"[hp max]": 520, "[mp max]": 480})
	if e != nil {
		t.Fatal(e)
	}
	move := characters.BagMove{FromSpace: 1, FromSlot: 13, FromID: 401590114, ToSpace: 3, ToSlot: 11}
	var trees [2][]gamewire.Skill
	if _, e = moveAvatarWithPreview(s, r, move, entry, trees, true); e == nil {
		t.Fatal("locked aura slot accepted")
	}
	if _, used, e := s.UnlockAuraAppearance567(ctx, r.ID, -1); e != nil || !used {
		t.Fatalf("unlock %v %v", used, e)
	}
	view, e := moveAvatarWithPreview(s, r, move, entry, trees, true)
	if e != nil {
		t.Fatal(e)
	}
	seen := map[uint16]uint32{}
	for _, it := range view.items {
		if it.Space == 3 {
			seen[it.Slot] = it.Template
		}
	}
	if seen[9] != 401590491 || seen[11] != 401590114 {
		t.Fatalf("aura attributes replaced: %v", seen)
	}
	move = characters.BagMove{FromSpace: 3, FromSlot: 11, FromID: 401590114, ToSpace: 1, ToSlot: 13}
	view, e = moveAvatarWithPreview(s, r, move, entry, trees, true)
	if e != nil {
		t.Fatal(e)
	}
	for _, it := range view.items {
		if it.Template == 401590491 && (it.Space != 3 || it.Slot != 9) {
			t.Fatal("attribute aura moved")
		}
		if it.Template == 401590114 && (it.Space != 1 || it.Slot != 13) {
			t.Fatal("appearance aura not removed")
		}
	}
}
