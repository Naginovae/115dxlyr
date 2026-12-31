package characters

import (
	"context"
	"strings"
	"testing"
)

func TestOpenQuestsAndWalletsFreshStore(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateAccountCeraMigration(ctx); err != nil {
		t.Fatal(err)
	}
	role, err := s.Create(ctx, "Fresh", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Quests(ctx, role.ID, "test"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Cera(ctx, role.ID, 500); err != nil || got != 500 {
		t.Fatalf("initial balance = %d, err = %v", got, err)
	}
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Cera(ctx, role.ID, 900); err != nil || got != 500 {
		t.Fatalf("balance after reinitialization = %d, err = %v", got, err)
	}
}

func TestOpenQuestsAndWalletsPreservesLegacyBalances(t *testing.T) {
	ctx := context.Background()
	s, err := Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	role, err := s.Create(ctx, "Legacy", 0, make([]byte, 12))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO wallets(character_id,gold) VALUES(?,42)", role.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateAccountCeraMigration(ctx); err != nil {
		t.Fatalf("gold-only wallet should not need migration: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE wallets SET cera=700,cera_seeded=1 WHERE character_id=?", role.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.OpenQuestsAndWallets(ctx); err != nil {
		t.Fatal(err)
	}
	if err := s.ValidateAccountCeraMigration(ctx); err == nil || !strings.Contains(err.Error(), "explicit legacy Cera migration") {
		t.Fatalf("expected migration requirement, got %v", err)
	}
	if err := s.MigrateAccountCera(ctx, role.ID, 700); err != nil {
		t.Fatal(err)
	}
	if got, err := s.Gold(ctx, role.ID); err != nil || got != 42 {
		t.Fatalf("character gold = %d, err = %v", got, err)
	}
	if err := s.ValidateAccountCeraMigration(ctx); err != nil {
		t.Fatal(err)
	}
}
