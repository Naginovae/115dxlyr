package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestGuildRealPVFCrystalCraft(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("no PVF")
	}
	a, e := pvf.OpenScriptCache(path)
	if e != nil {
		t.Fatal(e)
	}
	r, e := catalog.ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	var rule catalog.GuildBenefitRule
	for _, v := range r.Benefits {
		if v.Type == "pure will crystal craft" {
			rule = v
			break
		}
	}
	if rule.ID == 0 {
		t.Fatal("PVF crystal craft absent")
	}
	t.Logf("actual craft %+v", rule)
	ctx, s, l, _, _ := guildFixture(t)
	now := time.Now()
	const account = "local-stage1"
	id, e := s.FoundGuild(ctx, account, l.ID, GuildFoundingPlan{RequestID: "craft-found", Name: "Craft", Fee: 300000, PermitApproved: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	tx, e := guildTx(ctx, s.db)
	if e != nil {
		t.Fatal(e)
	}
	n, e := guildNPCRead(ctx, tx, id, rule.NPC)
	if e != nil {
		t.Fatal(e)
	}
	n.Level = rule.MinLevel
	n.Contract = now.Add(24 * time.Hour).Unix()
	if e = guildUpdateNPC(ctx, tx, id, n); e != nil {
		t.Fatal(e)
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE guild_hall_v7 SET funds=3000000,crystal=0 WHERE guild_id=?", id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE wallets SET gold=100000000 WHERE character_id=?", l.ID); e != nil {
		t.Fatal(e)
	}
	low, _, _ := catalog.StackableSlotRange(r.RewardItems[catalog.GuildCoinID].Kind)
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,?,1000000)", l.ID, low, catalog.GuildCoinID); e != nil {
		t.Fatal(e)
	}
	result, e := s.CraftGuildBenefit(ctx, account, l.ID, r, rule.NPC, rule.ID, "craft", now)
	if e != nil || !result.Applied {
		t.Fatal(result, e)
	}
	result, e = s.CraftGuildBenefit(ctx, account, l.ID, r, rule.NPC, rule.ID, "craft", now)
	if e != nil || result.Applied {
		t.Fatal(result, e)
	}
	var crystal int
	if e = s.db.QueryRow("SELECT crystal FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&crystal); e != nil || crystal != rule.Params[1] {
		t.Fatal(crystal, e)
	}
}
