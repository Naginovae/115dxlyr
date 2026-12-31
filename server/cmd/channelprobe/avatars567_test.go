package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func avatarRequest567(slot uint16, category byte, ids []uint32, explicit bool) []byte {
	end := 8 + 4*len(ids)
	n := end + 2
	if explicit {
		n += 1 + 5*len(ids)
	}
	p := make([]byte, (n+7)&^7)
	binary.LittleEndian.PutUint16(p, slot)
	p[2], p[6] = 1, category
	for i, id := range ids {
		binary.LittleEndian.PutUint32(p[8+4*i:], id)
		if explicit {
			p[end] = byte(len(ids))
			binary.LittleEndian.PutUint32(p[end+1+5*i:], id)
		}
	}
	return p
}

func TestAvatar567Source(t *testing.T) {
	path := os.Getenv("DNF_TEST_567_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_567_CACHE to the CN 56.7 scripts export")
	}
	a, err := pvf.OpenInspectionCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	c := catalog.AvatarBoxes{Boxes: map[uint32]catalog.AvatarBox{}, Items: map[uint32]catalog.AvatarChoiceItem{}}
	c.Source.PermanentItems = true
	source := func(id uint32) (catalog.Item, bool) {
		s, e := catalog.ReadScript(a, fmt.Sprintf("stackable/490044001/chn_%d.stk", id))
		if e != nil {
			t.Fatal(e)
		}
		return catalog.Item{ID: id, Kind: "[booster selection]", MinimumLevel: 1, Stackable: true, Source: s}, true
	}
	err = loadAvatars567(c, func(id uint32) (catalog.Item, bool) {
		if id == 490044794 {
			return catalog.Item{}, false
		}
		return source(id)
	}, a)
	if err == nil || len(c.Items) != 0 || len(c.Boxes) != 0 {
		t.Fatalf("partial bind: %v", err)
	}
	if err = loadAvatars567(c, source, a); err != nil {
		t.Fatal(err)
	}
	if len(c.Boxes) != 11 || len(c.Items) != 182 {
		t.Fatalf("boxes=%d items=%d", len(c.Boxes), len(c.Items))
	}
	for id, item := range c.Items {
		if !slices.Equal(item.Options, []uint16{0}) || item.Item.ID != id || len(item.Item.Source.Cells) == 0 {
			t.Fatalf("missing avatar data %d", id)
		}
	}
	for _, template := range []uint32{490044735, 490044736, 490044743, 490044744, 490044794, romeoWeapon567} {
		t.Run(fmt.Sprint(template), func(t *testing.T) {
			store, id, slot := ceraPackageBuyer(t, template)
			role := characters.Role{ID: id, Level: 115}
			g := c.Boxes[template].Categories[0]
			var ids []uint32
			for _, row := range g.Rows {
				ids = append(ids, uint32(row[0]))
			}
			if template == romeoWeapon567 {
				ids = ids[len(ids)-1:]
			}
			p := avatarRequest567(slot, g.Category, ids, true)
			invalid := slices.Clone(p)
			invalid[8+4*len(ids)+5] = 9
			if _, _, e := openAvatar567(store, role, template, invalid, c); e == nil {
				t.Fatal("invalid ability accepted")
			}
			invalid = avatarRequest567(slot, 1, ids, false)
			if _, _, e := openAvatar567(store, role, template, invalid, c); e == nil {
				t.Fatal("wrong category accepted")
			}
			if template == 490044735 || template == 490044736 {
				wrong := role
				wrong.Profession = 17
				if _, _, e := openAvatar567(store, wrong, template, p, c); e == nil {
					t.Fatal("ignored impossible job")
				}
			}
			if template == 490044743 || template == romeoWeapon567 {
				p = avatarRequest567(slot, 0, ids, false)
			}
			item, grants, e := openAvatar567(store, role, template, p, c)
			if e != nil || item.Quantity != 0 || len(grants) != len(ids) {
				t.Fatalf("open %d: %v %+v", template, e, grants)
			}
			for i, g := range grants {
				if g.Template != ids[i] || g.Count != 1 {
					t.Fatalf("grant %+v", g)
				}
			}
			if _, _, e := openAvatar567(store, role, template, p, c); e == nil {
				t.Fatal("box reused")
			}
		})
	}
	for grow := byte(1); grow <= 5; grow++ {
		t.Run(fmt.Sprintf("archer-%d", grow), func(t *testing.T) {
			store, id, slot := ceraPackageBuyer(t, romeoWeapon567)
			role := characters.Role{ID: id, Level: 115, Profession: 16, Growth: grow}
			child := romeoWeapon567 + uint32(grow)
			p := avatarRequest567(slot, 14, []uint32{child}, false)
			_, grants, e := openAvatar567(store, role, romeoWeapon567, p, c)
			if e != nil || len(grants) != 1 || grants[0].Template != child {
				t.Fatalf("child selector %v %+v", e, grants)
			}
			avatar := uint32(c.Boxes[child].Categories[0].Rows[0][0])
			p = avatarRequest567(grants[0].Slot, 0, []uint32{avatar}, false)
			wrong := role
			wrong.Growth = 0
			if _, _, e = openAvatar567(store, wrong, child, p, c); e == nil {
				t.Fatal("ignored growth")
			}
			_, grants, e = openAvatar567(store, role, child, p, c)
			if e != nil || len(grants) != 1 || grants[0].Template != avatar {
				t.Fatalf("weapon %v %+v", e, grants)
			}
		})
	}
}
