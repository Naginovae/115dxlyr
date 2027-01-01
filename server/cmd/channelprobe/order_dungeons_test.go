package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

// CMD16 bodies from the two rejected selections at the town 241 gate.
const (
	orderEpicRequest      = "ccf4f5050000000000ffff000000000000000000000000000000000000000000"
	orderEndkeeperRequest = "96f4f5050000000000ffff000000000000000000000000000000000000000000"
)

func orderCatalogFixture(t *testing.T) (string, *pvf.Archive, catalog.Dungeons) {
	t.Helper()
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires the CN order dungeon catalog")
	}
	cache := filepath.Join(dir, "scripts.db")
	if _, err := os.Stat(cache); os.IsNotExist(err) {
		cache = filepath.Join(dir, "scripts-conquest.db")
	}
	a, err := pvf.OpenScriptCache(cache)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	a.SetPermanentItems(true)
	ds, err := catalog.ImportOrderDungeons(a)
	if err != nil {
		t.Fatal(err)
	}
	return dir, a, ds
}

func checkOrderNotice(t *testing.T, actor uint16, err error, expected ...string) {
	t.Helper()
	var denied *characters.DungeonEntryDenied
	if !errors.As(err, &denied) {
		t.Fatalf("missing user-facing rejection: %v", err)
	}
	for _, part := range expected {
		if !strings.Contains(denied.Message, part) {
			t.Fatalf("missing %q in rejection %q", part, denied.Message)
		}
	}
	want, e := gamewire.SystemNotice(actor, denied.Message)
	if e != nil || !bytes.Equal(entryNotice(actor, err), want) {
		t.Fatalf("system notice could not display the complete reason: %v", e)
	}
}

func TestOrderMazeSelection(t *testing.T) {
	_, _, ds := orderCatalogFixture(t)
	town := &world.Session{Position: characters.Position{Town: 241, Area: 1}}
	epic, err := hex.DecodeString(orderEpicRequest)
	if err != nil {
		t.Fatal(err)
	}
	endkeeper, err := hex.DecodeString(orderEndkeeperRequest)
	if err != nil {
		t.Fatal(err)
	}
	legendary := bytes.Clone(epic)
	binary.LittleEndian.PutUint32(legendary, 100005067)
	for _, tc := range []struct {
		request         []byte
		low, high, room uint32
		index           byte
	}{
		{endkeeper, 0, 992856, 100016614, 0}, {endkeeper, 992857, 999999, 100016615, 1},
		{legendary, 0, 999999, 100001016, 0},
		{epic, 0, 989999, 100001016, 0}, {epic, 990000, 999142, 100001016, 1}, {epic, 999143, 999999, 100001016, 2},
	} {
		for _, roll := range []uint32{tc.low, tc.high} {
			d, err := chooseOrderMaze(ds, tc.request, town, 115, 13632, roll)
			if err != nil || d.ID != binary.LittleEndian.Uint32(tc.request) || d.MazeIndex != tc.index || len(d.Rooms) != 1 || d.Rooms[0].ID != tc.room {
				t.Fatalf("roll %d selected %d/%d: %v", roll, d.ID, d.MazeIndex, err)
			}
		}
	}
	wrong := *town
	wrong.Position.Area = 0
	_, err = chooseOrderMaze(ds, epic, &wrong, 115, 13632, 0)
	checkOrderNotice(t, 2, err, "入口")
	wrong = *town
	wrong.Transient = true
	_, err = chooseOrderMaze(ds, epic, &wrong, 115, 13632, 0)
	checkOrderNotice(t, 2, err, "入口")
	_, err = chooseOrderMaze(ds, epic, town, 114, 13632, 0)
	checkOrderNotice(t, 2, err, "等级", "115")
	_, err = chooseOrderMaze(ds, endkeeper, town, 115, 13631, 0)
	checkOrderNotice(t, 2, err, "名望", "13632", "13631")
	if _, err := chooseOrderMaze(ds, epic, town, 115, 13632, 1000000); err == nil {
		t.Fatal("accepted a roll outside the source rate table")
	}
	questBody := bytes.Clone(epic)
	questBody[16] = 1
	for _, body := range [][]byte{epic[:4], questBody, make([]byte, 32)} {
		if _, err := chooseOrderMaze(ds, body, town, 115, 13632, 0); err == nil {
			t.Fatalf("accepted invalid ordinary selection %x", body)
		}
	}
}

