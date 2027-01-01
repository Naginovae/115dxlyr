package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
)

func checkOrderError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func orderReplies(t *testing.T, s *tutorial.Session, cmd uint16, body []byte, want ...uint16) []tutorial.Packet {
	t.Helper()
	packets, err := s.Handle(cmd, body)
	if err != nil {
		t.Fatalf("CMD%d: %v", cmd, err)
	}
	var ids []uint16
	for _, p := range packets {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("CMD%d replies %v, want %v", cmd, ids, want)
	}
	return packets
}

func orderInventory(t *testing.T, s *tutorial.Session) map[uint32]uint32 {
	t.Helper()
	items, err := s.Store.Items(t.Context(), s.Role)
	checkOrderError(t, err)
	counts := map[uint32]uint32{}
	for _, item := range items {
		counts[item.Template] += max(1, item.Quantity)
	}
	return counts
}

func claimOrderRecovery(t *testing.T, town *world.Session, m characters.Mail, template, count uint32) {
	t.Helper()
	if len(m.Assets.Items) != 1 || m.Assets.Items[0].Template != template || m.Assets.Items[0].Count != count {
		t.Fatal("wrong mail attachment")
	}
	request := func(id uint16, b []byte) []entryPacket {
		t.Helper()
		packets, err := mailboxCNPackets(t.Context(), town.Store, town.Role, id, b)
		checkOrderError(t, err)
		return packets
	}
	open := request(96, make([]byte, 16))
	if len(open) != 2 || open[0].ID != 97 || open[1].ID != 96 || !bytes.Contains(open[0].Body, binary.LittleEndian.AppendUint64(nil, m.ID)) {
		t.Fatal("uncollected drop missing in mailbox")
	}
	claim := make([]byte, 16)
	claim[1] = 1
	binary.LittleEndian.PutUint64(claim[5:], m.ID)
	first := request(95, claim)
	if len(first) != 4 || first[0].ID != 13 || first[1].ID != 95 || first[2].ID != 98 || first[3].ID != 99 ||
		!bytes.Equal(first[2].Body, gamewire.CNMailRemove([]uint64{m.ID})) {
		t.Fatal("missing mailbox pickup or removal")
	}
	if repeat := request(95, claim); len(repeat) != 2 || repeat[0].ID != 95 || !bytes.Equal(repeat[0].Body, gamewire.CNMailFailure(21)) {
		t.Fatal("accepted a repeat mail claim")
	}
}

