package catalog

import (
	"database/sql"
	"dnflocal/internal/pvf"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

func TestFame71Roles567Actual(t *testing.T) {
	path, save := os.Getenv("DNF_TEST_SCRIPT_CACHE"), os.Getenv("DNF_TEST_FAME_SAVE")
	if path == "" || save == "" {
		t.Skip("requires current scripts and isolated save snapshot")
	}
	a, e := pvf.OpenInspectionCache(path)
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	g, e := NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	sets, e := LoadOrdinarySetFame567(a)
	if e != nil {
		t.Fatal(e)
	}
	odd, e := LoadRealOddFame567(a)
	if e != nil {
		t.Fatal(e)
	}
	up, e := LoadNativeUpgradeFame567(a)
	if e != nil {
		t.Fatal(e)
	}
	uri := url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(save), RawQuery: "mode=ro&immutable=1"}
	db, e := sql.Open("sqlite", uri.String())
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	var n int
	if e = db.QueryRow("select count(*) from characters").Scan(&n); e != nil || n != 71 {
		t.Fatalf("roles %d %v", n, e)
	}
	rows, e := db.Query(`select i.character_id,i.space,i.slot,i.template,g.state from items i left join item_growth g on i.id=g.item_id where i.space=3 or (i.space=47 and i.slot=200) or (i.space=0 and i.slot between 3 and 8)`)
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	type pieces struct {
		set                                      []OrdinarySetPiece567
		upgrade, odd, awakening, fallback, charm uint32
	}
	roles := map[int64]*pieces{}
	gp := Gameplay{Source: a.Snapshot()}
	zeroKinds := map[string]int{}
	var baseSample uint32
	for rows.Next() {
		var role int64
		var sp, slot int
		var id uint32
		var state []byte
		if e = rows.Scan(&role, &sp, &slot, &id, &state); e != nil {
			t.Fatal(e)
		}
		p := roles[role]
		if p == nil {
			p = &pieces{}
			roles[role] = p
		}
		if sp == 0 {
			if def, ok := g.Item(id); ok && QuickCharmFameEligible567(def) {
				v, e := gp.EquipmentFame(id, g)
				if e != nil {
					t.Fatal(e)
				}
				p.charm = max(p.charm, v)
			}
			continue
		}
		if sp == 3 && slot != 11 && slot != 33 {
			var awakening byte
			if len(state) == 212 {
				awakening = state[197]
			}
			p.set = append(p.set, OrdinarySetPiece567{id, awakening})
			if len(state) == 212 {
				def, ok := g.Item(id)
				if !ok {
					t.Fatalf("role %d template %d unknown", role, id)
				}
				p.upgrade += up.Value(def, state[10]&31, state[19], state[87])
				base, err := gp.EquipmentFame(id, g)
				if err != nil {
					t.Fatalf("role %d fame template %d: %v", role, id, err)
				}
				if base == 0 {
					zeroKinds[def.Kind]++
					if role == 1 {
						t.Logf("role1 zero-base slot=%d template=%d kind=%s", slot, id, def.Kind)
					}
				}
				if role == 1 {
					baseSample += base
				}
				p.awakening += sets.AwakeningFame(id, state[197])
				p.fallback += NativeBaseFallback567(def)
			}
		} else if sp == 47 && slot == 200 {
			def, ok := g.Item(id)
			if !ok {
				t.Fatal("missing jade")
			}
			v, err := odd.OptionFame(def, state)
			if err != nil {
				t.Fatalf("role %d jade %v", role, err)
			}
			p.odd += v
			p.fallback += NativeBaseFallback567(def)
		}
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	if len(roles) != 71 {
		t.Fatalf("worn roles %d", len(roles))
	}
	var setTotal, upTotal, oddTotal, awakeningTotal, fallbackTotal, charmTotal uint32
	for role, p := range roles {
		pts, value, e := sets.Analyze(p.set, g)
		if e != nil {
			t.Fatalf("role %d: %v", role, e)
		}
		setTotal += value
		upTotal += p.upgrade
		oddTotal += p.odd
		awakeningTotal += p.awakening
		fallbackTotal += p.fallback
		charmTotal += p.charm
		if role == 1 {
			t.Logf("role1 current points=%d set=%d native-reference upgrade=%d jade options=%d awakening=%d native-reference fallback=%d quick charm=%d", pts, value, p.upgrade, p.odd, p.awakening, p.fallback, p.charm)
			if pts != 2555 || value != 23000 || p.upgrade != 6342 || p.odd != 304 || p.awakening != 1500 || p.fallback != 1021 || p.charm != 240 {
				t.Fatal("actual role1 snapshot differs")
			}
		}
	}
	t.Logf("role1 PVF intrinsic=%d, zero base kinds all roles=%v", baseSample, zeroKinds)
	t.Logf("71 characters: set=%d reference upgrade=%d real jade option=%d awakening=%d native-reference fallback=%d quick charm=%d", setTotal, upTotal, oddTotal, awakeningTotal, fallbackTotal, charmTotal)
}
