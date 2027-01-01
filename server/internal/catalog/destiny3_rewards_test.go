package catalog

import (
	"os"
	"slices"
	"testing"

	"dnflocal/internal/pvf"
)

func TestDestiny3Rewards(t *testing.T) {
	name := os.Getenv("DNF_TEST_DESTINY3_CACHE")
	if name == "" {
		t.Skip("set DNF_TEST_DESTINY3_CACHE to the full 2026 event cache")
	}
	a, err := pvf.OpenInspectionCache(name)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	r, err := ImportDestiny3Rewards(a)
	if err != nil {
		t.Fatal(err)
	}
	if r.MaxAngel != 50000 || len(r.Items) != 27 || len(r.Relics) != 24 ||
		r.Currency.ID != 490043849 || r.Currency.Kind != "[material]" ||
		r.Bonus.Item != 490043863 || r.Bonus.Count != 1 || r.Bonus.Kind != "[upgradable legacy]" {
		t.Fatal("incorrect destiny III rewards or account items")
	}
	for i, p := range r.Phases {
		if p.Item != 490043860 || p.Count != 2 || !p.Stackable || p.Kind != "[waste]" || p.StackLimit < p.Count {
			t.Fatalf("phase %d: %+v", i+1, p)
		}
		v := uint32(i)
		want := [8]uint32{2: 100 + 10*v, 3: 200 + 100*v, 4: 120 + 30*v}
		if r.NodePoints[i] != want {
			t.Fatalf("phase %d scores %v, want %v", i+1, r.NodePoints[i], want)
		}
	}
	for i := uint32(0); i < 24; i++ {
		id := 490042923 + i
		if r.Relics[id] != 400311069+i || r.Items[id].Kind != "[material]" {
			t.Fatalf("missing event relic %d", id)
		}
	}
	for id, want := range map[uint32]uint32{
		61143: 2, 109013943: 3, 407005602: 10, 109013394: 30, 407005363: 15, 407003954: 15,
		407005622: 0, 500000186: 0, 407003951: 0, 0: 0, 4294967295: 0,
	} {
		if got, ok := r.ShopPoints(id); got != want || ok != (want != 0) {
			t.Errorf("monster %d: shop points (%d,%t), want %d", id, got, ok, want)
		}
	}
	for _, id := range []uint32{490023517, 490023499, 490032204, 490032585, 400311069} {
		if _, ok := r.Items[id]; ok {
			t.Fatalf("legacy, passive object or in-run equipment leaked into reward items: %d", id)
		}
	}
	main, err := a.Tokens(destiny3TownRoot + "/decisionsuntodestiny.evt")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := textSingleBlock(main, "archangels blessing")
	if err != nil || len(rows) != 8*9 {
		t.Fatal("missing blessing table", err)
	}
	for off := 0; off < len(rows); off += 9 {
		b := r.Blessing[rows[off+1].Value]
		if b.Name != rows[off].Text || b.Effect != rows[off+7].Value || b.Mode != rows[off+8].Value || b.Title != rows[off+2].Reference || b.Explain != rows[off+3].Reference || b.Tooltip != rows[off+4].Reference {
			t.Fatalf("blessing source columns lost: %+v", b)
		}
	}
	load := func(id uint32, _ string) (Item, error) { return r.Items[id], nil }
	for _, tc := range []struct {
		tag   string
		value int32
	}{
		{"[dungeon index]", DestinyDungeonID},
		{"[reward phase info]", 490023499},
		{"[reward phase info]", 490043849},
		{"[bonus item]", 490023517},
		{"[equip index info]", 490023189},
	} {
		bad := slices.Clone(main)
		section(bad, tc.tag)[0].Value = tc.value
		next := &Destiny3Rewards{Relics: make(map[uint32]uint32)}
		if err := next.readPayouts(bad, load); err == nil {
			t.Errorf("accepted invalid %s %d", tc.tag, tc.value)
		}
	}
}

func TestDestiny3RewardsRejectBadPoints(t *testing.T) {
	tag := func(s string) pvf.Token { return pvf.Token{Type: 3, Text: s} }
	rows := []pvf.Token{tag("[max archangel point]"), {Value: 50000}, tag("[archangel point per node info]")}
	for i := int32(1); i <= 7; i++ {
		rows = append(rows, pvf.Token{Value: i})
		rows = append(rows, make([]pvf.Token, 5)...)
	}
	rows = append(rows, tag("[/archangel point per node info]"))
	for _, tc := range []struct {
		index int
		value int32
	}{{1, -1}, {3, 2}, {3, 8}, {4, -1}, {4, 50001}} {
		bad := slices.Clone(rows)
		bad[tc.index].Value = tc.value
		if err := new(Destiny3Rewards).readNodePoints(bad); err == nil {
			t.Errorf("accepted invalid score table at %d: %d", tc.index, tc.value)
		}
	}
}
