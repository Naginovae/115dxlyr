package adminweb

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

func TestGMRejectsInvalidGrowth(t *testing.T) {
	r := 0
	s := &Server{Direct: true, Amplification: &catalog.Amplification{
		RarityNames: []string{"common"}, RarityWeights: map[string]float64{"common": 1},
		OptionNames: map[int]string{3: "str"}, BaseValues: map[string]float64{"str": 5},
	}}
	for _, v := range []Item{
		{ID: 1, Kind: "[material]", Stackable: true},
		{ID: 2, Kind: "[weapon avatar]"},
		{ID: 3, Kind: "[title name]"},
		{ID: 4, Kind: "[artifact red]"},
		{ID: 5, Kind: "[creature]"},
		{ID: 6, Kind: "[weapon]", Stackable: true},
	} {
		v.Rarity = &r
		for _, lv := range [][2]byte{{1, 0}, {0, 3}, {31, 3}} {
			if _, err := s.resolveGrowth(v, 1, lv[0], lv[1]); err == nil {
				t.Fatal("accepted growth", v, lv)
			}
		}
	}
	v := Item{ID: 27001, Kind: "[weapon]", Rarity: &r}
	for _, lv := range [][2]byte{{32, 0}, {32, 3}, {31, 5}, {0, 255}} {
		if _, err := s.resolveGrowth(v, 1, lv[0], lv[1]); err == nil {
			t.Fatal("out-of-range growth", lv)
		}
	}
	if a, err := s.resolveGrowth(v, 1, 0, 3); err != nil || a.AmplifyType != 3 || a.AmplifyValue != 5 || !a.Equipment {
		t.Fatal("failed +0 amplification", a, err)
	}
}

func TestGMEquipmentGrowthRoundTrip(t *testing.T) {
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("requires CN script cache and item index")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx := t.Context()
	index, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro&immutable=1")
	check(err)
	defer index.Close()
	cache, err := pvf.OpenScriptCache(filepath.Join(dir, "scripts-conquest.db"))
	check(err)
	amp, err := GMAmplification(cache)
	check(cache.Close())
	check(err)
	path := filepath.Join(t.TempDir(), "gm-growth.sqlite")
	st, err := characters.Open(path)
	check(err)
	defer func() { _ = st.Close() }()
	check(st.OpenGameplay(ctx))
	check(st.OpenQuestsAndWallets(ctx))
	check(st.OpenMail(ctx))
	role, err := st.Create(ctx, "发放成长测试", 0, make([]byte, 12))
	check(err)
	raw, err := sql.Open("sqlite", path)
	check(err)
	_, err = raw.Exec("CREATE TABLE character_initial_state(character_id INTEGER PRIMARY KEY);INSERT INTO character_initial_state VALUES(1)")
	check(err)
	check(raw.Close())
	s := &Server{Store: st, Index: index, Amplification: amp, Host: "127.0.0.1:18088",
		Token: "gm-test", Direct: true, CNMail: true, PermanentItems: true}
	post := func(op, key, fields string, want int) {
		t.Helper()
		body := fmt.Sprintf(`{"Key":"equipment-growth-%s","Role":%d,%s}`, key, role.ID, fields)
		req := httptest.NewRequest("POST", "http://"+s.Host+"/api/"+op, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+s.Token)
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s = %d, want %d: %s", key, w.Code, want, w.Body.String())
		}
	}
	// Direct batch: two common weapons, one epic coat, no client-supplied
	// stat value. The same key must not create additional equipment.
	batch := `"Items":[{"Item":27001,"Count":2,"Reinforcement":31,"AmplifyType":1},{"Item":100051282,"Count":1,"Reinforcement":31,"AmplifyType":4}]`
	post("grant", "first", batch, 200)
	post("grant", "first", batch, 200)
	post("grant", "first", strings.Replace(batch, `"AmplifyType":1`, `"AmplifyType":2`, 1), 400)
	post("grant", "invalid", strings.Replace(batch, `"AmplifyType":4`, `"AmplifyType":5`, 1), 400)
	post("grant", "fake", strings.Replace(batch, `"AmplifyType":4`, `"AmplifyType":4,"AmplifyValue":123`, 1), 400)
	post("grant", "plain", `"Items":[{"Item":27001,"Count":1,"Reinforcement":31}]`, 200)
	for opt := 0; opt <= 4; opt++ {
		body := fmt.Sprintf(`"Item":27001,"Count":1,"Body":"装备","Reinforcement":31,"AmplifyType":%d`, opt)
		post("mail", fmt.Sprint("mail-", opt), body, 200)
		post("mail", fmt.Sprint("mail-", opt), body, 200)
	}
	mails, err := st.PendingCNMail(ctx, role.ID, true)
	check(err)
	if len(mails) != 5 {
		t.Fatal("mail count", len(mails))
	}
	var ids []uint64
	for opt, m := range mails {
		p, err := gamewire.CNMailList([]characters.CNMail{m})
		check(err)
		row := gamewire.StoredItemRecord(m.Attachment.EquipmentItem(9))
		if !bytes.Contains(p, row[:]) || row[10] != 31 || row[19] != byte(opt) {
			t.Fatal("incorrect preview", opt)
		}
		ids = append(ids, m.ID)
	}
	check(st.ClaimCNMail(ctx, role.ID, ids, true))
	items, err := st.Items(ctx, role.ID)
	check(err)
	if len(items) != 9 {
		t.Fatal("unexpected direct or mail grant", len(items))
	}
	for _, it := range items {
		if len(it.State) != 212 {
			t.Fatal("missing 212-byte record", it.Template, len(it.State))
		}
		if it.Template == 27001 && it.State[19] == 3 || it.Template == 100051282 {
			_, err = st.SwapEquipmentSlots(ctx, role.ID, 0, it.Slot, 3, map[uint32]uint16{27001: 12, 100051282: 14}[it.Template], it.Template, 0)
			check(err)
		}
	}
	check(st.Close())
	st, err = characters.Open(path)
	check(err)
	items, err = st.Items(ctx, role.ID)
	check(err)
	var got [5]int
	worn := 0
	for _, it := range items {
		row := gamewire.StoredItemRecord(it)
		meta, err := gamewire.ReadItemStateMetadata(row[:])
		check(err)
		want := uint16(5)
		if meta.AmplifyType == 0 {
			want = 0
		} else if it.Template == 100051282 {
			want = 7
		}
		if meta.Reinforcement != 31 || meta.AmplifyValue != want || meta.AmplifyType > 4 || meta.Slot != it.Slot {
			t.Fatal("growth changed after relogin", meta)
		}
		got[meta.AmplifyType]++
		if it.Space == 3 {
			worn++
			detail, err := gamewire.EquipmentDetailSection([]gamewire.SpaceRow{{Record: row}})
			check(err)
			if detail[10] != 31 || detail[38] != meta.AmplifyType || binary.LittleEndian.Uint16(detail[39:]) != want {
				t.Fatal("invalid worn equipment", meta)
			}
		}
	}
	if got != [5]int{2, 3, 1, 1, 2} || worn != 2 {
		t.Fatal(got, worn)
	}
}
