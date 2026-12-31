package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"dnflocal/internal/tutorial"
	"golang.org/x/text/encoding/simplifiedchinese"
)

// Exercise the same login, chat, mail and booster paths against an independent
// temporary copy. An optional source must be a checkpointed SQLite snapshot.
func TestLocalActivitySessionSnapshot(t *testing.T) {
	testActivitySessionSnapshot(t, false)
}

func TestLocalActivitySession567Snapshot(t *testing.T) {
	if os.Getenv("DNF_TEST_567_CACHE") == "" {
		t.Skip("requires 56.7.15 activity export")
	}
	testActivitySessionSnapshot(t, true)
}

func testActivitySessionSnapshot(t *testing.T, newer bool) {
	snapshot := os.Getenv("DNF_TEST_ACTIVITY_SNAPSHOT")
	basePath := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if snapshot == "" || basePath == "" {
		t.Skip("set DNF_TEST_ACTIVITY_SNAPSHOT to an offline CN character snapshot")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	bytes, err := os.ReadFile(snapshot)
	check(err)
	path := filepath.Join(t.TempDir(), "characters.sqlite")
	check(os.WriteFile(path, bytes, 0600))
	store, err := characters.Open(path)
	check(err)
	defer store.Close()
	ctx := t.Context()
	check(store.OpenGameplay(ctx))
	check(store.OpenQuestsAndWallets(ctx))
	check(store.OpenMail(ctx))
	roles, err := store.List(ctx)
	check(err)
	var r characters.Role
	for _, row := range roles {
		if row.Level > r.Level {
			r = row
		}
	}
	if r.Level < 115 {
		t.Fatal("snapshot needs a level 115 character")
	}
	dir := filepath.Dir(basePath)
	open := func(path string) *pvf.Archive {
		a, e := pvf.OpenScriptCache(path)
		check(e)
		a.SetPermanentItems(true)
		t.Cleanup(func() { a.Close() })
		return a
	}
	base := open(basePath)
	d := open(filepath.Join(dir, "local-activities-56515.db"))
	plan, err := localActivityCalendar(base, d)
	check(err)
	plan.attendance, err = loadLocalAttendance(basePath)
	check(err)
	tickets, err := catalog.ImportUpgradeTicketCatalog(base)
	check(err)
	eq, err := catalog.NewPVFEquipmentLookup(base)
	check(err)
	g := catalog.Gameplay{Items: map[uint32]catalog.Item{}}
	plan.boxes, err = catalog.BindLocalActivityItems(d, &g, tickets, eq)
	check(err)
	check(plan.miracle.BindBoxes(plan.boxes))
	if newer {
		cache := open(filepath.Join(dir, "events-56715.db"))
		check(plan.install567(cache, &g, tickets))
		checkProfile567(t, plan, tickets)
	}
	road, err := loadRoadBattle(open(filepath.Join(dir, "primeval-56515.db")), &g)
	check(err)
	check(store.EnableRoadSearch(road))
	var ses activitySession
	var packets []uint16
	send := func(k byte, id uint16, b []byte) error {
		if len(b) == 0 {
			return fmt.Errorf("empty %d", id)
		}
		packets = append(packets, id)
		return nil
	}
	log := func(row map[string]any) {
		if row["error"] != nil {
			t.Errorf("activity error: %v", row)
		}
	}
	login := func() { ses.login(plan, store, r, 22, road, send, log) }
	unread := func() []characters.CNMail { m, e := store.PendingCNMail(ctx, r.ID, true); check(e); return m }
	count := func(id uint32) int {
		n := 0
		for _, m := range unread() {
			if m.Attachment.Template == id {
				n++
			}
		}
		return n
	}
	login()
	if !slices.Equal(packets, []uint16{1294, 1379, 1753, 1775}) {
		t.Log("login packets", packets)
		for _, op := range []uint16{1294, 1379, 1753, 1775} {
			if !slices.Contains(packets, op) {
				t.Fatalf("missing login notification %d", op)
			}
		}
	}
	before := len(unread())
	login()
	if before != len(unread()) {
		t.Fatal("duplicate login award")
	}
	cmdAt := func(text string, at time.Time) {
		raw, e := simplifiedchinese.GBK.NewEncoder().String(text)
		check(e)
		b := make([]byte, (11+len(raw)+15)&^15)
		binary.LittleEndian.PutUint16(b[1:], uint16(r.ID))
		binary.LittleEndian.PutUint32(b[7:], uint32(len(raw)))
		copy(b[11:], raw)
		packets = nil
		ok, e := ses.handle(17, b, 19, at)
		check(e)
		if !ok || !slices.Contains(packets, 12) {
			t.Fatal(text, packets)
		}
	}
	cmd := func(text string) { cmdAt(text, time.Now()) }
	if newer {
		for _, q := range []string{"新年", "周末", "罗米奥", "争霸赛", "登仙录", "倒计时"} {
			cmd(q)
		}
		first := time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)
		initial := count(490044727)
		cmdAt("2027", first)
		cmdAt("2027", first)
		if count(490044727) != initial+1 {
			t.Fatal("new year chat must pay exactly once on day 1")
		}
		ses.claimAscension567(base.Snapshot().Checksum)
		if count(490044794) != 0 {
			t.Fatal("unearned ascension reward")
		}
	}
	for _, q := range []string{"活动", "在线", "签到", "周签", "乐团", "太初", "彩莲", "嘉年华", "嘉年华 周常", "探索笔记", "米拉蔻 2", "每周挑战", "冒险小惊喜"} {
		cmd(q)
	}
	other := make([]byte, 16)
	binary.LittleEndian.PutUint32(other, 4171)
	if handled, e := ses.handle(681, other, 1, time.Now()); handled || e != nil {
		t.Fatal("destiny command intercepted")
	}
	for i := 0; i < 2; i++ {
		dungeon := &tutorial.Session{Normal: true, Completed: true, Role: r.ID, Run: fmt.Sprintf("confirmed-test-%d", i), Dungeon: catalog.Dungeon{ID: catalog.PrimevalRoadDungeonID, MinimumLevel: 115}, FatigueUsed: 8}
		for j := 0; j < 2; j++ {
			ses.ordinary(r, dungeon, false, 0)
		}
		if i == 0 {
			before = count(490044423)
			cmd("彩莲 1 3")
			if count(490044423) != before {
				t.Fatal("one clear counted twice")
			}
		}
	}
	cmd("彩莲 1 3")
	cmd("彩莲 1 3")
	if count(490044423) != before+1 {
		t.Fatal("incorrect attendance payout")
	}
	cmd("DNFU 嘉年华，我们明年见！")
	cmd("DNFU 嘉年华，我们明年见！")
	if count(490044387) != 1 {
		t.Fatal("missing or duplicate carnival title")
	}
	ses.login(plan, store, r, 8, road, send, log)
	ses.login(plan, store, r, 137, road, send, log)
	login()
	if newer {
		if count(490041771) != 0 {
			t.Fatal("retired April login gift")
		}
		if count(490044318) != 0 {
			t.Fatal("56.7.15 still pays the retired 2666 PvP reward")
		}
		ses.stop()
		return
	}
	if count(490044318) != 1 || count(490041771) != 1 {
		t.Fatal("incorrect arena or surprise login awards")
	}
	for _, id := range []uint32{490044423, 490044387, 490044318} {
		var letter uint64
		for _, m := range unread() {
			if m.Attachment.Template == id {
				letter = m.ID
			}
		}
		check(store.ClaimCNMail(ctx, r.ID, []uint64{letter}, true))
		items, e := store.Items(ctx, r.ID)
		check(e)
		var granted []characters.BoosterGranted
		for _, it := range items {
			if it.Space == 0 && it.Template == id {
				_, granted, e = openActivityBox(store, r, it.Slot, 1, plan.boxes[id], tickets)
				check(e)
				break
			}
		}
		if id == 490044423 && len(granted) != 2 || id == 490044387 && (len(granted) != 1 || granted[0].Template != 400331131) {
			t.Fatal(id, granted)
		}
		if id == 490044318 && (len(granted) != 1 || granted[0].Template != 2 || granted[0].Count != 20) {
			t.Fatal("missing duel medals", granted)
		}
	}
	ses.stop()
}
