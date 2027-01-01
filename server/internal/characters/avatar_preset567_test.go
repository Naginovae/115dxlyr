package characters

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
)

func TestAvatarPreset567AtomicClone(t *testing.T) {
	s, r := dungeonEntryStore(t, 156)
	ctx := t.Context()
	makeAvatar := func(id uint32, slot uint16) int64 {
		x, e := s.Collect(ctx, r, fmt.Sprint("avatar:", id), id, 2)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.MoveItem(ctx, r, 0, x.Slot, 1, slot, id); e != nil {
			t.Fatal(e)
		}
		raw := make([]byte, 212)
		binary.LittleEndian.PutUint16(raw, slot)
		binary.LittleEndian.PutUint32(raw[2:], id)
		raw[132] = 17
		if _, e = s.db.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,'now')", x.ID, r, raw); e != nil {
			t.Fatal(e)
		}
		return x.ID
	}
	clone := makeAvatar(100, 0)
	look := makeAvatar(101, 1)
	normal := makeAvatar(102, 2)
	cls := func(t uint32) (byte, bool, bool) { return 0, t == 100, t >= 100 && t <= 102 }
	valid := func(Item) bool { return true }
	x := AvatarPresetEdit567{Op: 2096}
	x.Refs[0] = AvatarPresetRef567{true, 1, 0}
	x.Refs[12] = AvatarPresetRef567{true, 1, 1}
	if _, e := s.EditAvatarPreset567(ctx, r, x, "save", []byte("save"), cls, valid, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := s.SwapEquipmentSlots(ctx, r, 1, 2, 3, 0, 102, 0); e != nil {
		t.Fatal(e)
	}
	app := AvatarPresetEdit567{Op: 1586}
	if _, e := s.EditAvatarPreset567(ctx, r, app, "wear", []byte("wear"), cls, valid, func([]Item) error { return fmt.Errorf("bad packet") }); e == nil {
		t.Fatal("preview accepted")
	}
	before, e := s.Items(ctx, r)
	if e != nil {
		t.Fatal(e)
	}
	w, _ := avatarEndpoints(before, 3, 0)
	if w.ID != normal {
		t.Fatal("rollback lost original")
	}
	if _, e = s.EditAvatarPreset567(ctx, r, app, "wear", []byte("wear"), cls, valid, nil); e != nil {
		t.Fatal(e)
	}
	got, e := s.Items(ctx, r)
	if e != nil {
		t.Fatal(e)
	}
	w, _ = avatarEndpoints(got, 3, 0)
	if w.ID != clone || w.AvatarLook == nil || w.AvatarLook.Instance != look {
		t.Fatal("clone appearance lost", w)
	}
	for _, it := range got {
		if it.ID == clone || it.ID == look || it.ID == normal {
			if len(it.State) != 212 || it.State[132] != 17 {
				t.Fatal("raw fields changed")
			}
		}
	}
	if _, e = s.EditAvatarPreset567(ctx, r, app, "wear", []byte("wear"), cls, valid, nil); e != nil {
		t.Fatal(e)
	}
	if _, e = s.EditAvatarPreset567(ctx, r, app, "wear", []byte("other"), cls, valid, nil); e == nil {
		t.Fatal("receipt conflict")
	}
	// Reset is metadata only.
	app.Reset = true
	if _, e = s.EditAvatarPreset567(ctx, r, app, "reset", []byte("reset"), cls, valid, nil); e != nil {
		t.Fatal(e)
	}
	after, e := s.Items(ctx, r)
	if e != nil {
		t.Fatal(e)
	}
	w2, _ := avatarEndpoints(after, 3, 0)
	if w2.AvatarLook == nil || w2.AvatarLook.Instance != look || !bytes.Equal(w2.State, w.State) {
		t.Fatal("reset changed worn appearance")
	}
}
