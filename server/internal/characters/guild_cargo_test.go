package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestGuildCargoRealPVFTransfer(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("no actual cache")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	r, e := catalog.ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	toks, e := a.Tokens("list/stackable.lst")
	if e != nil {
		t.Fatal(e)
	}
	paths, e := catalog.IndexedPaths(toks)
	if e != nil {
		t.Fatal(e)
	}
	script, e := catalog.ReadScript(a, paths[3261])
	if e != nil {
		t.Fatal(e)
	}
	item, e := catalog.ProjectBoxItem(3261, script, true)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = catalog.GuildCargoStackable(item); e != nil {
		t.Fatal(e)
	}
	ctx, s, l, b, _ := guildFixture(t)
	now := time.Now()
	const account = "local-stage1"
	id, e := s.FoundGuild(ctx, account, l.ID, GuildFoundingPlan{RequestID: "cargo-stack", Name: "Cargo", Fee: 300000, PermitApproved: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.RequestGuildJoin(ctx, account, b.ID, id, "", now); e != nil {
		t.Fatal(e)
	}
	if e = s.DecideGuildJoin(ctx, account, l.ID, b.ID, "approve", true, now); e != nil {
		t.Fatal(e)
	}
	low, _, _ := catalog.StackableSlotRange(item.Kind)
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,3261,20)", l.ID, low); e != nil {
		t.Fatal(e)
	}
	push, e := s.GuildCargoStackAction(ctx, account, l.ID, r, 1, item, low, 0, 0, 15, "push", now)
	if e != nil || !push.Applied {
		t.Fatal(push, e)
	}
	push, e = s.GuildCargoStackAction(ctx, account, l.ID, r, 1, item, low, 0, 0, 15, "push", now)
	if e != nil || push.Applied {
		t.Fatal(push, e)
	}
	if e = s.DisbandGuild(ctx, account, l.ID, id, "disband"); e != ErrGuildConflict {
		t.Fatal(e)
	}
	if _, e = s.GuildCargoStackAction(ctx, account, l.ID, r, 3, item, 0, 1, 0, 0, "move", now); e != nil {
		t.Fatal(e)
	}
	_, rows, e := s.GuildCargoStacks(ctx, account, l.ID)
	if e != nil || len(rows) != 1 || rows[0].Slot != 1 || rows[0].Count != 15 {
		t.Fatal(rows, e)
	}
	pop, e := s.GuildCargoStackAction(ctx, account, l.ID, r, 2, item, 1, 0, 0, 15, "pop", now)
	if e != nil || !pop.Applied {
		t.Fatal(pop, e)
	}
	_, rows, e = s.GuildCargoStacks(ctx, account, l.ID)
	if e != nil || len(rows) != 0 {
		t.Fatal(rows, e)
	}
	var qty int
	if e = s.db.QueryRow("SELECT SUM(quantity) FROM stackable_items WHERE character_id=? AND template=3261", l.ID).Scan(&qty); e != nil || qty != 20 {
		t.Fatal(qty, e)
	}
}
