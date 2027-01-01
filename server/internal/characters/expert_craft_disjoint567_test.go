package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

func expertFixture567(t *testing.T, kind byte) (*Store, Role, catalog.ExpertInitial) {
	t.Helper()
	ctx := context.Background()
	s, r := openVaultStore(t, 8)
	if e := s.OpenQuests(ctx); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec(`UPDATE characters SET level=115 WHERE id=?`, r.ID); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec(expertStateTable); e != nil {
		t.Fatal(e)
	}
	state := catalog.ExpertInitial{Type: kind, Level: 1}
	if kind == 3 {
		state.Endurance = 300
	}
	b, _ := json.Marshal(state)
	if _, e := s.db.Exec(`INSERT INTO expert_job_v121 VALUES(?,?,?,?)`, r.ID, kind, "source", string(b)); e != nil {
		t.Fatal(e)
	}
	return s, r, state
}
func expertActualCatalog567(t *testing.T) (*pvf.Archive, *catalog.UpgradeTicketCatalog) {
	t.Helper()
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("requires actual CN catalog")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.Close() })
	a.SetPermanentItems(true)
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	return a, tickets
}
func TestExpertCraft567TrainingTransactions(t *testing.T) {
	_, tickets := expertActualCatalog567(t)
	ctx := context.Background()
	for _, v := range []struct {
		kind           byte
		recipe, output uint32
		input          []uint32
		quest, prior   uint16
		xp             uint32
	}{{2, 2600149, 1110, []uint32{2610024, 2610027}, 11015, 11014, 1}, {4, 2600083, 2600029, []uint32{2610042}, 11018, 11017, 2}} {
		s, r, _ := expertFixture567(t, v.kind)
		if _, e := s.CraftExpert567(ctx, r.ID, "missing", v.recipe, tickets.StackableDef, "source", nil); e == nil {
			t.Fatal("missing materials")
		}
		for _, id := range v.input {
			def, ok := tickets.StackableDef(id)
			if !ok {
				t.Fatal(id)
			}
			if _, e := s.GrantBagItem(ctx, r.ID, fmt.Sprintf("fixture-material-%d", id), id, 1, 100, def.Kind); e != nil {
				t.Fatal(e)
			}
		}
		if e := s.AcceptQuest(ctx, r.ID, v.prior, "source", 0); e != nil {
			t.Fatal(e)
		}
		if _, e := s.db.Exec(`UPDATE quests SET status='completed' WHERE character_id=? AND quest_id=?`, r.ID, v.prior); e != nil {
			t.Fatal(e)
		}
		if e := s.AcceptQuest(ctx, r.ID, v.quest, "source", 1); e != nil {
			t.Fatal(e)
		}
		got, e := s.CraftExpert567(ctx, r.ID, "success", v.recipe, tickets.StackableDef, "source", func(int) int { return 0 })
		if e != nil || got.State.Experience != v.xp || len(got.Outputs) != 1 || got.Outputs[0].Item.Template != v.output {
			t.Fatal(got, e)
		}
		got, e = s.CraftExpert567(ctx, r.ID, "success", v.recipe, tickets.StackableDef, "source", nil)
		if e != nil || got.State.Experience != v.xp {
			t.Fatal(got, e)
		}
		var remaining uint32
		if e = s.db.QueryRow(`SELECT remaining FROM quests WHERE character_id=? AND quest_id=?`, r.ID, v.quest).Scan(&remaining); e != nil || remaining != 0 {
			t.Fatal(remaining, e)
		}
		items, e := s.Items(ctx, r.ID)
		if e != nil || len(items) != 1 || items[0].Template != v.output {
			t.Fatal(items, e)
		}
	}
}
func TestExpertDisjoint567TrainingTransaction(t *testing.T) {
	a, tickets := expertActualCatalog567(t)
	eq, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.NewCNDisjoint(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	s, r, state := expertFixture567(t, 3)
	item, e := s.Collect(ctx, r.ID, "practice", 18400, 20)
	if e != nil {
		t.Fatal(e)
	}
	def, ok := eq.Item(item.Template)
	if !ok {
		t.Fatal("missing practice equipment")
	}
	roll, e := rules.ExpertDisjoint567(def, item.State, state, func(n int) int { return n - 1 })
	if e != nil || roll.Experience != 1 || roll.Endurance != 3 || len(roll.Rewards) == 0 {
		t.Fatal(roll, e)
	}
	var grants []DisjointGrant
	for _, v := range roll.Rewards {
		d, ok := tickets.StackableDef(v.Template)
		if !ok {
			t.Fatal(v.Template)
		}
		grants = append(grants, DisjointGrant{Template: v.Template, Count: v.Count, Kind: d.Kind, StackLimit: d.StackLimit})
	}
	if e = s.AcceptQuest(ctx, r.ID, 10020, "source", 0); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec(`UPDATE quests SET status='completed' WHERE character_id=? AND quest_id=10020`, r.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.AcceptQuest(ctx, r.ID, 10021, "source", 1); e != nil {
		t.Fatal(e)
	}
	invalid := ExpertDisjointCommit567{Before: state, Experience: 1, Endurance: 301, QuestSource: "source"}
	if _, _, e = s.DisjointEquipmentOnce(ctx, r.ID, "invalid", []byte{1}, []Item{item}, grants, nil, invalid); e == nil {
		t.Fatal("destroyed source despite insufficient endurance")
	}
	items, e := s.Items(ctx, r.ID)
	if e != nil || len(items) != 1 || items[0].ID != item.ID {
		t.Fatal(items, e)
	}
	change := ExpertDisjointCommit567{Before: state, Experience: roll.Experience, Endurance: roll.Endurance, QuestSource: "source"}
	rows, replay, e := s.DisjointEquipmentOnce(ctx, r.ID, "valid", []byte{1}, []Item{item}, grants, nil, change)
	if e != nil || replay || len(rows) == 0 {
		t.Fatal(rows, replay, e)
	}
	rows, replay, e = s.DisjointEquipmentOnce(ctx, r.ID, "valid", []byte{1}, []Item{item}, grants, nil, change)
	if e != nil || !replay {
		t.Fatal(rows, replay, e)
	}
	after, e := s.ExpertJob(ctx, r.ID)
	if e != nil || after.Endurance != 297 || after.Experience != 1 {
		t.Fatal(after, e)
	}
	var remaining uint32
	if e = s.db.QueryRow(`SELECT remaining FROM quests WHERE character_id=? AND quest_id=10021`, r.ID).Scan(&remaining); e != nil || remaining != 0 {
		t.Fatal(remaining, e)
	}
}
