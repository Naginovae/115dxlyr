package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// Exercise the normal character's login list, quest receipts, nested passes,
// original NPC and gate against a disposable copy of a pre-event checkpoint.
func TestPrimevalRoadCheckpoint(t *testing.T) {
	base, path, save := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_565_CACHE"), os.Getenv("DNF_TEST_PRIMEVAL_SAVE")
	if base == "" || path == "" || save == "" {
		t.Skip("requires base, event export and a pre-event character checkpoint")
	}
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(save)
	check(err)
	temp := filepath.Join(t.TempDir(), "copy.sqlite")
	check(os.WriteFile(temp, data, 0600))
	db, err := characters.Open(temp)
	check(err)
	defer db.Close()
	check(db.OpenGameplay(ctx))
	check(db.OpenWorld(ctx))
	check(db.OpenQuestsAndWallets(ctx))
	original, err := pvf.OpenScriptCache(base)
	check(err)
	defer original.Close()
	original.SetPermanentItems(true)
	archive, err := pvf.OpenScriptCache(path)
	check(err)
	defer archive.Close()
	archive.SetPermanentItems(true)
	dir := filepath.Dir(base)
	src := original.Snapshot().Checksum
	wc, err := catalog.LoadWorld(filepath.Join(dir, "world.json"))
	check(err)
	qc, err := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(err)
	game, err := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(err)
	starter, err := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(err)
	lookup, err := catalog.NewPVFEquipmentLookup(original)
	check(err)
	old := fameByTemplate
	fameByTemplate = func(id uint32) (uint32, error) { return game.EquipmentFame(id, lookup) }
	t.Cleanup(func() { fameByTemplate = old; gamewire.SetPermanentItems(false, nil) })
	road, err := loadRoadBattle(archive, &game)
	check(err)
	check(installRoadTown(archive, &wc, &qc))
	check(db.EnablePrimevalRoadQuests(&qc))
	gamewire.SetPermanentItems(true, game.TimedItems)
	roles, err := db.List(ctx)
	check(err)
	for _, role := range roles {
		if role.Mode != characters.CharacterModeOrdinary {
			continue
		}
		items, err := db.Items(ctx, role.ID)
		check(err)
		fame, _ := wornFame(items)
		if fame < road.Dungeon.Mazes[0].MinimumFame {
			continue
		}
		origin := characters.Position{Town: 38, Area: 1, X: 561, Y: 234}
		town := &world.Session{Role: role, Position: origin, Catalog: &wc, Store: db}
		q := quest.Session{Store: db, Role: role, World: town, Starter: &starter, Gameplay: &game, Catalog: &qc}
		packets, err := q.Refresh()
		check(err)
		if q.Role.Level < 115 {
			continue
		}
		state := func() []characters.QuestState { qs, err := db.Quests(ctx, role.ID, src); check(err); return qs }
		available := q.Available(state())
		if len(packets) != 3 || packets[2].ID != 21 || !slices.Contains(available, uint32(catalog.PrimevalRoadIntro)) ||
			!bytes.Equal(packets[2].Body, gamewire.AvailableQuests(q.Role.Level, available)) {
			t.Fatal("intro missing on login")
		}
		act := func(cmd, id uint16) {
			t.Helper()
			p := [16]byte{byte(cmd), 0, byte(id), byte(id >> 8)}
			if cmd == 34 {
				p[4], p[5], p[8], p[9] = 255, 255, 255, 255
			}
			_, err := q.Handle(cmd, p[:])
			check(err)
		}
		item := func(id uint32) characters.Item {
			t.Helper()
			items, err := db.Items(ctx, role.ID)
			check(err)
			for _, it := range items {
				if it.Space == 0 && it.Template == id && it.Quantity > 0 {
					return it
				}
			}
			t.Fatalf("missing item %d", id)
			return characters.Item{}
		}
		act(31, 26598)
		act(34, 26598)
		for _, id := range []uint32{490044335, 490044336} {
			_, _, err = openRoadPackage(road, db, role.ID, item(id).Slot, id)
			check(err)
		}
		pass := item(catalog.RoadUnlimitedPass)
		act(31, 26588)
		_, err = enterRoadTown(town)
		check(err)
		check(q.SettlePosition())
		act(33, 26588)
		act(34, 26588)
		act(31, 26589)
		p := make([]byte, 32)
		binary.LittleEndian.PutUint32(p, catalog.PrimevalRoadTown)
		binary.LittleEndian.PutUint32(p[4:], 1)
		binary.LittleEndian.PutUint16(p[8:], 1050)
		binary.LittleEndian.PutUint16(p[10:], 214)
		p[12], p[24] = 5, 5
		binary.LittleEndian.PutUint32(p[13:], catalog.PrimevalRoadTown)
		_, err = handleRoadTown(road, town, 36, p)
		check(err)
		req := make([]byte, 32)
		binary.LittleEndian.PutUint32(req, catalog.PrimevalRoadDungeonID)
		req[9], req[10] = 255, 255
		d, shard, err := selectRoadDungeon(road, db, role.ID, town, req, state())
		check(err)
		if !shard {
			t.Fatal("missing material objective")
		}
		s, err := tutorial.NewQuestDungeon(d, uint16(role.ID))
		check(err)
		s.Role, s.Store, s.Gameplay, s.Run, s.FatigueLimit = role.ID, db, &game, "checkpoint-road", role.Fatigue
		check(s.PreparePrimevalRoad(road, role.Name, shard))
		check(db.RefreshDailyFatigue(ctx, time.Now()))
		used, limit, err := db.FatigueState(ctx, role.ID)
		check(err)
		if used >= limit {
			t.Fatal("checkpoint lacks entry fatigue")
		}
		orderReplies(t, s, 16, req, 16, 36, 28, 29)
		if s.FatigueUsed != min(used+8, limit) || item(catalog.RoadUnlimitedPass).Quantity != pass.Quantity {
			t.Fatal("wrong fatigue or lost pass")
		}
		t.Logf("level=%d fame=%d gate=%d/%d pass=%d fatigue=%d->%d", q.Role.Level, fame, town.Position.Town, town.Position.Area, pass.Quantity, used, s.FatigueUsed)
		return
	}
	t.Fatal("no eligible pre-event character in checkpoint")
}
