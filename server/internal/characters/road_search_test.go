package characters

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
)

func testRoadSearch(t *testing.T) (*Store, int64, *catalog.PrimevalRoad) {
	t.Helper()
	name := os.Getenv("DNF_TEST_565_CACHE")
	if name == "" {
		t.Skip("set DNF_TEST_565_CACHE for CN road search rewards")
	}
	archive, err := pvf.OpenInspectionCache(name)
	if err != nil {
		t.Fatal(err)
	}
	archive.SetPermanentItems(true)
	loot, err := catalog.ImportPrimevalRoadLoot(archive)
	archive.Close()
	if err != nil {
		t.Fatal(err)
	}
	road := &catalog.PrimevalRoad{Loot: loot}
	s, id := dungeonEntryStore(t, 6300)
	if err = s.EnableRoadSearch(road); err != nil {
		t.Fatal(err)
	}
	return s, id, road
}

func TestRoadSearchMissions(t *testing.T) {
	ctx := t.Context()
	s, id, road := testRoadSearch(t)
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 29, 21, 59, 59, 0, time.UTC)
	next := now.Add(time.Second)
	alt, err := s.Create(ctx, "Other", 0, make([]byte, 12))
	check(err)
	other, err := s.Create(ctx, "Another", 0, make([]byte, 12))
	check(err)
	_, err = s.db.Exec("UPDATE characters SET account='another-account' WHERE id=?", other.ID)
	check(err)
	login := func(role int64, at time.Time, want int) {
		t.Helper()
		n, err := s.RoadSearchLogin(ctx, role, road, at)
		if err != nil || n != want {
			t.Fatal("login", role, at, n, err)
		}
	}
	login(id, now, 1)
	login(id, now, 0)
	login(alt.ID, now, 0)
	login(other.ID, now, 1)
	login(alt.ID, next, 1)
	login(id, next, 0)
	login(id, now, 0)
	_, err = s.ChargeDungeonEntry(ctx, id, "zero", 0, nil)
	check(err)
	check(s.RoadSearchClear(ctx, id, "unpaid", road, now))
	check(s.RoadSearchClear(ctx, id, "zero", road, now))
	for n := range 601 {
		run := fmt.Sprintf("r-%d", n)
		at := now
		if n >= 5 {
			at = next
		}
		_, err = s.ChargeDungeonEntry(ctx, id, run, 8, nil)
		check(err)
		if n < 80 {
			boss := uint32(407005643 + n%2)
			check(s.RoadSearchKill(ctx, id, run, road, boss))
			check(s.RoadSearchKill(ctx, id, run, road, boss))
		}
		check(s.RoadSearchClear(ctx, id, run, road, at))
		check(s.RoadSearchClear(ctx, id, run, road, next))
	}
	status, err := s.RoadSearchStatus(ctx, alt.ID, next)
	check(err)
	for _, part := range []string{"5/5", "600/600", "依卡36/36", "血之兽36/36", "太初装备0/54"} {
		if !strings.Contains(status, part) {
			t.Fatal(status)
		}
	}
	status, err = s.RoadSearchStatus(ctx, other.ID, next)
	check(err)
	if !strings.Contains(status, "累计0/600") {
		t.Fatal(status)
	}
	mails, err := s.PendingCNMail(ctx, id, true)
	check(err)
	totals := map[uint32]uint32{}
	var ids []uint64
	for _, m := range mails {
		totals[m.Attachment.Template] += m.Attachment.Count
		ids = append(ids, m.ID)
	}
	if len(mails) != 43 || totals[490044321] != 5 || totals[490044370] != 1000 || totals[490044368] != 2 || totals[490044369] != 3 {
		t.Fatalf("wrong mail count %d or payout %v", len(mails), totals)
	}
	check(s.ClaimCNMail(ctx, id, ids, true))
	if err = s.ClaimCNMail(ctx, id, ids, true); err == nil {
		t.Fatal("double claim")
	}
	check(s.RoadSearchClear(ctx, id, "r-600", road, next))
	login(id, next, 0)
	if m, err := s.PendingCNMail(ctx, id, true); err != nil || len(m) != 0 {
		t.Fatal("replayed after collection", m, err)
	}
}

func TestRoadSearchLootRollbackAndRecovery(t *testing.T) {
	s, id, road := testRoadSearch(t)
	ctx := t.Context()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var gear, ordinary MailAttachment
	for template, item := range road.Loot.Items {
		if item.Stackable || item.Kind != "[weapon]" {
			continue
		}
		a := MailAttachment{Equipment: true, Template: template, Count: 1, Durability: item.Durability, Kind: item.Kind}
		if road.Loot.SearchEquipment(template) {
			gear = a
		} else {
			ordinary = a
		}
	}
	if gear.Template == 0 || ordinary.Template == 0 {
		t.Fatal("incomplete road weapons")
	}
	assert := func(n int) {
		t.Helper()
		status, err := s.RoadSearchStatus(ctx, id, time.Now())
		if err != nil || !strings.Contains(status, fmt.Sprintf("太初装备%d/54", n)) {
			t.Fatal(n, status, err)
		}
	}
	check(s.RecordOrderDrops(ctx, id, "other", 8192, []MailAttachment{gear}))
	_, err := s.CollectOrderDrop(ctx, id, "other", 8192)
	check(err)
	check(s.RecordOrderDrops(ctx, id, "road", 8192, []MailAttachment{ordinary, gear, gear, gear}, road))
	_, err = s.CollectOrderDrop(ctx, id, "road", 8192)
	check(err)
	assert(0)
	for n := range 2 {
		_, err = s.CollectOrderDrop(ctx, id, "road", 8193+uint32(n))
		check(err)
		if _, err = s.CollectOrderDrop(ctx, id, "road", 8193+uint32(n)); err == nil {
			t.Fatal("replayed pickup")
		}
	}
	assert(2)
	_, err = s.db.Exec("CREATE TRIGGER reject_road BEFORE INSERT ON mail_text_v106 WHEN NEW.sender_name='太初之路' BEGIN SELECT RAISE(ABORT,'full'); END")
	check(err)
	if _, err = s.CollectOrderDrop(ctx, id, "road", 8195); err == nil {
		t.Fatal("ignored failed third loot grant")
	}
	assert(2)
	if _, _, err = s.MailOrderDrops(ctx, id, "road"); err == nil {
		t.Fatal("ignored failed third recovery grant")
	}
	assert(2)
	if m, err := s.PendingCNMail(ctx, id, true); err != nil || len(m) != 0 {
		t.Fatal(m, err)
	}
	_, err = s.db.Exec("DROP TRIGGER reject_road")
	check(err)
	if n, left, err := s.MailOrderDrops(ctx, id, ""); err != nil || n != 1 || left != 0 {
		t.Fatal(n, left, err)
	}
	assert(3)
	m, err := s.PendingCNMail(ctx, id, true)
	if err != nil || len(m) != 2 || m[0].Attachment != gear || m[1].Attachment.Template != 490044370 || m[1].Attachment.Count != 50 {
		t.Fatal(m, err)
	}
	check(s.ClaimCNMail(ctx, id, []uint64{m[0].ID, m[1].ID}, true))
	if n, left, err := s.MailOrderDrops(ctx, id, ""); err != nil || n != 0 || left != 0 {
		t.Fatal(n, left, err)
	}
	assert(3)
}
