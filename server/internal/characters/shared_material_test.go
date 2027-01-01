package characters

import (
	"dnflocal/internal/catalog"
	"fmt"
	"testing"
	"time"
)

func sharedFixture(id uint32) (catalog.Item, bool) {
	_, ok := catalog.SharedMaterialSlot(id)
	return catalog.Item{ID: id, Kind: "[material]", Stackable: true}, ok
}
func TestSharedMaterialMigrationAndRealSpends(t *testing.T) {
	s, first := openVaultStore(t, 264)
	ctx := t.Context()
	if e := s.OpenQuestsAndWallets(ctx); e != nil {
		t.Fatal(e)
	}
	second, e := s.Create(ctx, "SameAccount", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	other, e := s.Create(ctx, "OtherAccount", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("UPDATE characters SET account='other' WHERE id=?", other.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("CREATE TABLE legacy_character(character_id INTEGER,account_id INTEGER);CREATE TABLE legacy_account_material(account_id INTEGER,item_id INTEGER,count INTEGER);CREATE TABLE legacy_account_material_source(character_id INTEGER,grant_key TEXT,item_id INTEGER)"); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO legacy_character VALUES(?,1),(?,1),(?,2)", first.ID, second.ID, other.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.db.Exec("INSERT INTO legacy_account_material VALUES(1,3033,100),(2,3033,7);INSERT INTO legacy_account_material_source VALUES(?,'legacy-credit',3033)", first.ID); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CollectStackableCount(ctx, first.ID, "pre-migration", 3033, 4, 999, [2]uint16{121, 176}); e != nil {
		t.Fatal(e)
	}
	for _, id := range []int64{first.ID, second.ID, other.ID, first.ID} {
		if e = s.RestoreSharedMaterials(ctx, id, sharedFixture); e != nil {
			t.Fatal(e)
		}
	}
	qty := func(id int64) uint32 {
		rows, _, e := s.SharedMaterialRows(ctx, id)
		if e != nil || len(rows) != 17 {
			t.Fatal(rows, e)
		}
		return rows[0].Quantity
	}
	if qty(first.ID) != 104 || qty(second.ID) != 104 || qty(other.ID) != 7 {
		t.Fatal("wrong migration balance")
	}
	if _, e = s.CollectStackableCount(ctx, first.ID, "legacy-credit", 3033, 10, 999); e != nil {
		t.Fatal(e)
	}
	if _, e = s.CollectStackableCount(ctx, first.ID, "pre-migration", 3033, 4, 999); e != nil {
		t.Fatal(e)
	}
	if qty(first.ID) != 104 {
		t.Fatal("duplicate historical grant")
	}
	v, e := s.CollectStackableCount(ctx, second.ID, "new-credit", 3033, 10, 999)
	if e != nil || len(v) != 1 || v[0].Space != 36 || v[0].Slot != 363 {
		t.Fatal(v, e)
	}
	if _, e = s.CollectStackableCount(ctx, second.ID, "new-credit", 3033, 10, 999); e != nil || qty(first.ID) != 114 {
		t.Fatal("duplicate new grant", e)
	}
	if _, e = s.ConsumeStackableCount(ctx, first.ID, 363, 3033, 4); e != nil || qty(second.ID) != 110 {
		t.Fatal(e)
	}
	_, _, e = s.BuyItem(ctx, second.ID, "material-shop", BuyRequest{Template: 490708135, Quantity: 1}, 0, 0, true, 999, 121, 176, catalog.QuestMaterial{Template: 3033, Amount: 5})
	if _, _, replayErr := s.BuyItem(ctx, second.ID, "material-shop", BuyRequest{Template: 490708135, Quantity: 1}, 0, 0, true, 999, 121, 176, catalog.QuestMaterial{Template: 3033, Amount: 5}); replayErr != nil {
		t.Fatal(replayErr)
	}
	if _, _, conflict := s.BuyItem(ctx, second.ID, "material-shop", BuyRequest{Template: 490708135, Quantity: 2}, 0, 0, true, 999, 121, 176, catalog.QuestMaterial{Template: 3033, Amount: 5}); conflict == nil {
		t.Fatal("shared purchase replay conflict allowed")
	}
	if e != nil || qty(first.ID) != 105 || qty(other.ID) != 7 {
		t.Fatal(e, qty(first.ID))
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		t.Fatal(e)
	}
	_, e = sharedMaterialChange(ctx, tx, "local-stage1", 3033, -500)
	tx.Rollback()
	if e == nil || qty(second.ID) != 105 {
		t.Fatal("underflow")
	}
	items, e := s.Items(ctx, first.ID)
	if e != nil {
		t.Fatal(e)
	}
	for _, i := range items {
		if i.Template == 3033 {
			t.Fatal("account material misfiled in bag")
		}
	}
}
func TestLegacySeasonExactBaselineAndWeek(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	if _, e := s.db.Exec("CREATE TABLE legacy_character(character_id INTEGER,account_id INTEGER);CREATE TABLE legacy_account_season_level(account_id INTEGER,season INTEGER,experience INTEGER,claimed_rewards INTEGER,acquisitions INTEGER,revision INTEGER);CREATE TABLE legacy_account_season_week(account_id INTEGER,season INTEGER,week TEXT,source_id INTEGER,source_type INTEGER,client_source INTEGER,count INTEGER,experience INTEGER,bonus_experience INTEGER)"); e != nil {
		t.Fatal(e)
	}
	if _, e := s.db.Exec("INSERT INTO legacy_character VALUES(?,1);INSERT INTO legacy_account_season_level VALUES(1,1,198645260,0,0,74);INSERT INTO legacy_account_season_week VALUES(1,1,'2026-12-24',107,3,0,2,30000,0)", r.ID); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		if e := s.RestoreLegacyOath567(ctx, r.ID); e != nil {
			t.Fatal(e)
		}
	}
	old := time.Date(2026, 12, 28, 12, 0, 0, 0, time.FixedZone("CN", 8*3600))
	v, e := s.OathProgress567(ctx, old)
	if e != nil || v.XP != 198645260 || len(v.Week) != 1 || v.Week[0].SourceType != 3 || v.Week[0].XP != 30000 {
		t.Fatal(fmt.Sprintf("%+v %v", v, e))
	}
	v, e = s.OathProgress567(ctx, old.AddDate(0, 0, 7))
	if e != nil || v.XP != 198645260 || len(v.Week) != 0 {
		t.Fatal(v, e)
	}
}
