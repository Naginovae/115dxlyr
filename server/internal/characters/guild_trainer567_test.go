package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestGuildTrainerActualPVF567(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		t.Skip("actual PVF")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	for id := uint32(5001); id <= 5016; id++ {
		if _, ok := trainerDef567(r, id); !ok {
			t.Fatalf("actual trainer benefit %d invalid", id)
		}
	}
	ctx, s, leader, other, _ := guildFixture(t)
	const account = "local-stage1"
	now := time.Now()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	gid, e := s.FoundGuild(ctx, account, leader.ID, GuildFoundingPlan{RequestID: "trainer", Name: "Trainer", Fee: 300000, PermitApproved: true}, now)
	check(e)
	tx, e := guildTx(ctx, s.db)
	check(e)
	n, e := guildNPCRead(ctx, tx, gid, guildTrainerNPC567)
	check(e)
	n.Level = 2
	n.Contract = now.Add(24 * time.Hour).Unix()
	check(guildUpdateNPC(ctx, tx, gid, n))
	check(tx.Commit())
	_, e = s.db.Exec("UPDATE wallets SET gold=2000000 WHERE character_id=?", leader.ID)
	check(e)
	low, _, _ := catalog.StackableSlotRange(r.RewardItems[catalog.GuildCoinID].Kind)
	_, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,?,2000)", leader.ID, low, catalog.GuildCoinID)
	check(e)
	display, e := s.GuildHallDisplay(ctx, account, leader.ID, now)
	check(e)
	if display.Trainer[0] != 1 || display.Trainer[1] != 0 || display.Trainer[2] != 0 {
		t.Fatal("trainer availability wrong")
	}
	if _, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5003}, "too-high", now); e != ErrGuildNPCCondition {
		t.Fatal("high tier unlock", e)
	}
	if _, e = s.GuildTrainerAction567(ctx, account, other.ID, r, true, []uint32{5001}, "nonmember", now); e != ErrGuildPermission {
		t.Fatal("nonmember", e)
	}
	// New higher-tier requests cannot bypass lower tiers even when the
	// coach's level already permits them.
	if _, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5002}, "try-skip", now); e != ErrGuildTrainerPrerequisite {
		t.Fatal("skipped tier accepted", e)
	}
	// Exact per-tier authored cost, duplicate idempotency, member-specific state.
	result, e := s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5001}, "unlock1", now)
	check(e)
	if !result.Applied || !result.BagChanged {
		t.Fatal(result)
	}
	result, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5001}, "unlock1", now)
	check(e)
	if result.Applied {
		t.Fatal("duplicate charged")
	}
	result, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5001}, "unlock1-again", now)
	check(e)
	if result.Applied {
		t.Fatal("already unlocked charged")
	}
	display, e = s.GuildHallDisplay(ctx, account, leader.ID, now)
	check(e)
	if display.Trainer[1] != 1 || display.Trainer[0] != 2 {
		t.Fatal("next tier not available after prerequisite", display.Trainer)
	}
	_, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5002}, "unlock2", now)
	check(e)
	_, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5005}, "unlock3", now)
	check(e)
	var gold, coins int
	check(s.db.QueryRow("SELECT gold FROM wallets WHERE character_id=?", leader.ID).Scan(&gold))
	check(s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND template=?", leader.ID, catalog.GuildCoinID).Scan(&coins))
	if gold != 900000 || coins != 1200 {
		t.Fatalf("gold=%d coins=%d", gold, coins)
	}
	match, e := s.GuildTrainerMatchState567(ctx, account, leader.ID, r, now)
	check(e)
	if match.Buff != 0 {
		t.Fatal("unlocked but not selected activated", match)
	}
	_, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, false, []uint32{5001, 5002, 5005}, "select", now)
	check(e)
	display, e = s.GuildHallDisplay(ctx, account, leader.ID, now)
	check(e)
	match, e = s.GuildTrainerMatchState567(ctx, account, leader.ID, r, now)
	check(e)
	if match.Buff != 1281 || match.Attack != 30 || match.Critical != 1 || match.Speed != 0 || match.FourStat != 0 || match.States[1] != 3 || match.States[4] != 3 {
		t.Fatal("incorrect selected PVF match effects", match)
	}
	if display.Trainer[0] != 2 || display.Trainer[1] != 3 || display.Trainer[4] != 3 {
		t.Fatalf("trainer selected %+v", display.Trainer)
	}
	if _, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, false, []uint32{5006}, "locked", now); e == nil {
		t.Fatal("locked buff selected")
	}
	display, e = s.GuildHallDisplay(ctx, account, leader.ID, now)
	check(e)
	if display.Trainer[1] != 3 || display.Trainer[4] != 3 {
		t.Fatal("invalid selection changed prior")
	}
	later := now.Add(24 * time.Hour)
	match, e = s.GuildTrainerMatchState567(ctx, account, leader.ID, r, later)
	check(e)
	if match.Buff != 0 {
		t.Fatal("expired trainer match active", match)
	}
	if _, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, false, nil, "expired", later); e != ErrGuildNPCCondition {
		t.Fatal("expired contract", e)
	}
	display, e = s.GuildHallDisplay(ctx, account, leader.ID, later)
	check(e)
	if display.Trainer != ([16]byte{}) {
		t.Fatal("expired trainer buff remained active")
	}
	var purchased int
	check(s.db.QueryRow("SELECT count(*) FROM guild_hall_trainer_v7 WHERE guild_id=? AND character_id=? AND state>=2", gid, leader.ID).Scan(&purchased))
	if purchased != 3 {
		t.Fatal("expiry deleted purchased slots")
	}
}

