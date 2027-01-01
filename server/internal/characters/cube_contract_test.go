package characters

import (
	"dnflocal/internal/catalog"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func cubeReq(reason byte, slot uint16, item, count uint32) []byte {
	row := []byte{8, reason, 16}
	row = binary.AppendUvarint(row, uint64(slot))
	row = binary.AppendUvarint(append(row, 24), uint64(item))
	row = binary.AppendUvarint(append(row, 32), uint64(count))
	body := []byte{16, 0, 26, byte(len(row))}
	body = append(body, row...)
	body = append(body, 32, 0)
	out := make([]byte, 32)
	binary.LittleEndian.PutUint32(out, uint32(len(body)))
	copy(out[4:], body)
	return out
}
func TestCubeContractTransactionalExpiryCooldown(t *testing.T) {
	s, r := openVaultStore(t, 264)
	ctx := t.Context()
	now := time.Unix(1798643418, 0)
	if _, e := s.db.Exec("CREATE TABLE account_shop_contracts_cn(account TEXT,kind INTEGER,expires INTEGER);INSERT INTO account_shop_contracts_cn VALUES('local-stage1',97,?)", now.Add(24*time.Hour).Unix()); e != nil {
		t.Fatal(e)
	}
	rules := &catalog.CubeContractCatalog{Cooldown: 15000, DungeonChanges: 1, Choices: []catalog.CubeContractChoice{{Material: 3033, Count: 1, Interval: 30000, Duration: 33000}, {Material: 3037, Count: 1, Interval: 30000, Duration: 30000}}}
	if e := s.RestoreSharedMaterials(ctx, r.ID, sharedFixture); e != nil {
		t.Fatal(e)
	}
	if e := s.RestoreCubeContract(ctx, r.ID, rules); e != nil {
		t.Fatal(e)
	}
	for _, id := range []uint32{3033, 3037} {
		if _, e := s.CollectStackableCount(ctx, r.ID, "cube-"+string(rune(id)), id, 10, 999); e != nil {
			t.Fatal(e)
		}
	}
	sel := func(choice byte, run, key string, at time.Time) (bool, error) {
		return s.SelectCubeContract(ctx, r.ID, choice, run, key, []byte{0, choice}, rules, at)
	}
	if _, e := sel(1, "", "selected", now); e != nil {
		t.Fatal(e)
	}
	if v, e := sel(1, "", "selected", now); e != nil || !v {
		t.Fatal("selection replay", v, e)
	}
	if _, e := sel(0, "", "early", now.Add(time.Second)); e == nil {
		t.Fatal("cooldown bypass")
	}
	raw := cubeReq(3, 367, 3037, 1)
	request, e := DecodeCubeContractMaterial(raw)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = DecodeItemRemoval(raw); e == nil {
		t.Fatal("cube falls through discard")
	}
	if _, e = DecodeCubeContractMaterial(cubeReq(2, 367, 3037, 1)); e == nil {
		t.Fatal("ordinary skill accepted by cube")
	}
	take := func(key string, at time.Time, free bool) (uint32, bool, error) {
		return s.ConsumeCubeContract(ctx, r.ID, request, "dungeon-A", key, rules, at, free)
	}
	if n, _, e := take("charge", now.Add(20*time.Second), false); e != nil || n != 9 {
		t.Fatal(n, e)
	}
	if n, replay, e := take("charge", now.Add(20*time.Second), false); e != nil || !replay || n != 9 {
		t.Fatal(n, replay, e)
	}
	if _, _, e := take("too-soon", now.Add(21*time.Second), false); e == nil {
		t.Fatal("interval bypass")
	}
	if n, _, e := take("free", now.Add(50*time.Second), true); e != nil || n != 9 {
		t.Fatal("free dungeon consumed", n, e)
	}
	if _, e := sel(0, "dungeon-A", "first-change", now.Add(60*time.Second)); e != nil {
		t.Fatal(e)
	}
	if _, e := sel(1, "dungeon-A", "second-change", now.Add(80*time.Second)); e == nil {
		t.Fatal("dungeon change cap")
	}
	if _, _, e := take("wrong-selection", now.Add(90*time.Second), false); e == nil {
		t.Fatal("wrong material consumed")
	}
	if _, e := s.db.Exec("UPDATE account_shop_contracts_cn SET expires=?", now.Add(-time.Second).Unix()); e != nil {
		t.Fatal(e)
	}
	if _, e := sel(1, "", "expired", now.Add(100*time.Second)); e == nil {
		t.Fatal("expired premium selected")
	}
	if v, e := s.CubeContractCurrent(ctx, r.ID, rules, now); e != nil || v != 255 {
		t.Fatal(v, e)
	}
}
func TestCubeContractActualOldSnapshot(t *testing.T) {
	p, db := os.Getenv("DNF_TEST_BUFF_PVF"), os.Getenv("DNF_TEST_NATIVE_ROLES")
	if p == "" || db == "" {
		t.Skip("actual source and old snapshot")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	rules, e := catalog.ImportCubeContract(a)
	if e != nil {
		t.Fatal(e)
	}
	tickets, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(db)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(t.TempDir(), "isolated.sqlite")
	if e = os.WriteFile(path, b, 0600); e != nil {
		t.Fatal(e)
	}
	s, e := Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	ctx := t.Context()
	now := time.Unix(1798643418, 0)
	if e = s.RestoreSharedMaterials(ctx, 1, tickets.StackableDef); e != nil {
		t.Fatal(e)
	}
	for _, id := range []int64{1, 2, 3, 4} {
		if e = s.RestoreCubeContract(ctx, id, rules); e != nil {
			t.Fatal(e)
		}
		if e = s.RestoreCubeContract(ctx, id, rules); e != nil {
			t.Fatal(e)
		}
		got, e := s.CubeContractCurrent(ctx, id, rules, now)
		want := byte(4)
		if id == 4 {
			want = 255
		}
		if e != nil || got != want {
			t.Fatal(id, got, e)
		}
	}
	r, e := DecodeCubeContractMaterial(cubeReq(5, 367, 3037, 1))
	if e != nil {
		t.Fatal(e)
	}
	old, _, e := s.SharedMaterialRows(ctx, 1)
	if e != nil {
		t.Fatal(e)
	}
	n, _, e := s.ConsumeCubeContract(ctx, 1, r, "isolated-scene", "native-cube-once", rules, now, false)
	if e != nil || n != old[4].Quantity-1 {
		t.Fatal(n, e)
	}
	if count, replay, e := s.ConsumeCubeContract(ctx, 1, r, "isolated-scene", "native-cube-once", rules, now, false); e != nil || !replay || count != n {
		t.Fatal(count, replay, e)
	}
	rows, _, e := s.SharedMaterialRows(ctx, 2)
	if e != nil || rows[4].Quantity != n {
		t.Fatal("other role not shared", e)
	}
	t.Log("3 real saved selections preserved, 4th none, active premium97, one real template3037 debit across account")
}
