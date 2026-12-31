package characters

import (
	"path/filepath"
	"testing"
)

func TestAdminInspectRoleIsolation(t *testing.T) {
	ctx := t.Context()
	store, err := Open(filepath.Join(t.TempDir(), "gm.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err = store.OpenGameplay(ctx); err != nil {
		t.Fatal(err)
	}
	if err = store.OpenQuests(ctx); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Alpha", "Beta", "Removed"} {
		if _, err := store.Create(ctx, name, 0, make([]byte, 10)); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		`UPDATE characters SET account='deleted:3' WHERE id=3`,
		`INSERT INTO items (character_id,space,slot,template,durability,origin)
		 VALUES (1,3,12,4001,60,'one'),(2,3,12,4002,90,'other')`,
		`INSERT INTO stackable_items VALUES (1,66,123,11),(2,66,123,22)`,
		`INSERT INTO quests VALUES (1,23,'current','accepted',0),(1,5,'current','accepted',7),
		 (1,12,'current','completed',0),(2,12,'current','completed',0),
		 (1,31,'other','accepted',8),(1,32,'other','completed',0),(1,33,'current','abandoned',0)`,
	} {
		if _, err := store.db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	changes := func() int64 {
		t.Helper()
		var n int64
		if err := store.db.QueryRowContext(ctx, "SELECT total_changes()").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := changes()
	view, err := store.AdminInspect(ctx, 1, "current")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Items) != 2 || view.Items[0].Slot != 66 || view.Items[0].Quantity != 11 ||
		view.Items[1].Template != 4001 || view.Items[1].Space != 3 || view.Items[1].Quantity != 1 || view.Items[1].Durability != 60 {
		t.Fatalf("unexpected inventory %+v", view.Items)
	}
	if view.Completed != 1 || len(view.Active) != 2 || view.Active[0].ID != 5 || view.Active[0].Remaining != 7 ||
		view.Active[1].ID != 23 || view.Active[1].Remaining != 0 {
		t.Fatalf("unexpected quest snapshot %+v", view)
	}
	for _, role := range []int64{0, 3, 99} {
		if _, err := store.AdminInspect(ctx, role, "current"); err == nil {
			t.Fatalf("invalid role accepted: %d", role)
		}
	}
	if before != changes() {
		t.Fatal("inspection wrote to the save")
	}
}
