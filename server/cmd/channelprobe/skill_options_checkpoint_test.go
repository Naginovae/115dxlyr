package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/gamewire"
	"dnflocal/internal/pvf"
)

// Replay the three separate learning paths on copies of the same
// third-awakened CN checkpoint. Nothing writes to the supplied save.
func TestCNSkillOptionsCheckpoint(t *testing.T) {
	save, dir := os.Getenv("DNF_TEST_VP_SAVE"), os.Getenv("DNF_TEST_CATALOG_DIR")
	if save == "" || dir == "" {
		t.Skip("requires a third-awakened 115 character and matching catalog")
	}
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	packet := func(s string) []byte { t.Helper(); v, e := hex.DecodeString(s); check(e); return v }
	onlyEnhancement := packet("00000000011b000100000000650001000000006600010000000000c124d5a000")
	custom := packet("00000000010f0001000000001b000100000000660001000000000109000100000001000f000200000001001b000200000001006600020000000100f800010000000100f85519bc00")
	auto := packet("000c15000132340000161a0000020e00000a0c00002e0500000cba00000a0d0000011100000a1000001302000002aa0000010101010f0001000000001b000100000000660001000000000109000100000001000f000200000001001b000200000001006600020000000100f80001000000010059b9dcc700")
	ctx := t.Context()
	original, e := os.ReadFile(save)
	check(e)
	path := filepath.Join(t.TempDir(), "replay.sqlite")
	check(os.WriteFile(path, original, 0600))
	db, e := characters.Open(path)
	check(e)
	defer func() { db.Close() }()
	// The original VP snapshot predates the equipment and creature tables.
	// Apply the same gameplay migrations as login on the temporary copy.
	check(db.OpenGameplay(ctx))
	roles, e := db.List(ctx)
	check(e)
	pos := slices.IndexFunc(roles, func(r characters.Role) bool {
		return r.Profession == 11 && r.Growth == 1 && r.Level == 115 && r.Awakening == 3
	})
	if pos < 0 {
		t.Fatal("missing third awakened female Slayer")
	}
	r := roles[pos]
	qc, e := catalog.LoadQuests(filepath.Join(dir, "quests.json"))
	check(e)
	src := qc.Source.Checksum
	c, e := catalog.LoadStarter(filepath.Join(dir, "starter.json"), src)
	check(e)
	g, e := catalog.LoadGameplay(filepath.Join(dir, "gameplay.json"), src)
	check(e)
	h, e := catalog.LoadHotbar(filepath.Join(dir, "initial-hotbar.json"), src)
	check(e)
	p, e := c.Profession(r.Profession)
	check(e)
	read := func() [2]characters.SkillOptions {
		t.Helper()
		o, err := db.LoadSkillOptions(ctx, r, src)
		check(err)
		return o
	}
	points := func() [2]uint16 {
		t.Helper()
		v, err := db.RemainingSkillPoints(ctx, r.ID, r.Level, g)
		check(err)
		return v
	}
	originalItems, e := db.Items(ctx, r.ID)
	check(e)
	a, e := pvf.OpenScriptCache(filepath.Join(dir, "scripts.db"))
	check(e)
	defer a.Close()
	a.SetPermanentItems(true)
	lookup, e := catalog.NewPVFEquipmentLookup(a)
	check(e)
	oldItem, oldFame := itemByTemplate, fameByTemplate
	itemByTemplate = lookup.Item
	fameByTemplate = func(id uint32) (uint32, error) { return g.EquipmentFame(id, lookup) }
	defer func() { itemByTemplate, fameByTemplate = oldItem, oldFame }()
	fame, missing := wornFame(originalItems)
	if fame != 120760 || len(missing) > 0 {
		t.Fatalf("worn fame %d missing %v", fame, missing)
	}
	r.Worn, r.Fame = originalItems, fame
	roster, e := characters.List([]characters.Role{r})
	check(e)
	if !bytes.Contains(roster, binary.LittleEndian.AppendUint32(nil, fame)) {
		t.Fatal("roster missing corrected fame")
	}
	start := points()
	if start != [2]uint16{2410, 2410} {
		t.Fatalf("wrong starting SP %v", start)
	}
	trees, _, e := loadRoleSkillTrees(db, r, c, g, h)
	check(e)
	base, e := gamewire.UserInfoAddition565(uint16(r.ID), p.Attributes, trees)
	check(e)
	old := read()
	if old[0].Points != 5 || old[1].Points != 5 {
		t.Fatal("missing initial VP")
	}
	check(gamewire.SetActorDetailSkillOptions565(base, old))
	apply := func(body []byte) []byte {
		t.Helper()
		next, packets, err := purchaseSkillPlan(db, r, c, g, h, trees, body, base)
		check(err)
		trees = next
		if len(packets) != 3 || packets[0].ID != 29 || packets[0].Body[0] != 1 || packets[1].ID != 19 || packets[2].ID != 37 {
			t.Fatal("incomplete skill reply")
		}
		want, err := gamewire.SkillInfoWithOptions(r.Level, next, points(), read())
		check(err)
		if !bytes.Equal(packets[1].Body, want) {
			t.Fatal("skill refresh lost customizations")
		}
		return packets[0].Body
	}
	reject := func(body []byte) {
		t.Helper()
		before, sp, oldBase := read(), points(), bytes.Clone(base)
		levels, e := db.LoadLearnedSkills(ctx, r.ID, src)
		check(e)
		if _, _, err := purchaseSkillPlan(db, r, c, g, h, trees, body, base); err == nil {
			t.Fatal("invalid options accepted")
		}
		after, e := db.LoadLearnedSkills(ctx, r.ID, src)
		check(e)
		if !reflect.DeepEqual(before, read()) || points() != sp || !reflect.DeepEqual(levels, after) || !bytes.Equal(base, oldBase) {
			t.Fatal("rejected request mutated state")
		}
	}
	wrongPage := bytes.Clone(custom)
	wrongPage[0] = 1
	reject(wrongPage)
	invalid := bytes.Clone(auto)
	invalid[5+48] = 149
	reject(invalid) // third awakening active has no variation block
	duplicate := bytes.Clone(auto)
	duplicate[5+48] = 27
	reject(duplicate)
	ack := apply(onlyEnhancement)
	if o := read()[0]; o.Points != 5 || !bytes.Equal(o.Enhancement, onlyEnhancement[5:26]) || points() != start || !bytes.Contains(ack, o.Enhancement) {
		t.Fatalf("enhancement-only request failed: %x", ack)
	}
	ack = apply(custom)
	full := read()
	if full[0].Points != 0 || !bytes.Equal(full[0].Evolution, custom[27:67]) || !bytes.Equal(full[0].Enhancement, custom[5:26]) || !reflect.DeepEqual(full[1], old[1]) || points() != start || !bytes.Contains(ack, full[0].Evolution) {
		t.Fatalf("invalid customization response: %x", ack)
	}
	apply(onlyEnhancement)
	if !bytes.Equal(read()[0].Evolution, full[0].Evolution) {
		t.Fatal("missing section erased existing selections")
	}
	clearOne := bytes.Clone(custom)
	copy(clearOne[27:35], old[0].Evolution[:8])
	apply(clearOne)
	if read()[0].Points != 1 || points() != start {
		t.Fatal("refund should restore exactly one VP")
	}
	ack = apply(auto)
	end := points()
	if !reflect.DeepEqual(read(), full) || ack[6] != 12 || binary.LittleEndian.Uint16(ack[2:]) != end[0] || end[0] >= start[0] || end[0] != end[1] {
		t.Fatalf("auto failed, SP=%v ack=%x", end, ack)
	}
	levels := map[uint16]byte{}
	for _, s := range trees[0] {
		levels[s.ID] = s.Level
	}
	if levels[21] != 1 || levels[52] != 23 || levels[12] != 46 || levels[16] != 20 || levels[170] != 1 {
		t.Fatalf("auto rank changes incorrect: %v", levels)
	}
	check(db.Close())
	db, e = characters.Open(path)
	check(e)
	if !reflect.DeepEqual(read(), full) || points() != end {
		t.Fatal("SP/VP/options changed after re-opening")
	}
	state, e := db.EnsureInitial(ctx, r, c)
	check(e)
	state.Learned, e = db.LoadLearnedSkills(ctx, r.ID, src)
	check(e)
	state.RemainingSP = end
	state.SkillOptions = read()
	layout, e := db.LoadSkillLayout(ctx, r.ID, src)
	check(e)
	plan, e := prepareEntry(r, state, c, h, layout)
	check(e)
	restored, info, e := loadRoleSkillTrees(db, r, c, g, h)
	check(e)
	var detail []byte
	for _, pkt := range plan {
		if pkt.Name == "actor_detail" {
			detail = pkt.Body
		}
		if pkt.Name == "initial_skills" && !bytes.Equal(pkt.Body, info) {
			t.Fatal("re-entry skill message differs")
		}
	}
	if !reflect.DeepEqual(storedSkillLayout(restored), storedSkillLayout(trees)) {
		t.Fatal("saved shortcut layout missing")
	}
	xp, e := db.TotalExperience(ctx, r.ID)
	check(e)
	for _, initial := range [][]byte{base, detail} {
		refreshed, e := equipmentDetailBody(initial, r.ID, originalItems, restored, xp)
		check(e)
		if binary.LittleEndian.Uint32(refreshed[26:]) != 120760 {
			t.Fatal("incorrect panel fame")
		}
		withoutTitle := slices.DeleteFunc(slices.Clone(originalItems), func(item characters.Item) bool { return item.Space == 3 && item.Slot == 13 })
		bare, e := equipmentDetailBody(initial, r.ID, withoutTitle, restored, xp)
		check(e)
		if binary.LittleEndian.Uint32(bare[26:]) != 28 {
			t.Fatal("removed title still contributed fame")
		}
		if !bytes.Contains(refreshed, full[0].Evolution[:7]) || !bytes.Contains(refreshed, full[0].Enhancement[:6]) {
			t.Fatal("equipment refresh dropped skill choices")
		}
	}
	items, e := db.Items(ctx, r.ID)
	check(e)
	if !reflect.DeepEqual(originalItems, items) {
		t.Fatal("skills altered equipment")
	}
	after, e := os.ReadFile(save)
	check(e)
	if !bytes.Equal(original, after) {
		t.Fatal("modified input save")
	}
	t.Logf("3 enhancements, 5 evolutions and automatic 12-rank batch restored, SP %v -> %v, VP %d/%d, worn fame %d", start, end, full[0].Points, full[1].Points, fame)
}
