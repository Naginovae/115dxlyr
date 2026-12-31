package catalog

import (
	"encoding/binary"
	"strings"
	"testing"
	"time"

	"dnflocal/internal/pvf"
)

func TestPermanentItemsConsumableEligibility(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	state := make([]byte, 212)
	binary.LittleEndian.PutUint32(state[56:], uint32(now.Unix()-1))
	script := Script{Cells: []pvf.Token{
		tag("[stackable type]"), str("[waste]"), num(1), tag("[minimum level]"), num(10),
		tag("[action usable place]"), str("[village]"), tag("[usable job]"), str("[all]"),
		tag("[expiration date]"), str("2020-01-01 00:00:00"),
	}}
	for _, permanent := range []bool{false, true} {
		source := pvf.ArchiveSnapshot{PermanentItems: permanent}
		forge := &ForgeCatalog{Source: source}
		tickets := &UpgradeTicketCatalog{
			Source: source, archive: &pvf.Archive{},
			stackablePaths: map[uint32]string{1: "test.stk"}, stackCache: map[uint32]Script{1: script},
		}
		for name, check := range map[string]func(int, []byte) error{
			"ticket": func(level int, b []byte) error {
				return tickets.CheckStackableEligibility(script, level, "", 1, b, now)
			},
			"forge": func(level int, b []byte) error {
				return forge.CheckConsumableEligibility(script, true, level, "", 0, 1, b, now)
			},
			"potion": func(level int, b []byte) error {
				return tickets.CheckUpgradePotionEligibility(UpgradePotionRule{Item: 1}, level, "", 1, b, now)
			},
		} {
			for _, b := range [][]byte{state, nil} {
				err := check(10, b)
				if permanent && err != nil {
					t.Errorf("%s: unexpected expiry: %v", name, err)
				}
				if !permanent && (err == nil || !strings.Contains(err.Error(), "expired") || (b != nil) != strings.Contains(err.Error(), "instance")) {
					t.Errorf("%s: missing original expiry rejection: %v", name, err)
				}
			}
			if err := check(9, state); err == nil || !strings.Contains(err.Error(), "level") {
				t.Errorf("%s: minimum level not applied: %v", name, err)
			}
		}
	}
	if binary.LittleEndian.Uint32(state[56:]) != uint32(now.Unix()-1) {
		t.Fatal("instance expiry mutated")
	}
}

func TestPermanentItemsFatigueKeepsDailyLimit(t *testing.T) {
	s := Script{Cells: []pvf.Token{
		tag("[action type]"), str("[add fatigue]"), num(15),
		tag("[stackable type]"), str("[expert town potion]"), num(1),
		tag("[total usable count]"), num(2), tag("[cool time]"), num(800),
		tag("[minimum level]"), num(5), tag("[use action packet]"), num(1),
		tag("[action usable place]"), str("[village]"),
		tag("[expiration date]"), str("2020-01-01 00:00:00"), tag("[usable period]"), num(7),
	}}
	if _, err := ParseFatiguePotion(1, s); err == nil {
		t.Fatal("default mode should reject timed potion")
	}
	s.Cells = pvf.PermanentItemTokens(s.Cells)
	p, err := ParseFatiguePotion(1, s)
	if err != nil || p.Expires != "" || p.Amount != 15 || p.DailyUses != 2 || p.CooldownMS != 800 || p.MinimumLevel != 5 || !p.Village || p.Dungeon {
		t.Fatalf("potion metadata changed: %+v err=%v", p, err)
	}
}