// Compare wire objects and persisted quantities with the original roll, even
// when the same equipment template was drawn more than once.
func clearOrderRun(t *testing.T, s *tutorial.Session, name string, base uint32, leaveOne bool, blocked bool) map[uint32]uint32 {
	t.Helper()
	state := uint16(0)
	if s.Dungeon.ID == 100005014 {
		state = 2830
	}
	prior, err := s.Store.LoadOrderOmen(t.Context(), s.Role)
	checkOrderError(t, err)
	var load []tutorial.Packet
	if state == 0 {
		// Boundary keeps its N2853 entry grades. The incompatible legacy
		// state/counter/grade trio must not be emitted during loading.
		load = orderReplies(t, s, 37, make([]byte, 16), 37, 3, 30)
	} else {
		load = orderReplies(t, s, 37, make([]byte, 16), 37, 3, state, state+1, state+2, 30)
		if len(load[2].Body) != 69 || load[2].Body[68] != 0 ||
			(os.Getenv("DNF_NATIVE_ABYSS_567") == "1" && binary.LittleEndian.Uint32(load[3].Body[16:]) != prior.Clears+1) ||
			!bytes.Equal(load[4].Body, gamewire.OrderAbyssGrade(s.Order.PrimerGrade, s.Order.OathGrade)) {
			t.Fatal("load did not publish the prepared grades")
		}
	}
	rewards := slices.Clone(s.Order.Rewards)
	if len(rewards) == 0 {
		t.Fatalf("unexpected roll for dungeon %d: %+v", s.Dungeon.ID, rewards)
	}
	before := orderInventory(t, s)
	death := make([]byte, 64)
	binary.LittleEndian.PutUint16(death[4:], s.Actor)
	var boss uint16
	for _, m := range s.Room.Monsters {
		if m.Rank == 3 {
			boss = uint16(4096 + m.Row)
			continue
		}
		binary.LittleEndian.PutUint32(death, 4096+m.Row)
		p := orderReplies(t, s, 39, death, 39, 38)
		if binary.LittleEndian.Uint16(p[1].Body[2:]) != 0 || len(s.Drops) != 0 {
			t.Fatal("non-boss paid a reward")
		}
	}
	if _, err := s.Handle(46, make([]byte, 64)); err == nil {
		t.Fatal("settlement before the boss")
	}
	confirm := make([]byte, 48)
	binary.LittleEndian.PutUint16(confirm, s.Actor)
	binary.LittleEndian.PutUint16(confirm[2:], boss)
	orderReplies(t, s, 117, confirm)
	binary.LittleEndian.PutUint32(death, uint32(boss))
	if leaveOne {
		// An uncredited last hit must not lose the player's boss loot.
		binary.LittleEndian.PutUint16(death[2:], 0x1234)
		binary.LittleEndian.PutUint16(death[4:], 0xffff)
	}
	killIDs := []uint16{39, 38, 115, 31}
	if state != 0 {
		killIDs = []uint16{39, 38, 115, state, 31}
	}
	native := state == 2830 && os.Getenv("DNF_NATIVE_ABYSS_567") == "1"
	var afterHeld [4]uint32
	if native {
		for i := range afterHeld {
			afterHeld[i] = binary.LittleEndian.Uint32(load[2].Body[4*i:])
		}
	}
	couponGrant := native && prior.Held != [4]uint32{} && afterHeld == [4]uint32{}
	if couponGrant {
		killIDs = []uint16{39, 38, 14, 115, state, 31}
	}
	kill := orderReplies(t, s, 39, death, killIDs...)
	clearPacket := kill[len(kill)-2]
	orderReplies(t, s, 39, death, 39)
	wire := kill[1].Body
	if !s.Completed || (state != 0 && (len(clearPacket.Body) != 69 || clearPacket.Body[68] != 1)) ||
		len(s.Drops) != len(rewards) || len(wire) != 9+224*len(rewards) ||
		binary.LittleEndian.Uint16(wire) != boss || int(binary.LittleEndian.Uint16(wire[2:])) != len(rewards) ||
		!couponGrant && !maps.Equal(before, orderInventory(t, s)) {
		t.Fatal("boss drops or clear state incorrect")
	}
	if state == 2830 && os.Getenv("DNF_NATIVE_ABYSS_567") == "1" {
		after, err := s.Store.LoadOrderOmen(t.Context(), s.Role)
		checkOrderError(t, err)
		if after.Clears != prior.Clears+1 || !bytes.Equal(clearPacket.Body, gamewire.OrderOmenState(after.Held, true)) {
			t.Fatal("omen not committed")
		}
	}
	expected := maps.Clone(before)
	if couponGrant {
		for _, id := range prior.Held {
			if id != 0 {
				expected[id]++
			}
		}
	}
	for i, r := range rewards {
		record := wire[4+i*224:]
		key := binary.LittleEndian.Uint32(record)
		drop := s.Drops[key]
		if !drop.Order || drop.Collected || drop.Template != r.Item || drop.Count != r.Count ||
			binary.LittleEndian.Uint32(record[6:]) != r.Item || binary.LittleEndian.Uint16(record[222:]) != s.Actor ||
			s.Gameplay.Items[r.Item].Stackable && binary.LittleEndian.Uint32(record[10:]) != r.Count {
			t.Fatalf("invalid scene drop %d: %+v want %+v", key, drop, r)
		}
		expected[r.Item] += r.Count
		if leaveOne && i == 0 {
			continue
		}
		pickup := make([]byte, 24)
		binary.LittleEndian.PutUint32(pickup, key)
		orderReplies(t, s, 43, pickup, 39, 43, 14)
		orderReplies(t, s, 43, pickup, 39, 43)
	}
	result := orderReplies(t, s, 46, make([]byte, 64), 34, 35, 37, 1363, 364)
	repeat := orderReplies(t, s, 46, make([]byte, 64), 34, 35, 37, 1363, 364)
	text, err := gamewire.OrderSettlementName(name)
	checkOrderError(t, err)
	var ordinary uint32
	for _, m := range s.Room.Monsters {
		if m.Rank != 3 && (m.Rank < 5 || m.Rank > 9) {
			ordinary++
		}
	}
	if !reflect.DeepEqual(result, repeat) || !bytes.Equal(result[1].Body, gamewire.OrderClearReward(ordinary, 1)) || !bytes.Equal(result[3].Body, text) {
		t.Fatal("unstable or awarding result response")
	}
	if leaveOne {
		orderReplies(t, s, 71, make([]byte, 8), 71)
	}
	for range 2 {
		orderReplies(t, s, 69, nil, 69)
		if blocked {
			orderReplies(t, s, 70, nil, 70, 488)
		} else {
			orderReplies(t, s, 70, nil, 70, 261, 261)
		}
		orderReplies(t, s, 71, []byte{0, 0}, 71)
	}
	auto, err := s.Settlement(1426, nil)
	checkOrderError(t, err)
	if len(auto) != 1 || auto[0].ID != 71 || !bytes.Equal(auto[0].Body, gamewire.OrderCardAck(71)) {
		t.Fatal("unexpected auto-card acknowledgement")
	}
	picked := maps.Clone(expected)
	if leaveOne {
		first := rewards[0]
		if picked[first.Item] == first.Count {
			delete(picked, first.Item)
		} else {
			picked[first.Item] -= first.Count
		}
	}
	if !maps.Equal(picked, orderInventory(t, s)) {
		t.Fatal("pickup or settlement changed the rolled quantities")
	}
	return expected
}

