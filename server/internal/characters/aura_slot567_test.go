package characters

import (
	"path/filepath"
	"testing"
)

func TestAuraAppearanceUnlock567(t *testing.T) {
	ctx := t.Context()
	p := filepath.Join(t.TempDir(), "aura.sqlite")
	st, e := Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { st.Close() }()
	a, e := st.Create(ctx, "A", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	b, e := st.Create(ctx, "B", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if e = st.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	_, e = st.db.Exec(`INSERT INTO stackable_items(character_id,slot,template,quantity) VALUES(?,?,?,1),(?,?,?,1)`, a.ID, 152, AuraAppearanceVoucher567, b.ID, 153, AuraAppearanceVoucher567)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = st.EquipmentSlotFlags(ctx, a.ID); e != nil {
		t.Fatal(e)
	}
	_, e = st.db.Exec(`INSERT INTO character_equipment_slots(character_id,flags) VALUES(?,59),(?,19)`, a.ID, b.ID)
	if e != nil {
		t.Fatal(e)
	}
	if _, used, e := st.UnlockAuraAppearance567(ctx, a.ID, 0); e != nil || used {
		t.Fatalf("migrated unlock consumed: %v %v", used, e)
	}
	if _, _, e := st.UnlockAuraAppearance567(ctx, b.ID, 152); e == nil {
		t.Fatal("other role voucher accepted")
	}
	if slot, used, e := st.UnlockAuraAppearance567(ctx, b.ID, -1); e != nil || !used || slot != 153 {
		t.Fatalf("unlock %d %v %v", slot, used, e)
	}
	if _, used, e := st.UnlockAuraAppearance567(ctx, b.ID, -1); e != nil || used {
		t.Fatalf("replay %v %v", used, e)
	}
	st.Close()
	st, e = Open(p)
	if e != nil {
		t.Fatal(e)
	}
	defer st.Close()
	for _, tc := range []struct {
		role  int64
		flags byte
		qty   int
	}{{a.ID, 59, 1}, {b.ID, 27, 0}} {
		flags, e := st.EquipmentSlotFlags(ctx, tc.role)
		if e != nil || flags != tc.flags {
			t.Fatalf("flags %d %v", flags, e)
		}
		var qty int
		e = st.db.QueryRow(`SELECT coalesce(sum(quantity),0) FROM stackable_items WHERE character_id=? AND template=?`, tc.role, AuraAppearanceVoucher567).Scan(&qty)
		if e != nil || qty != tc.qty {
			t.Fatalf("qty %d %v", qty, e)
		}
	}
}
