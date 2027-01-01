package characters

import "testing"

func TestSharedMaterialsV12SwitchAndReplay(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if err := s.EnableSharedMaterialsCN(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CollectStackableCount(ctx, r.ID, "v12-grant", 3033, 17, 999); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO account_materials_cn VALUES('other',3033,99)"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.RestoreSharedMaterials(ctx, r.ID, sharedFixture); err != nil {
			t.Fatal(err)
		}
		if _, err := s.CollectStackableCount(ctx, r.ID, "v12-grant", 3033, 17, 999); err != nil {
			t.Fatal(err)
		}
		b, err := s.SharedMaterialsCN(ctx, r.ID)
		if err != nil || b[0] != uint32(17-i) {
			t.Fatal(b, err)
		}
		if _, err = s.ConsumeStackableCount(ctx, r.ID, 363, 3033, 1); err != nil {
			t.Fatal(err)
		}
	}
	var total, other int
	if err := s.db.QueryRow("SELECT count(*),sum(quantity) FROM account_materials_cn WHERE template=3033").Scan(&total, &other); err != nil || total != 1 || other != 99 {
		t.Fatal(total, other, err)
	}
}

func TestSharedMaterialsV12ConflictsRollback(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if err := s.EnableSharedMaterialsCN(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO account_materials_cn SELECT account,3033,12 FROM characters WHERE id=?", r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("INSERT INTO account_material_native SELECT account,3033,13 FROM characters WHERE id=?", r.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreSharedMaterials(ctx, r.ID, sharedFixture); err == nil {
		t.Fatal("ambiguous balances should block the switch")
	}
	b, err := s.SharedMaterialsCN(ctx, r.ID)
	if err != nil || b[0] != 12 {
		t.Fatal("v12 ledger hidden", b, err)
	}
	if _, err = s.db.Exec("UPDATE account_material_native SET quantity=12"); err != nil {
		t.Fatal(err)
	}
	if err = s.RestoreSharedMaterials(ctx, r.ID, sharedFixture); err != nil {
		t.Fatal(err)
	}
	if b, err = s.SharedMaterialsCN(ctx, r.ID); err != nil || b[0] != 12 {
		t.Fatal("matching balances duplicated", b, err)
	}
}
