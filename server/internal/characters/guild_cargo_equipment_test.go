package characters

import (
	"bytes"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"sort"
	"testing"
	"time"
)

func TestGuildCargoEquipmentActualPVF567(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		t.Skip("current actual PVF required")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("current guild cargo rarity flags: %v", rules.CargoBlockedRarity)
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	tokens, e := a.Tokens("list/equipment.lst")
	if e != nil {
		t.Fatal(e)
	}
	paths, e := catalog.IndexedPaths(tokens)
	if e != nil {
		t.Fatal(e)
	}
	ids := make([]uint32, 0, len(paths))
	for id := range paths {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	var item catalog.Item
	raw := make([]byte, 212)
	for _, id := range ids {
		d, ok := gear.Item(id)
		if !ok {
			continue
		}
		if _, ok = BodySlots[d.Kind]; !ok {
			continue
		}
		binary.LittleEndian.PutUint32(raw[2:], id)
		if catalog.GuildCargoEquipment567(d, raw) && rules.GuildCargoEquipmentRarity567(d) {
			item = d
			break
		}
	}
	if item.ID == 0 {
		t.Fatal("no explicitly free equipment in actual PVF")
	}
	binary.LittleEndian.PutUint16(raw, 9)
	binary.LittleEndian.PutUint16(raw[11:], item.Durability)
	// Deliberately distinguish several complex native fields; no fake live grant.
	raw[20], raw[42], raw[80], raw[130], raw[207] = 0x39, 0x34, 0x52, 0x77, 0x68
	ctx, s, leader, member, outsider := guildFixture(t)
	now := time.Now()
	const account = "local-stage1"
	const other = "other-account"
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	guild, e := s.FoundGuild(ctx, account, leader.ID, GuildFoundingPlan{RequestID: "equip-cargo", Name: "EquipmentCargo", Fee: 300000, PermitApproved: true}, now)
	check(e)
	_, e = s.RequestGuildJoin(ctx, other, outsider.ID, guild, "", now)
	check(e)
	check(s.DecideGuildJoin(ctx, account, leader.ID, outsider.ID, "approve", true, now))
	_, e = s.db.Exec("UPDATE guild_rank_v7 SET mask=0 WHERE guild_id=? AND rank>2", guild)
	check(e)
	_, e = s.db.Exec("UPDATE guild_members_v7 SET rank=5 WHERE character_id=?", outsider.ID)
	check(e)
	r, e := s.db.Exec("INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(?,0,9,?,?,'fixture-rich-equipment')", leader.ID, item.ID, item.Durability)
	check(e)
	id, e := r.LastInsertId()
	check(e)
	_, e = s.db.Exec("INSERT INTO item_growth(item_id,character_id,state,updated_at) VALUES(?,?,?,'fixture')", id, leader.ID, raw)
	check(e)
	// Deposit creates a single parked instance; no bag copy remains.
	v, e := s.GuildCargoEquipmentAction(ctx, account, leader.ID, rules, 1, item, 9, 0, 0, 1, "push", now)
	check(e)
	if !v.Applied {
		t.Fatal(v)
	}
	v, e = s.GuildCargoEquipmentAction(ctx, account, leader.ID, rules, 1, item, 9, 0, 0, 1, "push", now)
	check(e)
	if v.Applied {
		t.Fatal("duplicate deposit")
	}
	_, rows, e := s.GuildCargoStacks(ctx, other, outsider.ID)
	check(e)
	if len(rows) != 1 || rows[0].Template != item.ID || !bytes.Equal(rows[0].State[2:], raw[2:]) {
		t.Fatalf("stored core does not match actual source %v", rows)
	}
	if _, e = s.GuildCargoEquipmentAction(ctx, other, outsider.ID, rules, 2, item, 0, 0, 0, 1, "bad", now); e != ErrGuildPermission {
		t.Fatal("rank may withdraw", e)
	}
	if _, e = s.GuildCargoEquipmentAction(ctx, account, outsider.ID, rules, 2, item, 0, 0, 0, 1, "wrong-owner", now); e != ErrGuildPermission {
		t.Fatal("cross-account impersonation", e)
	}
	if _, e = s.GuildCargoEquipmentAction(ctx, account, member.ID, rules, 2, item, 0, 0, 0, 1, "nonmember", now); e != ErrGuildPermission {
		t.Fatal("nonmember withdrawal", e)
	}
	if e = s.DisbandGuild(ctx, account, leader.ID, guild, "disband"); e != ErrGuildConflict {
		t.Fatal("disband lost warehouse", e)
	}
	v, e = s.GuildCargoEquipmentAction(ctx, account, leader.ID, rules, 3, item, 0, 1, 0, 0, "move", now)
	check(e)
	_, rows, e = s.GuildCargoStacks(ctx, account, leader.ID)
	check(e)
	if len(rows) != 1 || rows[0].Slot != 1 || !bytes.Equal(rows[0].State[2:], raw[2:]) {
		t.Fatal("warehouse move lost core")
	}
	// Real allowed custom rank mask grants withdrawal without impersonating the account.
	_, e = s.db.Exec("UPDATE guild_rank_v7 SET mask=512 WHERE guild_id=? AND rank=5", guild)
	check(e)
	v, e = s.GuildCargoEquipmentAction(ctx, other, outsider.ID, rules, 2, item, 1, 0, 0, 1, "pop", now)
	check(e)
	if !v.Applied {
		t.Fatal(v)
	}
	v, e = s.GuildCargoEquipmentAction(ctx, other, outsider.ID, rules, 2, item, 1, 0, 0, 1, "pop", now)
	check(e)
	if v.Applied {
		t.Fatal("duplicate withdrawal")
	}
	items, e := s.Items(ctx, outsider.ID)
	check(e)
	found := false
	for _, i := range items {
		if i.ID == id {
			found = true
			if i.Template != item.ID || !bytes.Equal(i.State, raw) {
				t.Fatal("stable ID or raw 212 fields lost")
			}
		}
	}
	if !found {
		t.Fatal("withdrawn actual instance missing")
	}
	_, rows, e = s.GuildCargoStacks(ctx, account, leader.ID)
	check(e)
	if len(rows) != 0 {
		t.Fatal("cargo duplicate")
	}
	var count int
	check(s.db.QueryRow("SELECT count(*) FROM items WHERE id=?", id).Scan(&count))
	if count != 1 {
		t.Fatal("duplicated ID")
	}
	t.Logf("current actual PVF free equipment %d, preserved full rich 212B and instance %d across verified account and rank", item.ID, id)
}
