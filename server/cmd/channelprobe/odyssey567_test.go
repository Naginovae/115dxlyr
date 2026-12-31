package main

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"dnflocal/internal/quest"
	"dnflocal/internal/tutorial"
	"dnflocal/internal/world"
	"encoding/binary"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestOdyssey567Journey(t *testing.T) {
	dir, o := odyssey567Catalog(t)
	dir += "/"
	ok := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	a, e := pvf.OpenScriptCache(dir + "scripts-conquest.db")
	ok(e)
	defer a.Close()
	j, e := catalog.LoadOdysseyJournal567(a, o.Rules)
	ok(e)
	if len(j.Chapters) != 7 || len(j.Nodes) != 29 || j.MaxLevel != 115 {
		t.Fatal("journal")
	}
	ctx := t.Context()
	q, e := catalog.LoadQuests(dir + "quests.json")
	ok(e)
	src := q.Source.Checksum
	c, e := catalog.LoadStarter(dir+"starter.json", src)
	ok(e)
	g, e := catalog.LoadGameplay(dir+"gameplay.json", src)
	ok(e)
	w, e := catalog.LoadWorld(dir + "world.json")
	ok(e)
	db, e := characters.Open(filepath.Join(t.TempDir(), "role.sqlite"), characters.Policy{InitialFatigue: 156})
	ok(e)
	defer db.Close()
	ok(db.OpenGameplay(ctx))
	ok(db.OpenQuestsAndWallets(ctx))
	ok(db.OpenWorld(ctx))
	ok(db.OpenOdyssey567(ctx))
	ok(db.OpenLearnedSkills(ctx))
	ok(db.OpenMail(ctx))
	opts := []byte{0, 0, 0, 0, 255, 0, 3, 0, 2, 0, 0, 0}
	r, e := db.Create(ctx, "StreetTest", 1, opts)
	ok(e)
	_, e = db.EnsureInitial(ctx, r, c)
	ok(e)
	ok(db.EnsureInitialEquipment(ctx, r, c, g))
	_, e = o.GrantCreateReward(ctx, db, r.ID)
	ok(e)
	play := odysseyPlay567{store: db, runtime: &o, config: characters.OdysseyRules567{Rules: &o.Rules, Journal: j, Starter: &c, Quests: &q, Gameplay: &g}}
	if _, e := play.apply(ctx, &r, 100004934, false); e == nil {
		t.Fatal("clear before intro")
	}
	ack, e := db.TutorialArrival567(ctx, r.ID, &g, &characters.Position{Town: 38, Area: 2, X: 210, Y: 220})
	ok(e)
	if ack.Level != 2 {
		t.Fatal(ack)
	}
	st, e := play.apply(ctx, &r, 0, true)
	ok(e)
	if r.Level != 2 || st.Mail != 0 || r.Mode != characters.CharacterModeOdyssey {
		t.Fatal(r.Level, st.Mail, r.Mode)
	}
	packet, e := gamewire.OdysseyAccount567([]characters.Role{r}, time.Now())
	ok(e)
	if len(packet) != 1808 || packet[4] != 1 || packet[10] != 2 {
		t.Fatal("roster")
	}
	town := &world.Session{Role: r, Catalog: &w, Store: db, Position: characters.Position{Town: 38, Area: 2}}
	qs := &quest.Session{Role: r, World: town, Store: db, Catalog: &q, Gameplay: &g, Starter: &c}
	tryMove := func(node catalog.OdysseyNode567) error {
		pp, handled, e := play.move(town, gamewire.AreaChange{Town: node.Town, Area: node.Area, PreviousTown: town.Position.Town, PreviousArea: uint16(town.Position.Area), Flag: 5})
		if !handled || e == nil && len(pp) != 3 {
			t.Fatalf("bad travel packets for %d/%d", node.Town, node.Area)
		}
		return e
	}
	if tryMove(j.Nodes[1]) == nil {
		t.Fatal("skipped node")
	}
	o.Drops, e = catalog.LoadOdysseyDrops(a, &g)
	ok(e)
	var prev *tutorial.Session
	var totalGuides int

	var total int
	for i, n := range j.Nodes {
		if e := tryMove(n); e != nil {
			t.Fatalf("node %d %d/%d: %v", i, n.Town, n.Area, e)
		}

		if play.firstGate(town) != (i == 0) {
			t.Fatal("initial gate", i)
		}
		if err := town.Validate(town.Position); err != nil {
			t.Fatalf("node %d %d/%d invalid journal landing: %v", i, n.Town, n.Area, err)
		}
		if _, yes := w.Areas[catalog.AreaKey(n.Town, n.Area)]; !yes {
			t.Errorf("node %d missing %d/%d", i, n.Town, n.Area)
		}
		if _, match, open := j.Destination(n.Town, n.Area, play.done); !match || !open {
			t.Fatal("node locked", i)
		}
		for _, d := range n.Dungeons {
			if prev != nil {
				cross := make([]byte, 48)
				binary.LittleEndian.PutUint32(cross[1:], d)
				cross[5] = 2
				dest, e := play.next(prev, 2062, cross, r.Level)
				ok(e)
				if dest != d {
					t.Fatal("crossing")
				}
				if retry, err := play.next(prev, 72, []byte{1, 0, 1}, r.Level); err != nil || retry != prev.Dungeon.ID {
					t.Fatal("retry", err)
				}
			}
			req := make([]byte, 32)
			binary.LittleEndian.PutUint32(req, d)
			req[9], req[10] = 255, 255
			prev, e = play.scene(&r, qs, req, "journey")
			ok(e)
			prev.Active, prev.Completed, prev.ResultPackets = true, true, []tutorial.Packet{{ID: 35}}

			st, e = play.apply(ctx, &r, d, false)
			if e != nil {
				t.Fatalf("node %d dungeon %d lv%d: %v", i, d, r.Level, e)
			}
			total += st.Mail
			qs.Role.Level, town.Role.Level = r.Level, r.Level
			if r.Level == 35 || r.Level == 38 || r.Level == 70 || r.Level == 100 {
				_, e = play.apply(ctx, &r, 0, true)
				ok(e)
				qid := map[byte]uint16{35: 23116, 38: 23118, 70: 23119, 100: 23121}[r.Level]
				list, e := db.Quests(ctx, r.ID, src)
				ok(e)
				if !slices.Contains(qs.Available(list), uint32(qid)) {
					t.Fatal("unavailable guide", qid)
				}
				if (qid == 23116 || qid == 23119) && !slices.ContainsFunc(list, func(v characters.QuestState) bool { return v.ID == qid && v.Status == "accepted" && v.Remaining == 0 }) {
					t.Fatal("auto guide", qid)
				}
				cmd := make([]byte, 16)
				binary.LittleEndian.PutUint16(cmd[2:], qid)
				cmd[0] = 31
				_, e = qs.Handle(31, cmd)
				ok(e)
				cmd[0] = 34
				cmd[4], cmd[5] = 255, 255
				cmd[8], cmd[9] = 255, 255
				_, e = qs.Handle(34, cmd)
				ok(e)
				totalGuides++
			}
			if d == 100004934 && r.Level != 15 {
				t.Fatal("first clear", r.Level)
			}
			old := r.Level
			again, e := play.apply(ctx, &r, d, false)
			ok(e)
			if again.Mail != 0 || r.Level != old {
				t.Fatal("replayed clear")
			}
		}
		if r.Level < 115 {
			fresh, e := play.apply(ctx, &r, 0, true)
			ok(e)
			if fresh.Graduated || fresh.Mail != 0 {
				t.Fatal("wrong relogin reconciliation")
			}
		}
	}
	t.Logf("guide windows %d", totalGuides)
	if totalGuides != 4 {
		t.Fatal("incomplete Odyssey guide coverage")
	}
	journal, e := gamewire.OdysseyProgress567(play.done)
	ok(e)
	if len(play.done) != 50 || len(journal) != 280 || binary.LittleEndian.Uint32(journal[:4]) != 100004934 || r.Mode != characters.CharacterModeOdyssey || r.Level != 115 {
		t.Fatal(len(play.done), r.Mode, r.Level)
	}
	st, e = play.apply(ctx, &r, 0, true)
	ok(e)
	if !st.Graduated || r.Mode != 0 || r.Options[8] != 0 || r.Level != 115 {
		t.Fatal("graduation")
	}
	total += st.Mail
	graduated, e := db.OdysseyGraduated(ctx, r.ID)
	ok(e)
	if !graduated {
		t.Fatal("receipt")
	}
	if _, e = play.apply(ctx, &r, 0, true); e == nil {
		t.Fatal("duplicate graduation")
	}
	mails, e := db.PendingCNMail(ctx, r.ID, true)
	ok(e)
	flags, e := db.EquipmentSlotFlags(ctx, r.ID)
	ok(e)
	saved, e := db.List(ctx)
	ok(e)
	if len(saved) != 1 || saved[0].Mode != 0 || saved[0].ID != r.ID || r.Awakening != 3 || flags != (characters.SlotSupport|characters.SlotMagicStone|characters.SlotEarring) || len(mails) != total || total < 11 {
		t.Fatalf("stage=%d slots=%d mail=%d/%d", r.Awakening, flags, len(mails), total)
	}
	qs.Role, town.Role = r, r
	if _, e = qs.RefreshAfterStorySkip(); e != nil {
		t.Fatal(e)
	}
	seen := map[uint32]uint32{}
	for _, m := range mails {
		seen[m.Attachment.Template] += m.Attachment.Count
		ok(db.ClaimCNMail(ctx, r.ID, []uint64{m.ID}, true))
		if db.ClaimCNMail(ctx, r.ID, []uint64{m.ID}, true) == nil {
			t.Fatal("duplicate mail receipt")
		}
	}
	for _, id := range []uint32{10419348, 10419349, 10419350, 10420561} {
		if seen[id] != 1 {
			t.Fatalf("reward %d x%d", id, seen[id])
		}
	}
	// Journal gifts are unopened coin boxes, never bare currency.
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	ok(e)
	eq, e := catalog.NewPVFEquipmentLookup(a)
	ok(e)
	items, e := db.Items(ctx, r.ID)
	ok(e)
	for _, it := range items {
		if it.Template != 10419346 && it.Template != 10419347 && it.Template != 10420561 {
			continue
		}
		p := make([]byte, 8)
		binary.LittleEndian.PutUint16(p, it.Slot)
		binary.LittleEndian.PutUint32(p[2:], it.Quantity)
		_, _, e := openOdysseyBox(db, r, it.Template, p, tickets, eq, true)
		ok(e)
	}
	items, e = db.Items(ctx, r.ID)
	ok(e)
	coins := map[uint32]uint32{}
	for _, it := range items {
		coins[it.Template] += it.Quantity
	}
	if seen[10417791] != 0 || coins[catalog.OdysseySilver567] != 30 || coins[catalog.OdysseyGold567] != 30 || coins[10420562] != 1 || coins[10420563] != 1 {
		t.Fatalf("incorrect currencies or duplicate box %v", seen)
	}
	if ok, e := db.OdysseyShopEligible567(ctx, r.ID); e != nil || !ok {
		t.Fatal("lost shop after graduation", e)
	}
	t.Logf("claimed rewards %v", seen)
	// Old local builds persisted the XP key and bag receipt without a journal.
	legacy, e := db.Create(ctx, "LegacyTest", 1, opts)
	ok(e)
	_, e = db.EnsureInitial(ctx, legacy, c)
	ok(e)
	intro, e := db.FinishTutorial(ctx, legacy.ID, &g, characters.Position{Town: 38, Area: 2, X: 210, Y: 220})
	ok(e)
	if intro.Level != 1 {
		t.Fatal("legacy reproduction requires level one")
	}
	intro, e = db.TutorialArrival567(ctx, legacy.ID, &g, nil)
	ok(e)
	if intro.Level != 2 {
		t.Fatal("intro restoration failed")
	}
	_, e = o.GrantCreateReward(ctx, db, legacy.ID)
	ok(e)
	level, _, e := o.Advance(ctx, db, g, legacy.ID, 100004934, 2)
	ok(e)
	restored, e := play.apply(ctx, &legacy, 0, true)
	ok(e)
	if level != 15 || legacy.Level != 15 || !slices.Equal(restored.Completed, []uint32{100004934}) || restored.Mail != 0 {
		t.Fatalf("legacy journal %#v", restored.Completed)
	}
	if _, e = play.apply(ctx, &legacy, j.Nodes[len(j.Nodes)-1].Dungeons[0], false); e == nil {
		t.Fatal("skipped to cap")
	}
	if !tutorialArrived567(1, []byte{31}) || tutorialArrived567(1, []byte{66}) || tutorialArrived567(1, nil) {
		t.Fatal("skip flag scope")
	}
	t.Logf("Lv%d, awakening %d, slots %d, clears %d, mail %d", r.Level, r.Awakening, flags, len(st.Completed), total)
}
