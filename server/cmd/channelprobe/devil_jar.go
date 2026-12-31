package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
)

func devilJarTable(def catalog.Item) ([]catalog.BoosterEntry, error) {
	data := catalog.SectionTokens(def.Source, "[int data]")
	if def.Kind != "[upgradable legacy]" || len(data) == 0 || len(data)%3 != 0 {
		return nil, fmt.Errorf("invalid legacy jar %d", def.ID)
	}
	rows := make([]catalog.BoosterEntry, 0, len(data)/3)
	for i := 0; i < len(data); i += 3 {
		if data[i].Type != 0 || data[i].Value <= 0 || data[i+1].Type != 0 || data[i+1].Value < 0 || data[i+2].Type != 0 || data[i+2].Value != 1 {
			return nil, fmt.Errorf("invalid jar reward %d", def.ID)
		}
		rows = append(rows, catalog.BoosterEntry{Template: uint32(data[i].Value), Weight: uint32(data[i+1].Value), Count: 1})
	}
	return rows, nil
}

// C27 names a bag slot, not a reward or a count. High-speed opening sends
// repeated single draws. Only the script's [lottery_onemore] list qualifies.
func (d *devilSession) jar(role characters.Role, p []byte, seq uint16, town bool, tickets *catalog.UpgradeTicketCatalog, rules *catalog.DevilContracts) (bool, bool) {
	if d.lastRole == role.ID && d.lastOp == 27 && d.lastSeq == seq {
		return true, d.send(1, 27, d.lastAck) == nil
	}
	ctx := context.Background()
	slot := binary.LittleEndian.Uint16(p[2:])
	items, e := d.store.Items(ctx, role.ID)
	if e != nil {
		return false, true
	}
	jar, ok := findSlotItem(items, 0, slot)
	if !ok || jar.Quantity == 0 || !rules.DoubleJars[jar.Template] {
		return false, true
	}
	fail := func(reason string) (bool, bool) {
		d.log(map[string]any{"kind": "devil_jar_rejected", "role": role.ID, "template": jar.Template, "error": reason})
		return true, d.send(1, 27, []byte{0, 10, 0, 0, 0, 0, 0, 0}) == nil
	}
	def, ok := tickets.StackableDef(jar.Template)
	if !ok || !town || binary.LittleEndian.Uint16(p) > 1 || int32(role.Level) < def.MinimumLevel {
		return fail("invalid jar mode, level or location")
	}
	table, e := devilJarTable(def)
	if e != nil {
		return fail(e.Error())
	}
	now := time.Now()
	state, e := d.store.DevilState(ctx, role.ID, now)
	if e != nil {
		return fail(e.Error())
	}
	draws := 1
	if state.Until[catalog.DevilJar] > 0 && state.Used[catalog.DevilJar] < rules.Limits[catalog.DevilJar] {
		draws = 2
	}
	u := characters.BoosterUse{Role: role.ID, Template: jar.Template, Slot: slot, Count: 1, DoubleJar: draws == 2, Origin: fmt.Sprintf("devil-jar:%d:%d", role.ID, now.UnixNano())}
	avatar := false
	for range draws {
		picked, e := rollBooster(table)
		if e != nil {
			return fail(e.Error())
		}
		reward, ok := d.lookup(picked.Template)
		if !ok || reward.ID != picked.Template || reward.Stackable || characters.IsCreatureKind(reward.Kind) {
			return fail("unresolved jar equipment")
		}
		av := strings.Contains(reward.Kind, "avatar")
		avatar = avatar || av
		u.Rewards = append(u.Rewards, characters.BoosterReward{Template: reward.ID, Count: 1, Avatar: av, Durability: reward.Durability})
	}
	_, grants, e := d.store.UseBooster(ctx, u)
	if e != nil {
		return fail(e.Error())
	}
	// C27 previews the first result; the authoritative inventory includes both.
	first := u.Rewards[0]
	body := make([]byte, 224)
	if first.Avatar {
		body = make([]byte, 228)
	}
	body[0] = 1
	binary.LittleEndian.PutUint16(body[1:], slot)
	core := gamewire.EquipmentRecord(grants[0].Slot, first.Template, first.Durability)
	copy(body[3:], core[:])
	binary.LittleEndian.PutUint32(body[len(body)-9:], 1)
	d.lastRole, d.lastOp, d.lastSeq, d.lastAck = role.ID, 27, seq, body
	items, e = d.store.Items(ctx, role.ID)
	gold, ge := d.store.Gold(ctx, role.ID)
	if e != nil || ge != nil || d.send(1, 27, body) != nil || d.send(0, 13, gamewire.MainInventorySnapshot(items, gold)) != nil {
		return true, false
	}
	if avatar && d.send(0, 13, gamewire.AvatarInventoryList(0, spaceRowsFor(items, 1))) != nil {
		return true, false
	}
	return true, !u.DoubleJar || d.refresh(role.ID, true)
}
