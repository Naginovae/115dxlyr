package main

import (
	"bytes"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"golang.org/x/text/encoding/simplifiedchinese"
)

func TestSummonerPresetChatCN(t *testing.T) {
	raw, err := simplifiedchinese.GBK.NewEncoder().String("召唤师自动加点")
	if err != nil {
		t.Fatal(err)
	}
	body := make([]byte, 32)
	body[1], body[7] = 5, byte(len(raw))
	copy(body[11:], raw)
	for _, ch := range []byte{0, 2, 3, 7} {
		body[0] = ch
		if summonerPresetChat(body, 5) != (ch == 0 || ch == 2) || summonerPresetChat(body, 8) ||
			summonerPresetChat(body[:16], 5) || (activityChat(body, 5) != "") != (ch == 0 || ch == 3) {
			t.Fatalf("wrong chat filter %d", ch)
		}
	}
	body[0], body[31] = 0, 1
	if summonerPresetChat(body, 5) {
		t.Fatal("accepted malformed command")
	}
}

func TestSkillPage567Replay(t *testing.T) {
	dir := os.Getenv("DNF_TEST_567_BASE")
	if dir == "" {
		dir = "../../catalogs/cn-permanent"
	}
	if _, e := os.Stat(filepath.Join(dir, "starter.json")); os.IsNotExist(e) {
		t.Skip("requires CN starter and gameplay catalogs")
	}
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	decode := func(s string) []byte { t.Helper(); b, e := hex.DecodeString(s); check(e); return b }
	ctx := t.Context()
	const src = "3e524fac80d5c14ab0f81bf307249d3cfa99077db7d5c552681a4d7fb58170a7"
	old, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(e)
	c, e := old.WithSkillRules567()
	check(e)
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(e)
	h, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	check(e)
	total, e := g.LevelSP(115)
	check(e)
	if total != 19320 {
		t.Fatal(total)
	}
	for i, p := range c.Professions {
		for _, test := range []struct {
			p    catalog.Profession
			want uint32
		}{{p, 0}, {old.Professions[i], 50}} {
			got, err := test.p.SkillLearningCost(170, 0, 1, 0, 115, 0, map[uint16]byte{169: 1})
			check(err)
			if got != test.want {
				t.Fatalf("job %d backstep cost %d", p.ID, got)
			}
		}
	}

	// Reproduce the two real C29 sequences using disposable characters.
	sword := decode("001e720000047100000b7000000602010012ef00000deb000015f60000010900002661000017ec00001c5b0000164900002448000001690000016e00000a6d00002b440000026c00002e2600000a1f00000105010005ba0000016b00003031000001210000091b000013110000011000000162000025aa0000010101016d000100000000eb000100000000ec00010000000001090001000000010049000200000001006100010000000100eb00010000000100ec00020000000100dc04cff700")
	first := decode("000159010001000000008f6a47c70000")
	berserk := decode("001959010004540100085301000d3e010015ed000017e900000f5c01001af90000011701001f5a0000184c0000131800002e1700000a67000029510000091601002b4f00002b2800000a1f0000015a010002220000011300000a0a00000108000001aa00000101010117010200000000ed0001000000003e010100000000014f00010000000100ed00010000000100160102000000010017010200000001003e010200000001002e6579cb0000000000")
	custom := decode("0013590100045301000d540100083e010015ed0000175c01001ae900000f1701001ff90000015a0000184c0000130a0000012800000a1800002e4f00002b1700000a67000029510000261601000d0000000003ff474f0000")
	reassign := decode("00085100011d1601001e1f0000015a010002220000011300000a08000001aa00000101010117010200000000ed0001000000003e010100000000014f00010000000100ed00010000000100160102000000010017010200000001003e0102000000010037f84e1700")
	path := filepath.Join(t.TempDir(), "skills.sqlite")
	db, e := characters.Open(path)
	check(e)
	defer func() { db.Close() }()
	db.EnableSkillEnhancement567()
	check(db.OpenGameplay(ctx))
	check(db.OpenLearnedSkills(ctx))
	// The SQLite test hook changes journal mode on open. Seed fixtures only
	// while the Store is closed, as in an offline import.
	seed := func(query string, args ...any) {
		t.Helper()
		check(db.Close())
		raw, err := sql.Open("sqlite", path)
		check(err)
		_, err = raw.Exec(query, args...)
		check(err)
		check(raw.Close())
		db, err = characters.Open(path)
		check(err)
		db.EnableSkillEnhancement567()
	}
	create := func(name string, job, growth byte) characters.Role {
		t.Helper()
		opts := make([]byte, 12)
		opts[4], opts[6] = 255, growth
		role, err := db.Create(ctx, name, job, opts)
		check(err)
		_, err = db.EnsureInitial(ctx, role, c)
		check(err)
		_, _, err = db.AddExperience(ctx, role.ID, name+"-115", g.ExperienceForLevel(115), g.Level)
		check(err)
		seed("UPDATE characters SET awakening=3 WHERE id=?", role.ID)
		role.Level, role.Awakening = 115, 3
		return role
	}
	r := create("Sword", 0, 1)
	check(db.ReplaceSkillCommands(ctx, r.ID, map[uint16][]byte{9: {8}}))
	trees, _, e := loadRoleSkillTrees(db, r, c, g, h)
	check(e)
	initial := trees
	baseline, e := gamewire.UserInfoAddition565(uint16(r.ID), c.Professions[0].Attributes, trees)
	check(e)
	points := func() uint16 {
		t.Helper()
		sp, err := db.RemainingSkillPoints(ctx, r.ID, 115, g)
		check(err)
		if sp[0] != sp[1] {
			t.Fatal("split SP")
		}
		return sp[0]
	}
	apply := func(op uint16, b []byte, want uint16) {
		t.Helper()
		next, packets, err := skillPagePlan(op, db, r, c, g, h, trees, b, baseline)
		check(err)
		if len(packets) != 3 || packets[0].ID != op || packets[0].Body[0] != 1 || packets[1].ID != 19 || packets[2].ID != 37 || points() != want || binary.LittleEndian.Uint16(packets[2].Body[13:]) != want || binary.LittleEndian.Uint16(packets[2].Body[15:]) != want {
			t.Fatalf("incorrect C%d response remaining %d expected %d", op, points(), want)
		}
		ack := packets[0].Body
		if op == 483 && !bytes.Equal(ack, []byte{1, b[0], b[1], 0x9e, 0xe0, 0x81, 0x24, 0x3e}) {
			t.Fatalf("reset ack %x", ack)
		}
		if op == 29 && (ack[6] != b[1] || binary.LittleEndian.Uint16(ack[2:]) != want || ack[7+5*int(b[1])] != b[2+4*int(b[1])]) {
			t.Fatal("wrong purchase result")
		}
		loaded, info, err := loadRoleSkillTrees(db, r, c, g, h)
		check(err)
		if !reflect.DeepEqual(next, loaded) || !bytes.Equal(info, packets[1].Body) {
			t.Fatal("N19 or layout changed on reload")
		}
		trees = next
	}
	reset := decode("0000070000000000")
	// The old catalog overcharges by exactly 50 SP. Reject the whole plan.
	if _, _, err := purchaseSkillPlan(db, r, old, g, h, trees, sword); err == nil || points() != total {
		t.Fatal("old over-budget purchase succeeded")
	}
	apply(29, decode("00015b00000100000000ccfdc9b30000"), total-30)
	apply(483, reset, total)
	if !reflect.DeepEqual(trees, initial) {
		t.Fatal("reset deleted free grants")
	}
	apply(29, sword, 0)
	opts, e := db.LoadSkillOptions(ctx, r, src)
	check(e)
	if opts[0].Points != 0 || opts[1].Points != 5 || !bytes.Equal(opts[0].Enhancement, sword[125:146]) {
		t.Fatal("auto options missing")
	}
	if _, _, err := purchaseSkillPlan(db, r, c, g, h, trees, sword); err == nil || points() != 0 {
		t.Fatal("duplicate SP purchase succeeded")
	}
	check(db.Close())
	db, e = characters.Open(path)
	check(e)
	db.EnableSkillEnhancement567()
	persisted, _, e := loadRoleSkillTrees(db, r, c, g, h)
	check(e)
	if points() != 0 || !reflect.DeepEqual(persisted, trees) {
		t.Fatal("lost automatic ranks on reconnect")
	}
	// A failed shortcut write must restore the ranks and VP deleted earlier in the same transaction.
	seed("CREATE TRIGGER fail_layout BEFORE UPDATE ON skill_layout BEGIN SELECT RAISE(ABORT, 'fixture layout write failed'); END")
	oldDetail := bytes.Clone(baseline)
	if _, _, err := skillPagePlan(483, db, r, c, g, h, trees, reset, baseline); err == nil {
		t.Fatal("layout failure ignored")
	}
	unchanged, e := db.LoadSkillOptions(ctx, r, src)
	check(e)
	if points() != 0 || !reflect.DeepEqual(opts, unchanged) || !bytes.Equal(baseline, oldDetail) {
		t.Fatal("failed reset was partially applied")
	}
	seed("DROP TRIGGER fail_layout")
	apply(483, decode("0101070000000000"), 0)
	if !reflect.DeepEqual(trees[0], persisted[0]) {
		t.Fatal("page 1 reset changed page 0")
	}
	apply(483, reset, total)
	apply(483, reset, total)
	opts, e = db.LoadSkillOptions(ctx, r, src)
	check(e)
	commands, e := db.SkillCommands(ctx, r.ID)
	check(e)
	if !reflect.DeepEqual(trees, initial) || opts[0].Points != 5 || !bytes.Equal(opts[0].Enhancement, opts[1].Enhancement) || !bytes.Equal(commands[9], []byte{8}) {
		t.Fatal("reset lost grants or commands, or kept options")
	}
	// Historical #170 must remain learned while its old SP debit is removed once.
	seed("INSERT INTO learned_skills VALUES(?,0,170,1,50,?)", r.ID, src)
	for _, want := range []int64{1, 0} {
		n, err := db.ReconcileBackstep567(ctx, c)
		check(err)
		if n != want || points() != total {
			t.Fatal("wrong refund", n, points())
		}
	}
	saved, e := db.LoadLearnedSkills(ctx, r.ID, src)
	check(e)
	if len(saved[0]) != 1 || saved[0][0].Level != 1 || saved[0][0].ID != 170 {
		t.Fatal("refund removed skill")
	}
	apply(483, reset, total)
	apply(29, sword, 0)

	r = create("Berserk", 0, 3)
	// The second recording had the active +5 skill learning contract.
	rules := catalog.ShopContracts{ByItem: map[uint32]catalog.ShopContract{1: {Type: catalog.ContractSkill, Seconds: 3600}}, SkillLevels: 5}
	check(db.OpenShopContracts(ctx, rules))
	seed("INSERT INTO account_shop_contracts_cn VALUES('local-stage1',?,unixepoch()+3600)", catalog.ContractSkill)
	check(db.OpenShopContracts(ctx, rules))
	trees, _, e = loadRoleSkillTrees(db, r, c, g, h)
	check(e)
	baseline = nil
	apply(29, first, total-200)
	apply(29, berserk, 5)
	apply(483, reset, total)
	apply(29, first, total-200)
	apply(29, custom, 35)
	apply(29, reassign, 5)

	// A missing client preview may be followed by an explicit town command.
	// Exercise the real purchase transaction, both contract states, a second
	// invocation, and the reconnect notifications for the first page.
	for _, tc := range []struct {
		name string
		want uint16
	}{{"Summoner", 0}, {"NoBoost", 1280}} {
		r = create(tc.name, 3, 2)
		if tc.want != 0 {
			seed("DELETE FROM account_shop_contracts_cn")
		}
		check(db.OpenShopContracts(ctx, rules))
		trees, _, e = loadRoleSkillTrees(db, r, c, g, h)
		check(e)
		req := db.SummonerPreset567(ctx, r.ID)
		if len(req.Changes) != 34 || len(req.Enhancement) != 21 || len(req.Evolution) != 40 {
			t.Fatal("incomplete summoner preset")
		}
		next, packets, err := applySkillRequest(29, 0, req, db, r, c, g, h, trees)
		check(err)
		if len(packets) != 3 || packets[1].ID != 19 || packets[2].ID != 37 || points() != tc.want {
			t.Fatalf("%s refresh or SP mismatch, remaining=%d", tc.name, points())
		}
		seed("SELECT 1")
		check(db.OpenShopContracts(ctx, rules))
		again, body, err := loadRoleSkillTrees(db, r, c, g, h)
		check(err)
		if !reflect.DeepEqual(again, next) || !bytes.Equal(body, packets[1].Body) {
			t.Fatal("summoner build lost on reconnect")
		}
		learned, err := db.LoadLearnedSkills(ctx, r.ID, src)
		check(err)
		found := false
		for _, sk := range learned[0] {
			if sk.ID == 423 && sk.Level == 1 && sk.Spent == 0 {
				found = true
			}
		}
		if !found || len(learned[1]) != 0 {
			t.Fatal("Blink grant or page isolation failed")
		}
		_, _, err = applySkillRequest(29, 0, req, db, r, c, g, h, again)
		if err != characters.ErrPresetInUse || points() != tc.want {
			t.Fatalf("preset replaced a saved build: %v", err)
		}
	}
}

func TestSkillResetGuardAndReceipt(t *testing.T) {
	for _, b := range [][]byte{nil, {0, 0, 7}, {2, 0, 7, 0, 0, 0, 0, 0}, {0, 2, 7, 0, 0, 0, 0, 0}, {0, 0, 8, 0, 0, 0, 0, 0}, {0, 0, 7, 0, 0, 0, 0, 1}} {
		if _, err := characters.DecodeSkillReset(b); err == nil {
			t.Fatal("bad reset accepted", b)
		}
	}
	var seen skillReceipt
	b := []byte{1, 2}
	seen.remember(2179, 10, b, []byte{1})
	b[0] = 2
	if !seen.match(2179, 10, []byte{1, 2}) || seen.match(2179, 10, b) || seen.match(2179, 11, []byte{1, 2}) || seen.match(29, 10, []byte{1, 2}) {
		t.Fatal("incorrect replay guard")
	}
}
