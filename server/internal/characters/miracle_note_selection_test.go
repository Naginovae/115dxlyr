package characters

import (
	"strings"
	"testing"
	"time"

	"dnflocal/internal/catalog"
)

func TestMiracleNoteArtifactRollbackAndCooldown(t *testing.T) {
	ctx := t.Context()
	s, id := dungeonEntryStore(t, 156)
	const box uint32 = 490041700
	artifact := catalog.Item{ID: 400950037, Kind: "[artifact red]"}
	row, err := s.GrantBagItem(ctx, id, "box", box, 2, 0, "[booster selection]")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(stmt string, args ...any) {
		t.Helper()
		if _, err := s.db.ExecContext(ctx, stmt, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("WITH RECURSIVE seq(x) AS (SELECT 320 UNION ALL SELECT x+1 FROM seq WHERE x<375) INSERT INTO items(character_id,space,slot,template,durability,origin) SELECT ?,7,x,400950037,0,'test-red-'||x FROM seq", id)
	check := func(left uint32) {
		t.Helper()
		var qty uint32
		if err := s.db.QueryRowContext(ctx, "SELECT quantity FROM stackable_items WHERE character_id=? AND template=?", id, box).Scan(&qty); err != nil || qty != left {
			t.Fatal("box count", qty, err)
		}
	}
	open := func() error {
		_, _, err := s.UseMiracleEquipment(ctx, id, row.Slot, box, artifact)
		return err
	}
	if err := open(); err == nil || !strings.Contains(err.Error(), "宠物装备栏空间不足") {
		t.Fatal(err)
	}
	check(2)
	exec("DELETE FROM items WHERE character_id=? AND space=7 AND slot=321", id)
	if err := open(); err != nil {
		t.Fatal("failed attempt consumed cooldown", err)
	}
	check(1)
	exec("UPDATE miracle_note_cooldown SET ready=? WHERE role=?", time.Now().Add(time.Minute).UnixNano(), id)
	if err := open(); err == nil || !strings.Contains(err.Error(), "cooldown") {
		t.Fatal(err)
	}
	check(1)
}
