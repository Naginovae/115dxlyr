package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"os"
	"testing"
	"time"
)

func TestGuildShopCurrencyAndCargoAtomicReal(t *testing.T) {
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
	ctx, s, leader, _, _ := guildFixture(t)
	const account = "local-stage1"
	now := time.Now()
	id, e := s.FoundGuild(ctx, account, leader.ID, GuildFoundingPlan{RequestID: "found-shop", Name: "Shop", Fee: 300000, PermitApproved: true}, now)
	if e != nil {
		t.Fatal(e)
	}
	// Use actual crystal content and prove wrong-currency fallback never happens.
	var grant catalog.GuildContentRule
	for _, v := range r.Contents {
		if v.Kind == 7 && v.Currency == 1 {
			grant = v
			break
		}
	}
	if grant.ID == 0 {
		t.Fatal("actual mileage crystal content missing")
	}
	if _, e = s.db.Exec("UPDATE guild_hall_v7 SET mileage=0,funds=3000000,crystal=0 WHERE guild_id=?", id); e != nil {
		t.Fatal(e)
	}
	if _, e = s.BuyGuildContent(ctx, account, leader.ID, r, grant.ID, "wrong-funds", now, false); e != ErrGuildFunds {
		t.Fatal(e)
	}
	var funds, crystal int
	if e = s.db.QueryRow("SELECT funds,crystal FROM guild_hall_v7 WHERE guild_id=?", id).Scan(&funds, &crystal); e != nil || funds != 3000000 || crystal != 0 {
		t.Fatal(funds, crystal, e)
	}
	if _, e = s.db.Exec("UPDATE guild_hall_v7 SET mileage=100000 WHERE guild_id=?", id); e != nil {
		t.Fatal(e)
	}
	x, e := s.BuyGuildContent(ctx, account, leader.ID, r, grant.ID, "crystal", now, false)
	if e != nil || !x.Applied {
		t.Fatal(x, e)
	}
	x, e = s.BuyGuildContent(ctx, account, leader.ID, r, grant.ID, "crystal", now, false)
	if e != nil || x.Applied {
		t.Fatal(x, e)
	}
	if _, e = s.db.Exec("UPDATE guilds_v7 SET cargo_slots=8 WHERE id=?", id); e != nil {
		t.Fatal(e)
	}
	tier := r.CargoTiers[8]
	if tier.Add != 8 {
		t.Fatal(tier)
	}
	if _, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,3261,?)", leader.ID, 120, tier.Cubes); e != nil {
		t.Fatal(e)
	}
	if _, e = s.UpgradeGuildCargo(ctx, account, leader.ID, r, "poor", now); e != ErrGuildFunds {
		t.Fatal(e)
	}
	var cubes int
	if e = s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND template=3261", leader.ID).Scan(&cubes); e != nil || cubes != tier.Cubes {
		t.Fatal(cubes, e)
	}
	if _, e = s.db.Exec("UPDATE wallets SET gold=? WHERE character_id=?", tier.Gold, leader.ID); e != nil {
		t.Fatal(e)
	}
	cap, e := s.UpgradeGuildCargo(ctx, account, leader.ID, r, "upgrade", now)
	if e != nil || cap != 16 {
		t.Fatal(cap, e)
	}
	cap, e = s.UpgradeGuildCargo(ctx, account, leader.ID, r, "upgrade", now)
	if e != nil || cap != 16 {
		t.Fatal(cap, e)
	}
}