// An old save can contain a high tier purchased before sequential gating.
// Preserve that entitlement and selection, let the user buy missing lower
// tiers normally, and prohibit any new jump in this or another category.
func TestGuildTrainerGrandfatheredTier567(t *testing.T) {
	cache := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if cache == "" {
		t.Skip("actual PVF")
	}
	a, e := pvf.OpenScriptCache(cache)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	r, e := catalog.ImportGuildProgressRules(a)
	if e != nil {
		t.Fatal(e)
	}
	ctx, s, leader, _, _ := guildFixture(t)
	now := time.Now()
	const account = "local-stage1"
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	gid, e := s.FoundGuild(ctx, account, leader.ID, GuildFoundingPlan{RequestID: "grandfather-trainer", Name: "LegacyTrainer", Fee: 300000, PermitApproved: true}, now)
	check(e)
	tx, e := guildTx(ctx, s.db)
	check(e)
	check(ensureGuildHallState(ctx, tx))
	coach, e := guildNPCRead(ctx, tx, gid, guildTrainerNPC567)
	check(e)
	coach.Level = 4
	coach.Contract = now.Add(time.Hour * 24).Unix()
	check(guildUpdateNPC(ctx, tx, gid, coach))
	check(tx.Commit())
	_, e = s.db.Exec("UPDATE wallets SET gold=10000000 WHERE character_id=?", leader.ID)
	check(e)
	low, _, _ := catalog.StackableSlotRange(r.RewardItems[catalog.GuildCoinID].Kind)
	_, e = s.db.Exec("INSERT INTO stackable_items VALUES(?,?,?,10000)", leader.ID, low, catalog.GuildCoinID)
	check(e)
	_, e = s.db.Exec("INSERT INTO guild_hall_trainer_v7 VALUES(?,?,3,3)", gid, leader.ID)
	check(e)
	d, e := s.GuildHallDisplay(ctx, account, leader.ID, now)
	check(e)
	if d.Trainer[0] != 1 || d.Trainer[1] != 0 || d.Trainer[2] != 0 || d.Trainer[3] != 3 || d.Trainer[4] != 1 || d.Trainer[5] != 0 {
		t.Fatal(d.Trainer)
	}
	m, e := s.GuildTrainerMatchState567(ctx, account, leader.ID, r, now)
	check(e)
	if m.Attack != 50 || m.Buff != 1281 {
		t.Fatal("legacy effect lost", m)
	}
	for _, id := range []uint32{5003, 5008} {
		if _, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{id}, "skip-"+fmt.Sprint(id), now); e != ErrGuildTrainerPrerequisite {
			t.Fatal("new skip", id, e)
		}
	}
	v, e := s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{5004}, "legacy-repeat", now)
	check(e)
	if v.Applied || v.BagChanged {
		t.Fatal("already purchased legacy tier charged", v)
	}
	for _, id := range []uint32{5001, 5002, 5003} {
		v, e = s.GuildTrainerAction567(ctx, account, leader.ID, r, true, []uint32{id}, "catchup-"+fmt.Sprint(id), now)
		check(e)
		if !v.Applied || !v.BagChanged {
			t.Fatal("missing tier was not purchased", id, v)
		}
	}
	d, e = s.GuildHallDisplay(ctx, account, leader.ID, now)
	check(e)
	if d.Trainer[0] != 2 || d.Trainer[1] != 2 || d.Trainer[2] != 2 || d.Trainer[3] != 3 {
		t.Fatal("catch-up changed historic selection", d.Trainer)
	}
	var gold, coins int
	check(s.db.QueryRow("SELECT gold FROM wallets WHERE character_id=?", leader.ID).Scan(&gold))
	check(s.db.QueryRow("SELECT quantity FROM stackable_items WHERE character_id=? AND template=?", leader.ID, catalog.GuildCoinID).Scan(&coins))
	if gold != 8400000 || coins != 8800 {
		t.Fatal("catch-up did not charge exact costs", gold, coins)
	}
}
