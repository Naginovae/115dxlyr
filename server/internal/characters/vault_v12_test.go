package characters

import (
	"testing"

	"dnflocal/internal/catalog"
)

const vaultSchemaV12 = `CREATE TABLE account_vaults(id INTEGER PRIMARY KEY AUTOINCREMENT, account TEXT NOT NULL UNIQUE, slots INTEGER NOT NULL DEFAULT 0, gold INTEGER NOT NULL DEFAULT 0)`

func TestVaultV12PreservesNegativeOwners(t *testing.T) {
	for _, requested := range []bool{false, true} {
		name := "default"
		if requested {
			name = "native_requested"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			s, a, b, other, path := vaultCNFixture(t)
			// Gaps in row IDs must survive, including after a restart.
			if _, err := s.db.Exec(vaultSchemaV12 + `;
				INSERT INTO account_vaults VALUES(1,'other',1,14),(7,'local-stage1',8,175);
				CREATE TABLE vault_stackables(character_id INTEGER NOT NULL,slot INTEGER NOT NULL,template INTEGER NOT NULL,quantity INTEGER NOT NULL,PRIMARY KEY(character_id,slot));
				INSERT INTO vault_stackables VALUES(-1,0,9002,1),(-7,0,9002,3);
				INSERT INTO items(character_id,space,slot,template,durability,origin) VALUES(-7,12,1,9001,3,'v12-weapon')`); err != nil {
				t.Fatal(err)
			}
			state := make([]byte, 212)
			state[50] = 31
			if _, err := s.db.Exec("INSERT INTO item_growth SELECT id,character_id,?,'v12' FROM items WHERE origin='v12-weapon'", state); err != nil {
				t.Fatal(err)
			}
			check := func(s *Store, flag bool, gold uint32) {
				t.Helper()
				if native, err := s.ResolveAccountVault567(ctx, flag); err != nil || native {
					t.Fatalf("wrong handler %v %v", native, err)
				}
				v, err := s.VaultPage(ctx, b.ID, AccountVaultSpace)
				if err != nil || v.Capacity != 8 || v.Gold != gold || len(v.Items) != 2 || v.Items[0].Quantity != 3 || v.Items[1].Template != 9001 || len(v.Items[1].State) != 212 || v.Items[1].State[50] != 31 {
					t.Fatal(v, err)
				}
				v, err = s.VaultPage(ctx, other.ID, AccountVaultSpace)
				if err != nil || v.Capacity != 1 || v.Gold != 14 || len(v.Items) != 1 || v.Items[0].Quantity != 1 {
					t.Fatal(v, err)
				}
			}
			check(s, requested, 175)
			if err := s.AccountVaultCommand(ctx, a.ID, 308, 25); err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			defer reopened.Close()
			reopened.ConfigureVaultCN(testVaultRules(), nil)
			check(reopened, !requested, 150)
		})
	}
}

func TestVaultV12DirectReadAndConflict(t *testing.T) {
	ctx := t.Context()
	s, a, _, _, _ := vaultCNFixture(t)
	if _, err := s.db.Exec(vaultSchemaV12 + "; INSERT INTO account_vaults VALUES(7,'local-stage1',8,175)"); err != nil {
		t.Fatal(err)
	}
	if page, err := s.VaultPage(ctx, a.ID, AccountVaultSpace); err != nil || page.Gold != 175 || page.Capacity != 8 {
		t.Fatal(page, err)
	}
	if _, err := s.db.Exec(vaultSchemaV12 + "; INSERT INTO account_vaults VALUES(1,'local-stage1',1,25)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveAccountVault567(ctx, false); err == nil {
		t.Fatal("ambiguous vault accepted")
	}
	var old, current int
	if err := s.db.QueryRow("SELECT (SELECT gold FROM account_vaults WHERE id=1),(SELECT gold FROM cn_account_vaults WHERE id=7)").Scan(&old, &current); err != nil || old != 25 || current != 175 {
		t.Fatal(old, current, err)
	}
}

func TestVaultV12RespectsExistingNative(t *testing.T) {
	ctx := t.Context()
	s, a, _, _, _ := vaultCNFixture(t)
	if use, err := s.ResolveAccountVault567(ctx, true); err != nil || !use {
		t.Fatal(use, err)
	}
	rules := &catalog.AccountVaultRules{RequiredLevel: 1}
	if _, err := s.AccountVault(ctx, a.ID, rules, vaultFixtureLookup()); err != nil {
		t.Fatal(err)
	}
	if use, err := s.ResolveAccountVault567(ctx, false); err != nil || !use {
		t.Fatal(use, err)
	}
	if _, err := s.db.Exec("CREATE TABLE cn_account_vaults(id INTEGER PRIMARY KEY, account TEXT, slots INTEGER, gold INTEGER); INSERT INTO cn_account_vaults VALUES(1,'local-stage1',1,20)"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ResolveAccountVault567(ctx, true); err == nil {
		t.Fatal("conflicting native and Go ledgers accepted")
	}
}