// Only the checkpoint bytes are read. Each route gets an independent database,
// including the mail, fatigue and loot receipt tables.
func TestOrderResultCheckpoint(t *testing.T) {
	save := os.Getenv("DNF_TEST_ORDER_SAVE")
	if save == "" {
		t.Skip("requires the pre-entry checkpoint")
	}
	original, err := os.ReadFile(save)
	checkOrderError(t, err)
	dir, a, ds := orderCatalogFixture(t)
	file := func(name string) string { return filepath.Join(dir, name) }
	g, err := catalog.LoadGameplay(file("gameplay.json"), ds.Source.Checksum)
	checkOrderError(t, err)
	ds, pending, err := g.ImportDungeonGameplay(a, ds)
	checkOrderError(t, err)
	if len(ds.Dungeons) != 6 || len(pending) > 0 {
		t.Fatalf("incomplete order dungeon catalog: %v", pending)
	}
	pool, err := catalog.ImportOrderLoot(a, &g, os.Getenv("DNF_NATIVE_ABYSS_567") == "1")
	checkOrderError(t, err)
	qc, err := catalog.LoadQuests(file("quests.json"))
	checkOrderError(t, err)
	lookup, err := catalog.NewPVFEquipmentLookup(a)
	checkOrderError(t, err)
	oldPermanent, oldFame := permanentItems, fameByTemplate
	permanentItems = true
	fameByTemplate = func(id uint32) (uint32, error) { return g.EquipmentFame(id, lookup) }
	defer func() { permanentItems, fameByTemplate = oldPermanent, oldFame }()
	names, err := sql.Open("sqlite", "file:"+filepath.ToSlash(file("items.db"))+"?mode=ro&immutable=1")
	checkOrderError(t, err)
	defer names.Close()

	for _, tc := range []struct {
		name           string
		id, roll, base uint32
		maze, option   byte
	}{
		{"retry", 100005014, 0, 2, 0, 0},
		{"crossing", 100005014, 992857, 2, 1, 5},
		{"gate", 100005067, 0, 12, 0, 1},
		{"direct-crossing", 100005068, 0, 24, 0, 5},
		{"town-mail", 100005068, 990000, 24, 1, 2},
		{"no-ticket", 100005068, 999143, 24, 2, 0},
		{"no-fatigue", 100005014, 0, 2, 0, 5},
		{"balance-changed", 100005067, 0, 12, 0, 5},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			check := func(err error) { t.Helper(); checkOrderError(t, err) }
			path := filepath.Join(t.TempDir(), "order.sqlite")
			check(os.WriteFile(path, original, 0600))
			db, err := characters.Open(path)
			check(err)
			defer db.Close()
			check(db.OpenGameplay(ctx))
			check(db.OpenWorld(ctx))
			check(db.OpenQuestsAndWallets(ctx))
			check(db.OpenMail(ctx))
			roles, err := db.List(ctx)
			check(err)
			i := slices.IndexFunc(roles, func(r characters.Role) bool { return r.ID == 2 })
			if i < 0 || roles[i].Level != 115 {
				t.Fatal("missing checkpoint character")
			}
			role := roles[i]
			pos, err := db.LoadPosition(ctx, role.ID, ds.Source.Checksum, characters.Position{})
			check(err)
			pos.Town, pos.Area = 241, 1 // fixture: enter from the actual gate in memory only
			town := &world.Session{Position: pos, Store: db, Role: role}
			q := &quest.Session{Store: db, Role: role, Catalog: &qc, Gameplay: &g, World: town}
			body, err := hex.DecodeString(orderEndkeeperRequest)
			check(err)
			binary.LittleEndian.PutUint32(body, tc.id)
			items, err := db.Items(ctx, role.ID)
			check(err)
			fame, _ := wornFame(items)
			d, err := chooseOrderMaze(ds, body, town, role.Level, fame, tc.roll)
			check(err)
			if d.MazeIndex != tc.maze {
				t.Fatalf("wrong layout %d", d.MazeIndex)
			}
			s, err := tutorial.NewQuestDungeon(d, uint16(role.ID))
			check(err)
			s.Store, s.Role, s.Gameplay, s.OnClear = db, role.ID, &g, q.ClearMap
			s.Run, s.OrderMail, s.EntryCosts = "order-result-"+tc.name, tc.name == "town-mail", orderEntryCosts(d, names)
			s.FatigueUsed, s.FatigueLimit, err = db.FatigueState(ctx, role.ID)
			check(err)
			if tc.name == "no-fatigue" {
				s.FatigueUsed, _, _, err = db.SpendFatigue(ctx, role.ID, "before-last-point", s.FatigueLimit-s.FatigueUsed-1)
				check(err)
			}
			check(s.PrepareOrder(pool, role.Name))
			xp, err := db.TotalExperience(ctx, role.ID)
			check(err)
			gold, err := db.Gold(ctx, role.ID)
			check(err)
			start := s.FatigueUsed
			for _, c := range d.EntryCosts {
				n := 2 * c.Count
				if tc.name == "no-ticket" && c.Item == 10362429 {
					n--
				}
				_, err := db.GrantBagItem(ctx, role.ID, fmt.Sprintf("test-%d", c.Item), c.Item, n, 1_000_000, "[material]")
				check(err)
			}
			startItems := orderInventory(t, s)
			enter, err := s.Handle(16, body)
			check(err)
			if !s.Active || s.Loaded || len(enter) < 4 || enter[0].ID != 16 || enter[len(enter)-1].ID != 29 {
				t.Fatal("entry failed")
			}
			if tc.id != 100005014 {
				p := enter[len(enter)-2]
				if p.ID != 2853 || !bytes.Equal(p.Body, gamewire.OrderBoundaryReward(s.Order.PrimerGrade, s.Order.OathGrade, s.Order.RewardBoostIndex)) {
					t.Fatal("missing boundary reward")
				}
			}
			if _, err := s.Handle(16, body); err == nil {
				t.Fatal("duplicate admission accepted")
			}
			var otherSpent uint16
			checkCost := func(runs uint16) {
				t.Helper()
				used, limit, err := db.FatigueState(ctx, role.ID)
				check(err)
				if used != min(start+8*runs+otherSpent, limit) {
					t.Fatalf("%d admissions consumed %d fatigue", runs, used-start)
				}
				got := orderInventory(t, s)
				for _, c := range d.EntryCosts {
					if startItems[c.Item]-got[c.Item] != c.Count*uint32(runs) {
						t.Fatalf("incorrect charge for %d after %d admissions", c.Item, runs)
					}
				}
			}
			checkCost(1)
			navigate := func(cmd uint16, b []byte) (orderTransition, error) {
				return orderResult(s, town, ds, pool, names, "test", cmd, b)
			}
			if _, err := navigate(72, []byte{1, 0, 1}); err == nil {
				t.Fatal("re-entry before load")
			}
			trailing, err := navigate(72, []byte{1, 3, 1})
			check(err)
			if len(trailing.packets) != 1 || !bytes.Equal(trailing.packets[0].Body, gamewire.OrderNavigation(3)) ||
				trailing.next != nil || trailing.town || trailing.gate || !s.Active || s.Loaded {
				t.Fatal("trailing confirmation disrupted the loading room")
			}
			checkCost(1)
			denied := tc.name == "no-ticket" || tc.name == "no-fatigue"
			expected := clearOrderRun(t, s, role.Name, tc.base, tc.option == 1 || tc.option == 2, denied)
			checkCost(1)
			mail, err := db.Mails(ctx, role.ID)
			check(err)
			cmd, req := uint16(72), []byte{1, tc.option, 1}
			if tc.option == 5 && !denied {
				if tc.name != "direct-crossing" {
					preview, err := navigate(cmd, req)
					check(err)
					if !s.Active || preview.next != nil || len(preview.packets) != 1 || !bytes.Equal(preview.packets[0].Body, gamewire.OrderNavigation(5)) {
						t.Fatal("confirmation started a new run")
					}
					checkCost(1)
				}
				cmd, req = 2062, make([]byte, 48)
				req[0] = 0xfe
				binary.LittleEndian.PutUint32(req[1:], tc.id)
				if tc.name == "balance-changed" {
					// The confirmation prompt cannot reserve entry. The actual
					// crossing must re-check the balance and leave both tickets.
					otherSpent = s.FatigueLimit - s.FatigueUsed
					_, _, _, err = db.SpendFatigue(ctx, s.Role, "after-preview", otherSpent)
					check(err)
					denied = true
				}
			}
			out, err := navigate(cmd, req)
			check(err)
			if _, err := navigate(cmd, req); err == nil || s.Active {
				t.Fatal("old result could trigger another transition")
			}
			packet := func(id uint16) []byte {
				t.Helper()
				for _, p := range out.packets {
					if p.ID == id {
						return p.Body
					}
				}
				t.Fatalf("missing reply %d", id)
				return nil
			}
			if out.next != nil {
				if denied || tc.option != 0 && tc.option != 5 || out.town || out.gate || !out.next.Active || out.next.Loaded || out.next.Run == s.Run || out.next.Order == nil || out.next.Dungeon.ID != d.ID {
					t.Fatal("invalid re-entry")
				}
				checkCost(2)
				packet(28)
				packet(29)
				if packet(cmd)[0] != 1 {
					t.Fatal("re-entry was not acknowledged")
				}
				for _, c := range d.EntryCosts {
					expected[c.Item] -= c.Count
					if expected[c.Item] == 0 {
						delete(expected, c.Item)
					}
				}
				if !maps.Equal(expected, orderInventory(t, s)) {
					t.Fatal("unexpected reward on retry")
				}
				expected = clearOrderRun(t, out.next, role.Name, tc.base, false, true)
			} else {
				if out.gate != (tc.option == 1) || out.town != (tc.option == 2 || denied) || !out.gate && !out.town {
					t.Fatal("wrong exit destination")
				}
				checkCost(1)
				packet(23)
				packet(24)
				used, limit, err := db.FatigueState(ctx, role.ID)
				check(err)
				if !bytes.Equal(packet(36), gamewire.FatigueState(used, limit)) {
					t.Fatal("exit sent stale fatigue balance")
				}
				if denied {
					err := db.CheckDungeonEntry(ctx, role.ID, d.EntryFatigue, s.EntryCosts)
					if err == nil || !bytes.Equal(packet(488), orderMessage(err.Error()).Body) {
						t.Fatal("missing admission failure notice")
					}
				}
				if out.gate && !bytes.Equal(packet(27), gamewire.OrderGateSelection()) {
					t.Fatal("missing selector")
				}
				if s.OrderMail {
					after, err := db.Mails(ctx, role.ID)
					check(err)
					if len(after) != len(mail)+1 || maps.Equal(expected, orderInventory(t, s)) {
						t.Fatal("missing or duplicated mail delivery")
					}
					claimOrderRecovery(t, town, after[len(mail)], s.Order.Rewards[0].Item, s.Order.Rewards[0].Count)
				}
			}
			sent, left, err := db.RecoverOrderDrops(ctx, role.ID, "")
			check(err)
			if sent != 0 || left != 0 || !maps.Equal(expected, orderInventory(t, s)) {
				t.Fatal("lost or duplicated rewards")
			}
			afterXP, err := db.TotalExperience(ctx, role.ID)
			check(err)
			afterGold, err := db.Gold(ctx, role.ID)
			check(err)
			if xp != afterXP || gold != afterGold {
				t.Fatal("unexpected gold or experience")
			}
		})
	}
}
