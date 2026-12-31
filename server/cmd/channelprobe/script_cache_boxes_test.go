package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

// Exercise the two catalog loaders and CMD160 handlers with local catalogs
// and a disposable store. This test never touches the player's character DB.
func TestMergedScriptCacheBoxes(t *testing.T) {
	dir := os.Getenv("DNF_TEST_BOX_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_BOX_CATALOG_DIR to the directory containing scripts.db and both box catalogs")
	}
	a, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	if err != nil {
		t.Fatal(err)
	}
	source := a.Snapshot().Checksum
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	weighted, err := catalog.LoadBoxRules(filepath.Join(dir, "boxes.json"), source)
	if err != nil {
		t.Fatal(err)
	}
	avatars, err := catalog.LoadAvatarBoxes(filepath.Join(dir, "avatar-boxes.json"), source)
	if err != nil {
		t.Fatal(err)
	}
	s, err := characters.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	if err := s.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := s.Create(ctx, "BoxCheck", 11, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	// The existing CN115 reference tests identify a deterministic material
	// box and an eight-piece avatar selection.
	box, ok := weighted.Boxes[490711329]
	if !ok || box.NeedMaterialCount == 0 || int32(role.Level) < box.MinimumLevel {
		t.Fatal("missing starter-level material box")
	}
	bag, err := s.GrantBagItem(ctx, role.ID, "weighted", box.Template, 1, 0, "[booster]")
	if err != nil {
		t.Fatal(err)
	}
	resolve := func(id uint32) (catalog.Item, bool) { item, ok := weighted.Items[id]; return item, ok }
	if _, _, err := openBooster(s, role.ID, bag.Slot, box.Template, box, resolve); err == nil {
		t.Fatal("opened without material")
	}
	if _, err := s.GrantBagItem(ctx, role.ID, "material", box.NeedMaterial, box.NeedMaterialCount, 0, "[material]"); err != nil {
		t.Fatal(err)
	}
	used, rewards, err := openBooster(s, role.ID, bag.Slot, box.Template, box, resolve)
	if err != nil || used.Quantity != 0 || len(rewards) != 1 || rewards[0].Template != 490711263 || rewards[0].Count != 2 {
		t.Fatalf("weighted grant: %+v, %v", rewards, err)
	}
	const avatarID = 490708161
	selection := avatars.Boxes[avatarID]
	if len(selection.Categories) == 0 || len(selection.Categories[0].Rows) != 8 {
		t.Fatal("missing avatar category")
	}
	choice := selection.Categories[0]
	bag, err = s.GrantBagItem(ctx, role.ID, "avatar", avatarID, 1, 1000, "[booster selection]")
	if err != nil {
		t.Fatal(err)
	}
	p := binary.LittleEndian.AppendUint16(nil, bag.Slot)
	p = binary.LittleEndian.AppendUint32(p, 1)
	p = append(p, choice.Category, choice.Subcategory)
	for _, row := range choice.Rows {
		p = binary.LittleEndian.AppendUint32(p, uint32(row[0]))
	}
	p = append(p, byte(len(choice.Rows)))
	for _, row := range choice.Rows {
		id := uint32(row[0])
		options := avatars.Items[id].Options
		if len(options) == 0 {
			t.Fatalf("avatar %d lacks options", id)
		}
		p = binary.LittleEndian.AppendUint32(p, id)
		p = append(p, byte(options[0]))
	}
	used, rewards, err = openAvatarBox(s, role, avatarID, append(p, 0, 0), avatars)
	if err != nil || used.Quantity != 0 || len(rewards) != len(choice.Rows) {
		t.Fatalf("avatar grant: %+v, %v", rewards, err)
	}
}
