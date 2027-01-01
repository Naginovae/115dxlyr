package characters

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"testing"
	"time"
)

func TestPet567NativeLifecycle(t *testing.T) {
	s, r, _ := creatureFixture(t)
	ctx := t.Context()
	if e := EnablePet567(Pet567Source); e != nil {
		t.Fatal(e)
	}
	levels := make([]uint32, 50)
	for i := range levels {
		levels[i] = uint32((i + 1) * 100)
	}
	if e := s.SetCreatureThresholds(levels); e != nil {
		t.Fatal(e)
	}
	add := func(slot uint16, tid, qty uint32) int64 {
		res, e := s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,7,?,?,0,?)", r.ID, slot, tid, fmt.Sprintf("pet:%d", slot))
		if e != nil {
			t.Fatal(e)
		}
		id, _ := res.LastInsertId()
		st := make([]byte, 212)
		binary.LittleEndian.PutUint16(st, slot)
		binary.LittleEndian.PutUint32(st[2:], tid)
		binary.LittleEndian.PutUint32(st[6:], qty)
		st[100] = 99
		if _, e = s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,?)", id, r.ID, st, "now"); e != nil {
			t.Fatal(e)
		}
		return id
	}
	id := add(0, 63006, 0)
	add(376, 24, 3)
	add(377, 25, 2)
	if resp, e := s.HatchPet567(ctx, r.ID, 0, "hatch", []byte{7}); e != nil || !bytes.Equal(resp, []byte{1}) {
		t.Fatal(resp, e)
	}
	if _, e := s.HatchPet567(ctx, r.ID, 0, "hatch", []byte{7}); e != nil {
		t.Fatal(e)
	}
	if _, e := s.HatchPet567(ctx, r.ID, 0, "retry-other", []byte{7}); e == nil {
		t.Fatal("duplicate hatch")
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil || items[0].ID != id || items[0].Template != 63000 || items[0].Creature == nil || items[0].State[100] != 99 {
		t.Fatal(items, e)
	}
	if _, e = s.db.Exec("UPDATE items SET space=3,slot=26 WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	now := time.Unix(1000, 0)
	if e = s.BeginPetClock567(ctx, r.ID, "session", now); e != nil {
		t.Fatal(e)
	}
	if _, e = s.AdvancePetClock567(ctx, r.ID, "session", now.Add(60*time.Second), true); e != nil {
		t.Fatal(e)
	}
	p, _ := s.ActiveCreature(ctx, r.ID)
	if p.Creature.Satiety != 99 {
		t.Fatal(p)
	}
	if _, e = s.UsePetConsumable567(ctx, r.ID, 376, 24, nil, "feed", []byte{1}, []byte{1}, now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.UsePetConsumable567(ctx, r.ID, 376, 24, nil, "feed", []byte{1}, []byte{1}, now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	p, _ = s.ActiveCreature(ctx, r.ID)
	if p.Creature.Satiety != 100 {
		t.Fatal(p)
	}
	n, _ := EncodeName("测试宠物")
	if _, e = s.UsePetConsumable567(ctx, r.ID, 377, 25, n, "name", []byte{2}, []byte{1}, now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	p, _ = s.ActiveCreature(ctx, r.ID)
	if p.Creature.Name != "测试宠物" {
		t.Fatal(p)
	}
	if _, e = s.UsePetConsumable567(ctx, r.ID, 377, 25, n, "name", []byte{2}, []byte{1}, now.Add(time.Minute)); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE item_creature SET satiety=10 WHERE item_id=?", id); e != nil {
		t.Fatal(e)
	}
	if changed, e := s.AdvancePetClock567(ctx, r.ID, "session", now.Add(120*time.Second), true); e != nil || !changed {
		t.Fatal(changed, e)
	}
	p, _ = s.ActiveCreature(ctx, r.ID)
	if p.Creature.Satiety != 99 {
		t.Fatal(p.Creature)
	}
	if e = s.BeginPetClock567(ctx, r.ID, "next", now.Add(120*time.Second)); e != nil {
		t.Fatal(e)
	}
	if changed, e := s.AdvancePetClock567(ctx, r.ID, "session", now.Add(180*time.Second), true); e != nil || changed {
		t.Fatal(changed, e)
	}
	p, _ = s.ActiveCreature(ctx, r.ID)
	if p.Creature.Satiety != 99 {
		t.Fatal(p.Creature)
	}
	items, e = s.Items(ctx, r.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, i := range items {
		if i.Template == 24 && binary.LittleEndian.Uint32(i.State[6:]) != 1 {
			t.Fatal("feed duplication", i)
		}
		if i.Template == 25 && binary.LittleEndian.Uint32(i.State[6:]) != 1 {
			t.Fatal("name duplication", i)
		}
	}
}

func TestPet567HatchEquipAndLegacyRestore(t *testing.T) {
	s, r, _ := creatureFixture(t)
	ctx := t.Context()
	if e := EnablePet567(Pet567Source); e != nil {
		t.Fatal(e)
	}
	levels := make([]uint32, 50)
	for i := range levels {
		levels[i] = uint32((i + 1) * 100)
	}
	if e := s.SetCreatureThresholds(levels); e != nil {
		t.Fatal(e)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	if e = grantCreatureTx(ctx, tx, r.ID, 63006, "[creature]", 0, "verified-egg"); e != nil {
		t.Fatal(e)
	}
	if e = grantCreatureTx(ctx, tx, r.ID, 400991307, "[creature]", 0, "worn"); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil || len(items) != 2 || items[0].Creature != nil || items[0].Template != 63006 {
		t.Fatal(items, e)
	}
	egg, pet := items[0], items[1]
	if _, e = s.db.Exec("UPDATE items SET space=3,slot=26 WHERE id=?", pet.ID); e != nil {
		t.Fatal(e)
	}
	m := BagMove{FromSpace: 7, ToSpace: 3, FromSlot: egg.Slot, ToSlot: 26, FromID: 63006, ToID: 0, Amount: 1}
	if _, e = s.HatchEquipPet567(ctx, r.ID, m, "stale", []byte{1}); e == nil {
		t.Fatal("stale target")
	}
	m.ToID = pet.Template
	if _, e = s.HatchEquipPet567(ctx, r.ID, m, "equip", []byte{2}); e != nil {
		t.Fatal(e)
	}
	if _, e = s.HatchEquipPet567(ctx, r.ID, m, "equip", []byte{2}); e != nil {
		t.Fatal(e)
	}
	worn, e := s.ActiveCreature(ctx, r.ID)
	if e != nil || worn.ID != egg.ID || worn.Template != 63000 {
		t.Fatal(worn, e)
	}
	items, e = s.Items(ctx, r.ID)
	if e != nil || len(items) != 2 || items[1].ID != pet.ID {
		t.Fatal(items, e)
	}
	for _, q := range []string{`CREATE TABLE legacy_item_creature(instance_id INTEGER,creature_key INTEGER,item_id INTEGER,fraction INTEGER)`, `CREATE TABLE migration_item_map(original_id INTEGER,character_id INTEGER,template INTEGER,space INTEGER,slot INTEGER,raw_state BLOB,disposition TEXT)`, `CREATE TABLE legacy_character_item(instance_id INTEGER,character_id INTEGER,item_id INTEGER,space INTEGER,slot INTEGER,state BLOB,sockets BLOB,auxiliary BLOB,fusion BLOB)`} {
		if _, e = s.db.Exec(q); e != nil {
			t.Fatal(e)
		}
	}
	if _, e = s.db.Exec("INSERT INTO legacy_item_creature VALUES(?,?,?,?)", worn.ID, worn.Creature.Key, worn.Template, -192); e != nil {
		t.Fatal(e)
	}
	for i, tid := range []uint32{24, 25} {
		slot := uint16(376 + i)
		id := int64(100000 + i)
		qty := uint32(50050)
		if tid == 25 {
			qty = 2
		}
		st := make([]byte, 212)
		binary.LittleEndian.PutUint16(st, slot)
		binary.LittleEndian.PutUint32(st[2:], tid)
		binary.LittleEndian.PutUint32(st[6:], qty)
		st[75] = 42
		if _, e = s.db.Exec("INSERT INTO migration_item_map VALUES(?,?,?,7,?,?, 'pending_container')", id, r.ID, tid, slot, st); e != nil {
			t.Fatal(e)
		}
		if _, e = s.db.Exec("INSERT INTO legacy_character_item VALUES(?,?,?,7,?,?,X'',X'',X'')", id, r.ID, tid, slot, st); e != nil {
			t.Fatal(e)
		}
	}
	if e = s.RestorePet567(ctx); e != nil {
		t.Fatal(e)
	}
	if e = s.RestorePet567(ctx); e != nil {
		t.Fatal(e)
	}
	items, e = s.Items(ctx, r.ID)
	if e != nil || len(items) != 4 {
		t.Fatal(items, e)
	}
	for _, i := range items {
		if i.Template == 24 || i.Template == 25 {
			want := uint32(50050)
			if i.Template == 25 {
				want = 2
			}
			if binary.LittleEndian.Uint32(i.State[6:]) != want || i.State[75] != 42 {
				t.Fatal(i)
			}
		}
	}
	var fraction int
	if e = s.db.QueryRow("SELECT fraction FROM creature_fraction567 WHERE item_id=?", worn.ID).Scan(&fraction); e != nil || fraction != -192 {
		t.Fatal(fraction, e)
	}
}
