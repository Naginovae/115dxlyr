package characters

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestV5RoleCatalog(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to a local CN catalog directory")
	}
	k, err := LoadV5RoleKit(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("level 115 XP %d", k.gameplay.ExperienceForLevel(v5Level))
	s, err := Open(filepath.Join(t.TempDir(), "characters.sqlite"), Policy{InitialFatigue: 156, InitialVaultSlots: 8})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := t.Context()
	r, err := s.V5Create(ctx, k, "职业测试", 11, 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Awakening != 3 || r.Level != 115 || r.Growth != 1 || r.Profession != 11 || r.Fatigue != 156 {
		t.Fatalf("role %+v", r)
	}
	source := k.quests.Source.Checksum
	qs, err := s.Quests(ctx, r.ID, source)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("quests %d", len(qs))
	states := map[uint16]string{}
	for _, q := range qs {
		states[q.ID] = q.Status
	}
	for _, q := range []uint16{649, 650, 2636, 23108, 21019, 22833, 23028} {
		if states[q] != "completed" {
			t.Errorf("missing story/slot quest %d", q)
		}
	}
	for _, q := range []uint16{676, 677, 23134} {
		if states[q] != "" {
			t.Errorf("unexpected branch/side quest %d", q)
		}
	}
	if gold, err := s.Gold(ctx, r.ID); err != nil || gold != 100_000_000 {
		t.Fatal(gold, err)
	}
	if capacity, _, err := s.Vault(ctx, r.ID); err != nil || capacity != 264 {
		t.Fatal(capacity, err)
	}
	if expansion, err := s.InventoryExpansion(ctx, r.ID); err != nil || expansion != 3 {
		t.Fatal(expansion, err)
	}
	if digest, err := s.StoryDigestLevel(ctx, r.ID); err != nil || digest != 115 {
		t.Fatal(digest, err)
	}
	if flags, err := s.EquipmentSlotFlags(ctx, r.ID); err != nil || flags != 0x13 {
		t.Fatal(flags, err)
	}
	if _, err := s.V5Create(ctx, k, r.Name, 0, 1); err == nil {
		t.Fatal("duplicate name accepted")
	}
	if _, err := s.V5Create(ctx, k, "错误分支", 6, 5); err == nil {
		t.Fatal("unsupported growth accepted")
	}
	if got, err := s.List(ctx); err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	equipment, err := s.Items(ctx, r.ID)
	if err != nil || len(equipment) == 0 {
		t.Fatal(equipment, err)
	}
	// Simulate an old save with a completed quest still marked as active,
	// an unrelated pending side quest and a smaller wallet and vault.
	for _, stmt := range []string{
		"UPDATE characters SET level=105,awakening=2",
		"UPDATE experience SET total=1000",
		"UPDATE character_equipment_slots SET flags=4",
		"UPDATE quests SET status='accepted',remaining=1 WHERE quest_id=23108",
		"UPDATE wallets SET gold=715",
		"UPDATE inventory_expansion_v110 SET level=1",
		"UPDATE character_vaults SET slots=40",
	} {
		if _, err := s.db.ExecContext(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AcceptQuest(ctx, r.ID, 676, source, 4); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 2; n++ {
		repaired, err := s.V5Repair(ctx, k, r.ID)
		if err != nil || repaired.Level != 115 || repaired.Awakening != 3 {
			t.Fatal(repaired, err)
		}
		if xp, err := s.TotalExperience(ctx, r.ID); err != nil || xp != k.gameplay.ExperienceForLevel(v5Level) {
			t.Fatal(xp, err)
		}
		if gold, err := s.Gold(ctx, r.ID); err != nil || gold != 715 {
			t.Fatal(gold, err)
		}
		if capacity, _, err := s.Vault(ctx, r.ID); err != nil || capacity != 40 {
			t.Fatal(capacity, err)
		}
		if expansion, err := s.InventoryExpansion(ctx, r.ID); err != nil || expansion != 1 {
			t.Fatal(expansion, err)
		}
		if flags, err := s.EquipmentSlotFlags(ctx, r.ID); err != nil || flags != 0x17 {
			t.Fatal(flags, err)
		}
		items, err := s.Items(ctx, r.ID)
		if err != nil || !reflect.DeepEqual(items, equipment) {
			t.Fatal("equipment changed", items, err)
		}
		after, err := s.Quests(ctx, r.ID, source)
		if err != nil || len(after) != len(qs)+1 {
			t.Fatal(len(after), err)
		}
		for _, q := range after {
			if q.ID == 676 {
				if q.Status != "accepted" || q.Remaining != 4 {
					t.Fatal("side quest altered", q)
				}
			} else if q.Status != "completed" || q.Remaining != 0 {
				t.Fatal("quest conflict remains", q)
			}
		}
	}
	if testing.Short() {
		return
	}
	count := 0
	for _, p := range k.starter.Professions {
		for _, b := range p.Branches {
			if b.Index == 0 || !p.SupportsAwakening(b.Index, 3) {
				continue
			}
			count++
			if p.ID == r.Profession && b.Index == r.Growth {
				continue
			}
			created, err := s.V5Create(ctx, k, fmt.Sprintf("测试%02d", count), p.ID, b.Index)
			if err != nil || created.Awakening != 3 || created.Level != 115 {
				t.Fatalf("profession %d growth %d: %+v, %v", p.ID, b.Index, created, err)
			}
		}
	}
	if count != 69 {
		t.Fatalf("catalog has %d professions", count)
	}
	var minCount, maxCount, ready int
	err = s.db.QueryRowContext(ctx, `SELECT min(n),max(n),sum(ready=4) FROM (
		SELECT character_id,count(*) n,sum(quest_id IN (23108,21019,22833,23028)) ready
		FROM quests WHERE status='completed' AND remaining=0 GROUP BY character_id)`).Scan(&minCount, &maxCount, &ready)
	if err != nil || ready != count {
		t.Fatalf("only %d/%d ready for post-115 story, %v", ready, count, err)
	}
	t.Logf("%d branches, %d..%d completed quests including 3 slot quests", count, minCount, maxCount)
}
