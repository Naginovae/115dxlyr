package catalog_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
)

func TestRaidDifficultyRewardMail(t *testing.T) {
	path := os.Getenv("DNF_TEST_SCRIPT_CACHE")
	if path == "" {
		t.Skip("set DNF_TEST_SCRIPT_CACHE to CN scripts.db")
	}
	a, err := pvf.OpenScriptCache(path)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	pools, err := catalog.ImportRaidDifficultyRewards(a)
	if err != nil {
		t.Fatal(err)
	}
	store, err := characters.Open(filepath.Join(t.TempDir(), "payout.db"), characters.Policy{InitialFatigue: 156})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := t.Context()
	for _, open := range []func(context.Context) error{store.OpenGameplay, store.OpenQuestsAndWallets, store.OpenMail, store.OpenAdmin} {
		if err := open(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// Each mode starts with empty bags in the same test week.
	// Replaying a receipt after the attachments have been claimed sends no
	// further mail. This exercises the card-to-item boundary for all modes.
	for id, modes := range pools {
		for mode, pool := range modes {
			run := fmt.Sprintf("%d-%s", id, mode)
			role, err := store.Create(ctx, fmt.Sprintf("R%d%s", id, mode), 11, make([]byte, 12))
			if err != nil {
				t.Fatal(err)
			}
			items, err := catalog.RollRaidRewards(pool, func(uint64) uint64 { return 0 })
			if err != nil || len(items) == 0 {
				t.Fatalf("%s roll: %v", run, err)
			}
			var attachments []characters.MailAttachment
			for _, r := range items {
				amount := r.Count
				for amount > 0 {
					n := min(amount, catalog.EffectiveStackLimit(r.StackLimit))
					v := characters.MailAttachment{Template: r.Item, Kind: r.Kind, Equipment: !r.Stackable, Durability: r.Durability, Count: n, StackLimit: r.StackLimit}
					if !(characters.CNMail{Attachment: v}).Supported() {
						t.Fatalf("%s unsupported reward %+v", run, v)
					}
					attachments = append(attachments, v)
					amount -= n
				}
			}
			for _, retry := range []bool{false, true} {
				if paid, err := store.SettleSolo(ctx, role.ID, run, uint16(id), "2026-12-26", 1, attachments); !paid || err != nil {
					t.Fatalf("%s settlement: %v", run, err)
				}
				mail, err := store.PendingCNMail(ctx, role.ID, true)
				if err != nil || retry && len(mail) != 0 || !retry && len(mail) != len(attachments) {
					t.Fatalf("%s mail count %d retry %v: %v", run, len(mail), retry, err)
				}
				for _, letter := range mail {
					if err := store.ClaimCNMail(ctx, role.ID, []uint64{letter.ID}, true); err != nil {
						t.Fatalf("%s claim item %d: %v", run, letter.Attachment.Template, err)
					}
				}
			}
		}
	}
}