func TestGuildStatContractPurchaseReal(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("no PVF")
	}
	archive, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	rules, err := catalog.ImportGuildProgressRules(archive)
	if err != nil {
		t.Fatal(err)
	}
	offer := rules.Contents[2]
	if offer.Kind != 3 || offer.Days != 1 || offer.Cost <= 0 {
		t.Fatalf("stat contract rule: %+v", offer)
	}
	ctx, store, leader, _, _ := guildFixture(t)
	const account = "local-stage1"
	now := time.Unix(1798768800, 0)
	guild, err := store.FoundGuild(ctx, account, leader.ID, GuildFoundingPlan{RequestID: "found-stat", Name: "Stat contract", Fee: 300000, PermitApproved: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.db.Exec("UPDATE guild_hall_v7 SET funds=? WHERE guild_id=?", offer.Cost, guild); err != nil {
		t.Fatal(err)
	}
	_, before, err := store.GuildFourStatBonus(ctx, account, leader.ID, rules, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.BuyGuildContent(ctx, account, leader.ID, rules, offer.ID, "stat-disabled", now, false); err != ErrGuildInvalid {
		t.Fatalf("disabled stat projection accepted a purchase: %v", err)
	}
	first, err := store.BuyGuildContent(ctx, account, leader.ID, rules, offer.ID, "stat-buy", now, true)
	if err != nil || !first.Applied {
		t.Fatalf("stat contract purchase: %+v %v", first, err)
	}
	replay, err := store.BuyGuildContent(ctx, account, leader.ID, rules, offer.ID, "stat-buy", now, true)
	if err != nil || replay.Applied {
		t.Fatalf("stat contract replay: %+v %v", replay, err)
	}
	if _, err = store.BuyGuildContent(ctx, account, leader.ID, rules, offer.ID, "stat-poor", now, true); err != ErrGuildFunds {
		t.Fatalf("unaffordable stat contract accepted: %v", err)
	}
	var until int64
	if err = store.db.QueryRow("SELECT stat_until FROM guild_buff_v7 WHERE guild_id=?", guild).Scan(&until); err != nil || until != now.Unix()+86400 {
		t.Fatalf("stat contract deadline: %d %v", until, err)
	}
	_, active, err := store.GuildFourStatBonus(ctx, account, leader.ID, rules, now)
	if err != nil || active != before+60 {
		t.Fatalf("active stat contract bonus: %d baseline %d %v", active, before, err)
	}
	_, expired, err := store.GuildFourStatBonus(ctx, account, leader.ID, rules, now.Add(24*time.Hour))
	if err != nil || expired != before {
		t.Fatalf("expired stat contract bonus: %d baseline %d %v", expired, before, err)
	}
	expOffer := rules.Contents[3]
	if _, err = store.db.Exec("UPDATE guild_hall_v7 SET funds=? WHERE guild_id=?", expOffer.Cost, guild); err != nil {
		t.Fatal(err)
	}
	passive, err := store.GuildClearExperiencePercent(ctx, leader.ID, rules, now)
	if err != nil || passive != 10 {
		t.Fatalf("guardian spirit experience: %d %v", passive, err)
	}
	result, err := store.BuyGuildContent(ctx, account, leader.ID, rules, expOffer.ID, "exp-buy", now, false)
	if err != nil || !result.Applied {
		t.Fatalf("guild experience contract: %+v %v", result, err)
	}
	got, err := store.GuildClearExperiencePercent(ctx, leader.ID, rules, now)
	if err != nil || got != passive+uint32(expOffer.Value) {
		t.Fatalf("guild experience with contract: %d %v", got, err)
	}
	got, err = store.GuildClearExperiencePercent(ctx, leader.ID, rules, now.Add(time.Duration(expOffer.Days)*24*time.Hour))
	if err != nil || got != passive {
		t.Fatalf("guild experience after expiry: %d %v", got, err)
	}
	permanent := rules.Contents[1]
	if _, err = store.db.Exec("UPDATE guild_hall_v7 SET funds=? WHERE guild_id=?", permanent.Cost*2, guild); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BuyGuildContent(ctx, account, leader.ID, rules, permanent.ID, "stat-permanent", now, true); err != nil {
		t.Fatalf("permanent guild stat purchase: %v", err)
	}
	if _, err := store.BuyGuildContent(ctx, account, leader.ID, rules, permanent.ID, "stat-permanent", now, true); err != nil {
		t.Fatalf("permanent guild stat replay: %v", err)
	}
	if _, err := store.BuyGuildContent(ctx, account, leader.ID, rules, offer.ID, "stat-after-permanent", now, true); err != ErrGuildInvalid {
		t.Fatalf("extra stat contract on permanent buff accepted: %v", err)
	}
	var funds int
	if err := store.db.QueryRow("SELECT funds FROM guild_hall_v7 WHERE guild_id=?", guild).Scan(&funds); err != nil || funds != permanent.Cost {
		t.Fatalf("permanent contract funds: %d %v", funds, err)
	}
	_, active, err = store.GuildFourStatBonus(ctx, account, leader.ID, rules, now.AddDate(5, 0, 0))
	if err != nil || active != before+60 {
		t.Fatalf("permanent guild stat bonus: %d baseline %d %v", active, before, err)
	}
}
