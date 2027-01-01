package characters

import (
	"bytes"
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestActualAvatarDye567(t *testing.T) {
	src, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if src == "" || db == "" {
		t.Skip("real current PVF")
	}
	a, e := pvf.OpenScriptCache(src)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	lookup := func(id uint32) (catalog.Item, bool) {
		if v, ok := tickets.StackableDef(id); ok {
			return v, true
		}
		return gear.Item(id)
	}
	dye, ok := lookup(2660675)
	if !ok || dye.Kind != "[dye]" {
		t.Fatal("current dye source missing", dye.Kind)
	}
	av, ok := lookup(39000)
	if !ok || av.Kind != "[hat avatar]" {
		t.Fatal("current avatar source missing", av.Kind)
	}
	b, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	p := filepath.Join(t.TempDir(), "copy.sqlite")
	if e = os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := context.Background()
	roles, e := s.List(ctx)
	if e != nil {
		t.Fatal(e)
	}
	var role Role
	for _, v := range roles {
		if v.Profession == 0 {
			role = v
			break
		}
	}
	if role.ID == 0 {
		t.Fatal("no swordman")
	}
	lo, hi, ok := StackableSlotRange(dye.Kind)
	if !ok {
		t.Fatal("dye bag range")
	}
	var slot uint16
	for n := lo; n <= hi; n++ {
		var occupied bool
		if e = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM stackable_items WHERE character_id=? AND slot=?)", role.ID, n).Scan(&occupied); e != nil {
			t.Fatal(e)
		}
		if !occupied {
			slot = n
			break
		}
	}
	if slot == 0 {
		t.Fatal("no dye test slot")
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,?,2)", role.ID, slot, dye.ID); e != nil {
		t.Fatal(e)
	}
	var as uint16
	for n := uint16(0); n < 300; n++ {
		var occupied bool
		if e = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space=1 AND slot=?)", role.ID, n).Scan(&occupied); e != nil {
			t.Fatal(e)
		}
		if !occupied {
			as = n
			break
		}
	}
	res, e := s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,1,?,?,0,'isolated-avatar-dye-test')", role.ID, as, av.ID)
	if e != nil {
		t.Fatal(e)
	}
	id, _ := res.LastInsertId()
	raw := make([]byte, 212)
	binary.LittleEndian.PutUint16(raw, as)
	binary.LittleEndian.PutUint32(raw[2:], av.ID)
	raw[128] = 42
	if _, e = s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,'test')", id, role.ID, raw); e != nil {
		t.Fatal(e)
	}
	r := AvatarWorkshopRequest567{slot, as, dye.ID, av.ID}
	if _, e = s.DyeAvatar567(ctx, role.ID, r, "test", lookup, false); e == nil {
		t.Fatal("unknown transport consumed")
	}
	result, e := s.DyeAvatar567(ctx, role.ID, r, "test", lookup, true)
	if e != nil || result.ItemID != id || binary.LittleEndian.Uint16(result.Appearance[:]) != 1 {
		t.Fatal(result, e)
	}
	if _, e = s.DyeAvatar567(ctx, role.ID, r, "test", lookup, true); e != nil {
		t.Fatal(e)
	}
	var n uint32
	var after []byte
	if e = s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND slot=?", role.ID, slot).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if e = s.db.QueryRow("SELECT state FROM item_growth WHERE item_id=?", id).Scan(&after); e != nil || !bytes.Equal(raw, after) {
		t.Fatal("raw avatar changed", e)
	}
	t.Log("actual dye source color1, original avatar 212B unchanged, atomic receipt")
	recast, e := catalog.ImportAvatarRecast567(a, gear)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("real recast jobs=%d missing target alternatives=%d", len(recast.Jobs), recast.Missing)
	rules, e := catalog.ImportAvatarDisjoint567(a)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("real avatar disjoint grade rows %v pools %d", rules.Rolls, len(rules.Pools))
	if len(rules.Rolls[1]) == 0 {
		// The ordinary grade1 hat cannot be dismantled. Keep that source rule.
		if _, e = s.DisjointAvatar567(ctx, role.ID, as, av.ID, "test-disjoint", rules, lookup, func(lo, hi int) (int, error) { return lo, nil }, true); e == nil {
			t.Fatal("unsupported grade disjointed")
		}
	} else {
		v, e := s.DisjointAvatar567(ctx, role.ID, as, av.ID, "test-disjoint", rules, lookup, func(lo, hi int) (int, error) { return lo, nil }, true)
		if e != nil || len(v.Rewards) == 0 {
			t.Fatal(v, e)
		}
		if _, e = s.DisjointAvatar567(ctx, role.ID, as, av.ID, "test-disjoint", rules, lookup, func(lo, hi int) (int, error) { return lo, nil }, true); e != nil {
			t.Fatal(e)
		}
	}

	// Rare recast with an actual per-job/type rare target and its shared ability.
	var rare uint32
	var part catalog.AvatarRecastPart567
	for _, v := range recast.Jobs["[swordman]"] {
		for _, alt := range v.Alternatives {
			def, ok := lookup(alt.Item)
			if !ok {
				continue
			}
			attach := catalog.SectionTokens(def.Source, "[attach type]")
			if len(attach) == 1 && (attach[0].Text == "[free]" || attach[0].Text == "[avatar trade]") {
				rare = alt.Item
				part = v
				break
			}
		}
		if rare != 0 {
			break
		}
	}
	if rare == 0 {
		t.Fatal("no current tradable recast source")
	}
	var option uint16
	for v := range part.Options {
		option = v
		break
	}
	// Previous disjoint freed the original avatar slot.
	ins, e := s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,1,?,?,?,'isolated-avatar-recast-test')", role.ID, as, rare, option)
	if e != nil {
		t.Fatal(e)
	}
	oldID, _ := ins.LastInsertId()
	newRaw := make([]byte, 212)
	binary.LittleEndian.PutUint16(newRaw, as)
	binary.LittleEndian.PutUint32(newRaw[2:], rare)
	binary.LittleEndian.PutUint16(newRaw[11:], option)
	if _, e = s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,'test')", oldID, role.ID, newRaw); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE wallets SET gold=10000000 WHERE character_id=?", role.ID); e != nil {
		t.Fatal(e)
	}
	rar := AvatarRecastRequest567{Mode: 1, Sources: []EmblemWorkshopSource{{as, rare, 1}}, Option: option}
	if _, e = s.RecastAvatar567(ctx, role.ID, rar, "rare", recast, lookup, func(lo, hi int) (int, error) { return lo, nil }, false); e == nil {
		t.Fatal("unknown transport consumed")
	}
	nxt, e := s.RecastAvatar567(ctx, role.ID, rar, "rare", recast, lookup, func(lo, hi int) (int, error) { return lo, nil }, true)
	if e != nil || nxt.Template != part.Clone || nxt.ItemID == oldID {
		t.Fatal(nxt, e)
	}
	if retry, e := s.RecastAvatar567(ctx, role.ID, rar, "rare", recast, lookup, nil, true); e != nil || retry != nxt {
		t.Fatal("recast replay", retry, e)
	}
	gold, e := s.Gold(ctx, role.ID)
	if e != nil || gold != 5000000 {
		t.Fatal("recast gold", gold, e)
	}
	t.Log("rare recast current target, legacy local5% clone draw, exact 5m gold once")

	// Real inline action66 mapping in current ticket 490014192.
	ticket, ok := lookup(490014192)
	if !ok {
		t.Fatal("ticket missing")
	}
	source, ok := lookup(401550168)
	if !ok {
		t.Fatal("conversion source missing")
	}
	dst, e := catalog.AvatarConversion567(a, gear, ticket, source)
	if e != nil || dst.ID != 401550015 {
		t.Fatal(dst.ID, e)
	}
	opts, e := gear.AvatarOptions(dst)
	if e != nil || len(opts) == 0 {
		t.Fatal(e)
	}
	var cs uint16
	for n := uint16(0); n < 300; n++ {
		var occupied bool
		if e = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM items WHERE character_id=? AND space=1 AND slot=?)", role.ID, n).Scan(&occupied); e != nil {
			t.Fatal(e)
		}
		if !occupied {
			cs = n
			break
		}
	}
	ins, e = s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,1,?,?,?,'isolated-avatar-convert-test')", role.ID, cs, source.ID, opts[0])
	if e != nil {
		t.Fatal(e)
	}
	cid, _ := ins.LastInsertId()
	oldRaw := make([]byte, 212)
	binary.LittleEndian.PutUint16(oldRaw, cs)
	binary.LittleEndian.PutUint32(oldRaw[2:], source.ID)
	binary.LittleEndian.PutUint16(oldRaw[11:], opts[0])
	oldRaw[128] = 89
	if _, e = s.db.Exec("INSERT INTO item_growth VALUES(?,?,?,'test')", cid, role.ID, oldRaw); e != nil {
		t.Fatal(e)
	}
	tl, th, ok := StackableSlotRange(ticket.Kind)
	if !ok {
		t.Fatal("ticket slot range")
	}
	var ts uint16
	for n := tl; n <= th; n++ {
		var occupied bool
		if e = s.db.QueryRow("SELECT EXISTS(SELECT 1 FROM stackable_items WHERE character_id=? AND slot=?)", role.ID, n).Scan(&occupied); e != nil {
			t.Fatal(e)
		}
		if !occupied {
			ts = n
			break
		}
	}
	if ts == 0 {
		t.Fatal("no ticket slot")
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,?,2)", role.ID, ts, ticket.ID); e != nil {
		t.Fatal(e)
	}
	req := AvatarWorkshopRequest567{ts, cs, ticket.ID, source.ID}
	now := time.Now()
	if _, e = s.ConvertAvatar567(ctx, role.ID, req, "convert", a, gear, lookup, now, true, false); e == nil {
		t.Fatal("unknown transport used")
	}
	if _, e = s.ConvertAvatar567(ctx, role.ID, req, "convert", a, gear, lookup, now, false, true); e == nil {
		t.Fatal("expired old ticket outside local permanent policy")
	}
	converted, e := s.ConvertAvatar567(ctx, role.ID, req, "convert", a, gear, lookup, now, true, true)
	if e != nil || converted.ItemID != cid || converted.Template != dst.ID {
		t.Fatal(converted, e)
	}
	if _, e = s.ConvertAvatar567(ctx, role.ID, req, "convert", a, gear, lookup, now, true, true); e != nil {
		t.Fatal(e)
	}
	var state []byte
	if e = s.db.QueryRow("SELECT state FROM item_growth WHERE item_id=?", cid).Scan(&state); e != nil {
		t.Fatal(e)
	}
	binary.LittleEndian.PutUint32(oldRaw[2:], dst.ID)
	if !bytes.Equal(oldRaw, state) {
		t.Fatal("conversion altered unrelated 212-byte state")
	}
	if e = s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND slot=?", role.ID, ts).Scan(&n); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	t.Log("real action66 inline conversion retains original instance and full non-ID raw attributes")

}
