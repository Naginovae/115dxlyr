package characters

import (
	"context"
	"dnflocal/internal/catalog"
	"encoding/json"
	"testing"
)

func TestExpertMachine567Transaction(t *testing.T) {
	ctx := context.Background()
	s, r := openVaultStore(t, 8)
	if err := s.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE characters SET level=115 WHERE id=?`, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO wallets(character_id,gold) VALUES(?,100000) ON CONFLICT(character_id) DO UPDATE SET gold=excluded.gold`, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(expertStateTable); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(catalog.ExpertInitial{Type: 3, Experience: 30, Level: 1, Endurance: 153, Skills: []catalog.Skill{{ID: 194, Level: 1}}})
	if _, err := s.db.Exec(`INSERT INTO expert_job_v121 VALUES(?,?,?,?)`, r.ID, 3, "source", string(b)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MaintainExpertMachine567(ctx, r.ID, "premature", 240); err == nil {
		t.Fatal("upgraded not repaired")
	}
	got, err := s.MaintainExpertMachine567(ctx, r.ID, "repair", 236)
	if err != nil || got.Cost != 4900 || got.Gold != 95100 || got.State.Endurance != 300 {
		t.Fatal(got, err)
	}
	replay, err := s.MaintainExpertMachine567(ctx, r.ID, "repair", 236)
	if err != nil || replay.Gold != got.Gold {
		t.Fatal(replay, err)
	}
	if _, err = s.MaintainExpertMachine567(ctx, r.ID, "repair", 240); err == nil {
		t.Fatal("conflicting replay")
	}
	got, err = s.MaintainExpertMachine567(ctx, r.ID, "upgrade", 240)
	if err != nil || got.Cost != 30000 || got.Gold != 65100 || got.State.Level != 2 || got.State.Experience != 30 {
		t.Fatal(got, err)
	}
	if _, err = s.MaintainExpertMachine567(ctx, r.ID, "high", 240); err == nil {
		t.Fatal("upgrade above proficiency")
	}
	state, err := s.ProjectedExpertJob567(ctx, r.ID)
	if err != nil || state.Level != 2 || len(state.Skills) != 1 {
		t.Fatal(state, err)
	}
	gold, err := s.Gold(ctx, r.ID)
	if err != nil || gold != 65100 {
		t.Fatal(gold, err)
	}
	if _, err = s.db.Exec(`UPDATE wallets SET gold=0 WHERE character_id=?`, r.ID); err != nil {
		t.Fatal(err)
	}
	state.Endurance = 1
	raw, _ := json.Marshal(state)
	if _, err = s.db.Exec(`UPDATE expert_job_v121 SET state=? WHERE character_id=?`, string(raw), r.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.MaintainExpertMachine567(ctx, r.ID, "poor", 236); err == nil {
		t.Fatal("debited without funds")
	}
	state, err = s.ProjectedExpertJob567(ctx, r.ID)
	if err != nil || state.Endurance != 1 {
		t.Fatal(state, err)
	}
}
