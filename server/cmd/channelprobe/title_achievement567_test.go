package main

import (
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestTitleAchievementProgressReplay567(t *testing.T) {
	s, e := characters.Open(filepath.Join(t.TempDir(), "titles.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	r, e := s.Create(t.Context(), "Title", 0, make([]byte, 10))
	if e != nil {
		t.Fatal(e)
	}
	rules := catalog.TitleAchievementRules567{Source: "fixture", Counts: map[uint32]uint16{51: 5}}
	var p titleProgressSession567
	b := make([]byte, 8)
	binary.LittleEndian.PutUint32(b, 51)
	binary.LittleEndian.PutUint32(b[4:], 2)
	first, e := p.progress(s, r.ID, rules, 12, b)
	if e != nil || first[5] != 3 {
		t.Fatal(first, e)
	}
	second, e := p.progress(s, r.ID, rules, 12, b)
	if e != nil || second[5] != 3 {
		t.Fatal(second, e)
	}
	if _, e = p.progress(s, r.ID, rules, 13, b); e != nil {
		t.Fatal(e)
	}
	done, e := p.progress(s, r.ID, rules, 14, b)
	if e != nil || done[5] != 0 {
		t.Fatal(done, e)
	}
	again, e := p.progress(s, r.ID, rules, 15, b)
	if e != nil || again[5] != 0 {
		t.Fatal(again, e)
	}
	rows, e := s.TitleAchievements567(t.Context(), r.ID, rules)
	if e != nil || len(rows) != 1 || rows[0].Remaining != 0 {
		t.Fatal(rows, e)
	}
	sync, e := gamewire.TitleAchievementSync567(rows)
	if e != nil || len(sync) != 32 || binary.LittleEndian.Uint32(sync) != 1 {
		t.Fatal(sync, e)
	}
}
func TestTitleAchievementActualSource567(t *testing.T) {
	path := os.Getenv("DNF_TEST_TITLE_COPY")
	dir := os.Getenv("DNF_TEST_567_BASE")
	if path == "" || dir == "" {
		t.Skip("requires isolated copy")
	}
	q, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	rules, e := catalog.BuildTitleAchievementRules567(q, "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7")
	if e != nil || len(rules.Counts) != 102 {
		t.Fatal(len(rules.Counts), e)
	}
	s, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	roles, e := s.List(t.Context())
	if e != nil {
		t.Fatal(e)
	}
	done, pending := 0, 0
	for _, r := range roles {
		v, e := s.TitleAchievements567(t.Context(), r.ID, rules)
		if e != nil {
			t.Fatal(e)
		}
		for _, x := range v {
			if x.Remaining == 0 {
				done++
			} else {
				pending++
			}
		}
		b, e := gamewire.TitleAchievementSync567(v)
		if e != nil || binary.LittleEndian.Uint32(b) != uint32(len(v)) {
			t.Fatal(e)
		}
	}
	if done != 92 || pending != 5 {
		t.Fatal(done, pending)
	}
	t.Logf("catalog=%d completed=%d in-progress=%d", len(rules.Counts), done, pending)
}

// Replay all ten native conditional requests from stage51 against a copy of
// the actual stage52 save. Negative tests change only a new temporary database.
func TestTitleConditionActual567(t *testing.T) {
	source := os.Getenv("DNF_TEST_TITLE_CONDITION_SAVE")
	dir := os.Getenv("DNF_TEST_567_BASE")
	capture := os.Getenv("DNF_TEST_TITLE_CONDITION_CAPTURE")
	if source == "" || dir == "" || capture == "" {
		t.Skip("requires authentic snapshot, PVF and capture")
	}
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	if e != nil {
		t.Fatal(e)
	}
	r, e := catalog.BuildTitleAchievementRules567(qc, qc.Source.Checksum)
	if e != nil || len(r.Conditions) != 10 || len(r.Counts) != 102 {
		t.Fatal(len(r.Conditions), len(r.Counts), e)
	}
	// Authored rule drift must not silently create an unverified completion.
	bad := qc.Quests[6565]
	bad.Script.SHA256 = "wrong"
	qc.Quests[6565] = bad
	if _, e = catalog.BuildTitleAchievementRules567(qc, qc.Source.Checksum); e == nil {
		t.Fatal("accepted altered conditional source")
	}
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	if e != nil {
		t.Fatal(e)
	}
	defer a.Close()
	a.SetPermanentItems(true)
	gear, e := catalog.NewPVFEquipmentLookup(a)
	if e != nil {
		t.Fatal(e)
	}
	paths, e := filepath.Glob(filepath.Join(capture, "*-id-409.bin.decrypted"))
	if e != nil {
		t.Fatal(e)
	}
	requests := map[uint32][]byte{}
	for _, p := range paths {
		b, e := os.ReadFile(p)
		if e != nil {
			t.Fatal(e)
		}
		id, d, e := gamewire.ParseTitleAchievement567(b)
		if e != nil {
			t.Fatal(e)
		}
		if _, ok := r.Conditions[id]; ok {
			if d != 1 {
				t.Fatal("unexpected capture delta", id, d)
			}
			requests[id] = b
		}
	}
	if len(requests) != 10 {
		t.Fatal("missing captured objectives", len(requests))
	}
	original, e := os.ReadFile(source)
	if e != nil {
		t.Fatal(e)
	}
	for _, negative := range []bool{false, true} {
		label := "actual"
		if negative {
			label = "unfulfilled"
		}
		t.Run(label, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), "snapshot.sqlite")
			if e = os.WriteFile(p, original, 0600); e != nil {
				t.Fatal(e)
			}
			if negative {
				db, e := sql.Open("sqlite", p)
				if e != nil {
					t.Fatal(e)
				}
				for _, q := range []string{
					"UPDATE characters SET awakening=0 WHERE id=1",
					"DELETE FROM items WHERE character_id=1 AND space=3 AND slot IN (12,21)",
					"DELETE FROM items WHERE character_id=1 AND space=1",
					"UPDATE items SET template=401550235 WHERE character_id=1 AND space=3 AND slot=0",
					"UPDATE account_material_native SET quantity=0 WHERE account=(SELECT account FROM characters WHERE id=1) AND template IN (3033,10158124)",
				} {
					if _, e = db.Exec(q); e != nil {
						t.Fatal(q, e)
					}
				}
				db.Close()
			}
			s, e := characters.Open(p)
			if e != nil {
				t.Fatal(e)
			}
			defer s.Close()
			before, e := s.TitleAchievements567(t.Context(), 1, r)
			if e != nil {
				t.Fatal(e)
			}
			var session titleProgressSession567
			var seq uint16
			want := byte(0)
			if negative {
				want = 1
			}
			for id, b := range requests {
				seq++
				for _, n := range []uint16{seq, seq, seq + 100} {
					out, e := session.progress(s, 1, r, n, b, gear.Item)
					if e != nil || len(out) != 16 || out[5] != want {
						t.Fatalf("quest%d rem=%x err=%v want=%d", id, out, e, want)
					}
				}
			}
			after, e := s.TitleAchievements567(t.Context(), 1, r)
			if e != nil {
				t.Fatal(e)
			}
			added := 0
			for _, x := range after {
				if _, ok := requests[x.Quest]; ok {
					if x.Remaining != 0 {
						t.Fatal(x)
					}
					added++
				}
			}
			if negative {
				if added != 0 || len(after) != len(before) {
					t.Fatal("unfulfilled condition was persisted", added)
				}
			} else {
				if added != 10 || len(after) != len(before)+10 {
					t.Fatal(added, len(before), len(after))
				}
			}
		})
	}
}