// Only a temporary copy of the pre-entry checkpoint is opened by Store.
func TestOrderDungeonCheckpoint(t *testing.T) {
	save := os.Getenv("DNF_TEST_ORDER_SAVE")
	if save == "" {
		t.Skip("requires a pre-entry checkpoint")
	}
	dir, a, ds := orderCatalogFixture(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	file := func(name string) string { return filepath.Join(dir, name) }
	gameplay, err := catalog.LoadGameplay(file("gameplay.json"), ds.Source.Checksum)
	check(err)
	kept, pending, err := gameplay.ImportDungeonGameplay(a, ds)
	check(err)
	if len(kept.Dungeons) != 6 || len(pending) > 0 {
		t.Fatalf("missing order dungeons: %v", pending)
	}
	qc, err := catalog.LoadQuests(file("quests.json"))
	check(err)
	options, err := catalog.LoadRandomOptions(file("random-options.json"), ds.Source.Checksum)
	check(err)
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	check(err)
	oldPermanent, oldFame := permanentItems, fameByTemplate
	permanentItems = true
	fameByTemplate = func(id uint32) (uint32, error) { return gameplay.EquipmentFame(id, lookup) }
	defer func() { permanentItems, fameByTemplate = oldPermanent, oldFame }()
	names, err := sql.Open("sqlite", "file:"+filepath.ToSlash(file("items.db"))+"?mode=ro&immutable=1")
	check(err)
	defer names.Close()
	original, err := os.ReadFile(save)
	check(err)
	for _, fixture := range []struct {
		id    uint32
		body  string
		boss  uint16
		stone uint32
	}{
		{100005068, orderEpicRequest, 4118, 750},
		{100005014, orderEndkeeperRequest, 4107, 49},
	} {
		t.Run(fmt.Sprint(fixture.id), func(t *testing.T) {
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			path := filepath.Join(t.TempDir(), "order.sqlite")
			check(os.WriteFile(path, original, 0600))
			db, err := characters.Open(path)
			check(err)
			defer db.Close()
			check(db.OpenGameplay(ctx))
			check(db.OpenWorld(ctx))
			check(db.OpenQuestsAndWallets(ctx))
			roles, err := db.List(ctx)
			check(err)
			i := slices.IndexFunc(roles, func(role characters.Role) bool { return role.ID == 2 })
			if i < 0 || roles[i].Level != 115 {
				t.Fatal("missing level 115 checkpoint character 2")
			}
			role := roles[i]
			pos, err := db.LoadPosition(ctx, role.ID, ds.Source.Checksum, characters.Position{})
			check(err)
			town := &world.Session{Position: pos, Store: db, Role: role}
			q := &quest.Session{Store: db, Role: role, Catalog: &qc, Gameplay: &gameplay, World: town}
			body, err := hex.DecodeString(fixture.body)
			check(err)
			newRun := func(run string) *tutorial.Session {
				t.Helper()
				d, err := selectOrderDungeon(db, role.ID, kept, body, town, role.Level)
				check(err)
				if d.ID != fixture.id {
					t.Fatalf("selected %d for %d", d.ID, fixture.id)
				}
				s, err := tutorial.NewQuestDungeon(d, uint16(role.ID))
				check(err)
				s.Store, s.Role, s.Gameplay, s.RandomOptions = db, role.ID, &gameplay, &options
				s.Run, s.OnClear, s.EntryCosts = run, q.ClearMap, orderEntryCosts(d, names)
				s.FatigueUsed, s.FatigueLimit, err = db.FatigueState(ctx, role.ID)
				check(err)
				return s
			}
			items := func() []characters.Item {
				t.Helper()
				it, err := db.Items(ctx, role.ID)
				check(err)
				return it
			}
			quantity := func(id uint32) uint32 {
				t.Helper()
				var n uint32
				for _, it := range items() {
					if it.Template == id {
						n += it.Quantity
					}
				}
				return n
			}
			fatigue := func() uint16 {
				t.Helper()
				n, _, err := db.FatigueState(ctx, role.ID)
				check(err)
				return n
			}
			grant := func(id, n uint32) {
				t.Helper()
				_, err := db.GrantBagItem(ctx, role.ID, fmt.Sprintf("order-test-%d", id), id, n, 1_000_000, "[material]")
				check(err)
			}
			s := newRun("order-first")
			xp, err := db.TotalExperience(ctx, role.ID)
			check(err)
			start := fatigue()
			before := items()
			packets, err := s.Handle(16, body)
			want := []string{"入场材料不足"}
			for _, cost := range s.EntryCosts {
				base := cost.Alternatives[len(cost.Alternatives)-1]
				if base.Name == "" {
					t.Fatalf("missing ticket name for %d", base.Template)
				}
				want = append(want, base.Name, fmt.Sprint(base.Template), fmt.Sprintf("还缺 %d 个", cost.Amount))
			}
			checkOrderNotice(t, s.Actor, err, want...)
			if len(packets) != 0 || s.Active || fatigue() != start || !reflect.DeepEqual(items(), before) {
				t.Fatal("refusal changed the session or checkpoint")
			}
			grant(10362429, fixture.stone+1)
			if fixture.id == 100005068 {
				grant(10419203, 3)
			}
			packets, err = s.Handle(16, body)
			check(err)
			if !s.Active || s.Loaded || len(packets) != 4+len(s.EntryCosts) || packets[0].ID != 16 || !bytes.Equal(packets[0].Body, []byte{1}) {
				t.Fatal("missing successful selection")
			}
			for _, p := range packets[1 : 1+len(s.EntryCosts)] {
				if p.ID != 14 {
					t.Fatal("missing ticket update")
				}
			}
			tail := packets[len(packets)-3:]
			if tail[0].ID != 36 || !bytes.Equal(tail[0].Body, gamewire.FatigueState(start+8, s.FatigueLimit)) ||
				tail[1].ID != 28 || tail[1].Body[7] != s.Dungeon.MazeIndex || tail[2].ID != 29 || binary.LittleEndian.Uint32(tail[2].Body[32:]) != s.Room.ID {
				t.Fatal("incorrect fatigue or selected map notification")
			}
			if quantity(10362429) != 1 || quantity(10419203) != 0 || fatigue() != start+8 {
				t.Fatal("incorrect entry charge")
			}
			if _, err := s.Handle(16, body); err == nil || fatigue() != start+8 {
				t.Fatal("accepted duplicate CMD16")
			}
			verifyOrderClear(t, s, fixture.boss)
			after, err := db.TotalExperience(ctx, role.ID)
			check(err)
			if after != xp || fatigue() != start+8 || quantity(10362429) != 1 {
				t.Fatal("settlement changed experience or charged entry again")
			}
			again := newRun("order-second")
			_, err = again.Handle(16, body)
			checkOrderNotice(t, s.Actor, err, "10362429")
			if again.Active || fatigue() != start+8 {
				t.Fatal("re-entry ignored missing tickets")
			}
			if fixture.id == 100005014 {
				grant(490043310, 1)
				packets, err = again.Handle(16, body)
				check(err)
				if len(packets) != 4 || !again.Active || quantity(490043310) != 1 || quantity(10362429) != 1 || fatigue() != start+16 {
					t.Fatal("pass did not waive only the ticket")
				}
			} else {
				// A complete first group cannot be consumed if the second is
				// short. Once supplied, use listed replacements before the base.
				grant(10421494, 3)
				_, err = again.Handle(16, body)
				checkOrderNotice(t, s.Actor, err, "10362429", "还缺 749 个")
				if quantity(10421494) != 3 || quantity(10362429) != 1 || fatigue() != start+8 {
					t.Fatal("partial payment on a refused second run")
				}
				grant(490037503, 750)
				packets, err = again.Handle(16, body)
				check(err)
				if len(packets) != 6 || !again.Active || quantity(10421494) != 0 || quantity(490037503) != 0 ||
					quantity(10362429) != 1 || fatigue() != start+16 {
					t.Fatal("replacement materials were not charged in source order")
				}
			}
		})
	}
}

func verifyOrderClear(t *testing.T, s *tutorial.Session, boss uint16) {
	t.Helper()
	handle := func(cmd uint16, body []byte, ids ...uint16) []tutorial.Packet {
		t.Helper()
		packets, err := s.Handle(cmd, body)
		if err != nil {
			t.Fatalf("CMD%d: %v", cmd, err)
		}
		var got []uint16
		for _, p := range packets {
			got = append(got, p.ID)
		}
		if !slices.Equal(got, ids) {
			t.Fatalf("CMD%d replies %v, want %v", cmd, got, ids)
		}
		return packets
	}
	handle(37, make([]byte, 16), 37, 3, 30)
	death := make([]byte, 64)
	binary.LittleEndian.PutUint16(death[4:], s.Actor)
	for _, m := range s.Room.Monsters {
		if m.Rank == 3 {
			continue
		}
		binary.LittleEndian.PutUint32(death, 4096+m.Row)
		handle(39, death, 39, 38)
	}
	if _, err := s.Handle(46, make([]byte, 64)); err == nil {
		t.Fatal("settled before boss death")
	}
	confirm := make([]byte, 48)
	binary.LittleEndian.PutUint16(confirm, s.Actor)
	binary.LittleEndian.PutUint16(confirm[2:], boss)
	late, err := hex.DecodeString("01000b10000000003a0000000091000000398c900000000000600cbf00600cbf001400340018000000000000000000ffffffff0000000000")
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint16(late, s.Actor)
	binary.LittleEndian.PutUint16(late[2:], boss)
	if _, err := s.Handle(117, late); err == nil {
		t.Fatal("extended confirmation before verified death")
	}
	handle(117, confirm)
	binary.LittleEndian.PutUint32(death, uint32(boss))
	handle(39, death, 39, 38, 115, 31)
	handle(39, death, 39)
	if !s.Completed || s.BossTarget != boss {
		t.Fatal("ranked boss did not complete the dungeon")
	}
	handle(117, late, 115)
	bad := bytes.Clone(late)
	binary.LittleEndian.PutUint16(bad, s.Actor+1)
	if _, err := s.Handle(117, bad); err == nil {
		t.Fatal("accepted foreign actor")
	}
	bad = bytes.Clone(late)
	binary.LittleEndian.PutUint16(bad[2:], boss+999)
	if _, err := s.Handle(117, bad); err == nil {
		t.Fatal("accepted unknown target")
	}
	result := handle(46, make([]byte, 64), 34, 37, 35)
	repeat := handle(46, make([]byte, 64), 34, 37, 35)
	if !reflect.DeepEqual(result, repeat) || binary.LittleEndian.Uint32(result[2].Body) != 0 || s.CardGold != 0 || s.CardTemplate != 0 {
		t.Fatal("unexpected clear reward or non-idempotent settlement")
	}
	handle(69, nil, 69)
	handle(70, nil, 70)
	handle(71, []byte{0, 0}, 71)
	handle(72, []byte{1, 2, 1}, 72)
}

// The real 56-byte C117 was captured after the boss death/clear notices in
// map 100016614. Exercise exactly that authoritative state and rejects.
func TestOrderLateCapturedBossCheck(t *testing.T) {
	_, _, ds := orderCatalogFixture(t)
	i := slices.IndexFunc(ds.Dungeons, func(d catalog.Dungeon) bool { return d.ID == 100005014 && d.MazeIndex == 0 })
	if i < 0 {
		t.Fatal("missing true captured maze")
	}
	d := ds.Dungeons[i]
	b, err := hex.DecodeString("01000b10000000003a0000000091000000398c900000000000600cbf00600cbf001400340018000000000000000000ffffffff0000000000")
	if err != nil || len(b) != 56 {
		t.Fatal(len(b), err)
	}
	s := tutorial.Session{Dungeon: d, Room: d.Rooms[0], Actor: 1, Active: true, Loaded: true, Normal: true, Order: &catalog.OrderLootRoll{}, Dead: map[uint16]bool{}}
	if _, err = s.Handle(117, b); err == nil {
		t.Fatal("accepted before clear")
	}
	s.Completed = true
	if _, err = s.Handle(117, b); err == nil {
		t.Fatal("accepted without actual boss death")
	}
	s.Dead[4107] = true
	for j := 0; j < 2; j++ {
		p, err := s.Handle(117, b)
		if err != nil || len(p) != 1 || p[0].ID != 115 || p[0].Name != "boss_check_replayed" {
			t.Fatal(p, err)
		}
	}
	if !s.Completed || s.BossTarget != 4107 || len(s.ResultPackets) != 0 {
		t.Fatal("late acknowledgement changed settlement")
	}
	bad := bytes.Clone(b)
	binary.LittleEndian.PutUint16(bad, 2)
	if _, err = s.Handle(117, bad); err == nil {
		t.Fatal("accepted foreign actor")
	}
	bad = bytes.Clone(b)
	binary.LittleEndian.PutUint16(bad[2:], 4106)
	s.Dead[4106] = true
	if _, err = s.Handle(117, bad); err == nil {
		t.Fatal("accepted different dead monster")
	}
}
