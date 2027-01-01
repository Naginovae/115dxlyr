package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"dnflocal/internal/catalog"
	"dnflocal/internal/characters"
	"dnflocal/internal/pvf"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"
)

func testCutsceneEmoteSource567(t *testing.T) (*catalog.CutsceneEmoteCatalog567, *catalog.UpgradeTicketCatalog, *pvf.Archive, *sql.DB) {
	t.Helper()
	dir := os.Getenv("DNF_TEST_CATALOG_DIR")
	if dir == "" {
		t.Skip("set DNF_TEST_CATALOG_DIR to current PVF catalog")
	}
	p := filepath.Join(dir, "scripts-conquest.db")
	if _, e := os.Stat(p); os.IsNotExist(e) {
		p = filepath.Join(dir, "scripts.db")
	}
	a, e := pvf.OpenScriptCache(p)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { a.Close() })
	a.SetPermanentItems(true)
	c, e := catalog.NewPVFCutsceneEmoteCatalog567(a)
	if e != nil {
		t.Fatal(e)
	}
	x, e := catalog.ImportUpgradeTicketCatalog(a)
	if e != nil {
		t.Fatal(e)
	}
	d, e := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(dir, "items.db"))+"?mode=ro")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { d.Close() })
	return c, x, a, d
}
func TestCutsceneEmotePVF567(t *testing.T) {
	c, x, a, d := testCutsceneEmoteSource567(t)
	if c.SecondDefault != 100000 || c.FirstDefault != 30000 || !c.Fits(1, 0, 100024) || !c.Fits(1, 10, 430000330) || c.Fits(1, 0, 430000330) || !c.Fits(3, 0, 10082) {
		t.Fatal("wrong native skin family/default")
	}
	jobs := make([]string, 18)
	for j := range jobs {
		v, e := x.SelectionProfessionJob(byte(j))
		if e != nil {
			t.Fatal(e)
		}
		jobs[j] = v
	}
	rows, e := d.Query("SELECT id,source FROM items WHERE kind='[waste]'")
	if e != nil {
		t.Fatal(e)
	}
	defer rows.Close()
	var valid, recognized int
	var failures []string
	for rows.Next() {
		var id uint32
		var path string
		if e = rows.Scan(&id, &path); e != nil {
			t.Fatal(e)
		}
		script, e := catalog.ReadScript(a, path)
		if e != nil || !c.IsRegistration(script) {
			continue
		}
		recognized++
		item, ok := x.StackableDef(id)
		if !ok {
			t.Fatal("missing actual skin consumable", id)
		}
		for _, job := range jobs {
			rule, err := c.Unlock(item, 115, job, true, true, false)
			if err == nil {
				if len(rule.IDs) == 0 || (rule.Page != 1 && rule.Page != 3) {
					t.Fatal("invalid unlock", id)
				}
				valid++
				e = nil
				break
			}
			e = err
		}
		if e != nil {
			failures = append(failures, fmt.Sprintf("%d:%v", id, e))
		}
	}
	if e = rows.Err(); e != nil {
		t.Fatal(e)
	}
	t.Logf("genuine registration sources %d; accepted %d; fail-closed %v", recognized, valid, failures)
	if valid < 1000 || recognized != 1049 || len(failures) > 20 {
		t.Fatal("registration coverage unexpectedly low")
	}
	item, _ := x.StackableDef(10301425)
	if _, e = c.Unlock(item, 115, "[swordman]", true, true, false); e == nil {
		t.Fatal("wrong job allowed")
	}
	if _, e = c.Unlock(item, 115, "[demonic lancer]", true, true, false); e != nil {
		t.Fatal("valid job rejected", e)
	}
	if _, e = c.Unlock(item, 115, "[demonic lancer]", true, false, false); e == nil {
		t.Fatal("dungeon use accepted")
	}
}

func TestCutsceneEmoteActualSave567(t *testing.T) {
	c, _, _, _ := testCutsceneEmoteSource567(t)
	save := os.Getenv("DNF_TEST_MIGRATED_SAVE")
	if save == "" {
		t.Skip("set DNF_TEST_MIGRATED_SAVE to read-only migrated save")
	}
	old, e := sql.Open("sqlite", "file:"+filepath.ToSlash(save)+"?mode=ro")
	if e != nil {
		t.Fatal(e)
	}
	defer old.Close()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "awaken-emote.sqlite")
	store, e := characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	role, e := store.Create(ctx, "SkinTest", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Close(); e != nil {
		t.Fatal(e)
	}
	db, e := sql.Open("sqlite", path)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	_, e = db.Exec(`CREATE TABLE legacy_character(character_id INT,account_id INT);
 CREATE TABLE legacy_character_skin(character_id INT,skin_id INT);
 CREATE TABLE legacy_account_skin(account_id INT,skin_id INT);
 CREATE TABLE legacy_character_skin_cutscene(character_id INT,skin_ids BLOB);
 CREATE TABLE legacy_character_skin_selection_ext(character_id INT,category INT,skin_ids BLOB);`)
	if e != nil {
		t.Fatal(e)
	}
	var legacy int64
	if e = old.QueryRow("SELECT account_id FROM legacy_character WHERE character_id=1").Scan(&legacy); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec("INSERT INTO legacy_character VALUES(?,?)", role.ID, legacy); e != nil {
		t.Fatal(e)
	}
	for _, s := range []struct {
		table, key string
		a, b       int64
	}{
		{"legacy_character_skin", "character_id", 1, role.ID}, {"legacy_account_skin", "account_id", legacy, legacy},
	} {
		rows, e := old.Query("SELECT skin_id FROM "+s.table+" WHERE "+s.key+"=?", s.a)
		if e != nil {
			t.Fatal(e)
		}
		for rows.Next() {
			var id uint32
			if e = rows.Scan(&id); e != nil {
				t.Fatal(e)
			}
			if _, ok := c.Page(id); !ok {
				continue
			}
			if _, e = db.Exec("INSERT INTO "+s.table+" VALUES(?,?)", s.b, id); e != nil {
				t.Fatal(e)
			}
		}
		if e = rows.Err(); e != nil {
			t.Fatal(e)
		}
		rows.Close()
	}
	var raw []byte
	if e = old.QueryRow("SELECT skin_ids FROM legacy_character_skin_cutscene WHERE character_id=1").Scan(&raw); e != nil || len(raw) != 80 {
		t.Fatal("actual saved cutscene", e)
	}
	if _, e = db.Exec("INSERT INTO legacy_character_skin_cutscene VALUES(?,?)", role.ID, raw); e != nil {
		t.Fatal(e)
	}
	if e = db.Close(); e != nil {
		t.Fatal(e)
	}
	store, e = characters.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	if e = store.OpenGameplay(ctx); e != nil {
		t.Fatal(e)
	}
	state, e := store.CutsceneEmotes567(ctx, role.ID, c)
	if e != nil {
		t.Fatal(e)
	}
	if len(state.CutsceneCharacter) != 2 || len(state.CutsceneAccount) != 418 || len(state.EmoteCharacter) != 0 || len(state.EmoteAccount) != 275 {
		t.Fatal("lost or duplicated actual ownership", len(state.CutsceneCharacter), len(state.CutsceneAccount), len(state.EmoteCharacter), len(state.EmoteAccount))
	}
	for i, id := range state.Cutscenes {
		if id != binary.LittleEndian.Uint32(raw[i*4:]) {
			t.Fatal("actual selected awakening lost", i, id)
		}
	}
	if state.Emotes != [4]uint32{} {
		t.Fatal("fabricated emoticon selection")
	}
	packets, e := cutsceneEmoteSnapshotPackets567(state)
	if e != nil || len(packets) != 4 {
		t.Fatal("native snapshot", packets, e)
	}
	if packets[0].ID != 1545 || packets[0].Body[0] != 1 || packets[1].ID != 1545 || packets[1].Body[0] != 3 || packets[2].ID != 1546 || packets[2].Body[0] != 1 || packets[3].ID != 1546 || packets[3].Body[0] != 3 {
		t.Fatal("wrong snapshot opcodes")
	}
	b := packets[2].Body
	if len(b) != 48 || binary.LittleEndian.Uint16(b[1:]) != 5 || binary.LittleEndian.Uint32(b[3:]) != 430000330 || binary.LittleEndian.Uint16(b[23:]) != 3 || binary.LittleEndian.Uint32(b[25:]) != 100024 {
		t.Fatal("wrong compact selected cutscene order", b)
	}
	req := make([]byte, 88)
	req[0] = 1
	binary.LittleEndian.PutUint32(req[8:], 100024)
	binary.LittleEndian.PutUint32(req[48:], 430000330)
	invalid := bytes.Clone(req)
	binary.LittleEndian.PutUint32(invalid[8:], 430000330)
	if _, e = cutsceneEmoteSelectPackets567(store, role.ID, c, invalid); e == nil {
		t.Fatal("cross-family request accepted")
	}
	unchanged, e := store.CutsceneEmotes567(ctx, role.ID, c)
	if e != nil || !reflect.DeepEqual(state, unchanged) {
		t.Fatal("invalid selection mutated")
	}
	got, e := cutsceneEmoteSelectPackets567(store, role.ID, c, req)
	if e != nil || len(got) != 2 || got[0].ID != 1546 || got[1].ID != 1565 {
		t.Fatal("valid cutscene apply", e)
	}
	next, e := store.CutsceneEmotes567(ctx, role.ID, c)
	if e != nil || next.Cutscenes[0] != 100024 || next.Cutscenes[10] != 430000330 || next.Cutscenes[1] != 0 {
		t.Fatal("selected state not persisted", e)
	}
	req = make([]byte, 88)
	req[0] = 3
	binary.LittleEndian.PutUint32(req[8:], 10400)
	if _, e = cutsceneEmoteSelectPackets567(store, role.ID, c, req); e != nil {
		t.Fatal("owned emoticon apply", e)
	}
	invalid = bytes.Clone(req)
	binary.LittleEndian.PutUint32(invalid[8:], 10082)
	if _, e = cutsceneEmoteSelectPackets567(store, role.ID, c, invalid); e == nil {
		t.Fatal("unowned emoticon accepted")
	}
	next, e = store.CutsceneEmotes567(ctx, role.ID, c)
	if e != nil || next.Emotes[0] != 10400 {
		t.Fatal("emoticon apply not persisted", e)
	}
	other, e := store.Create(ctx, "SecondSkin", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	second, e := store.CutsceneEmotes567(ctx, other.ID, c)
	if e != nil || len(second.CutsceneAccount) != 418 || len(second.EmoteAccount) != 275 || second.Cutscenes[0] != c.SecondDefault || second.Cutscenes[10] != c.FirstDefault || second.Emotes != [4]uint32{} {
		t.Fatal("account ownership or role selection leaked", e)
	}
}
func TestCutsceneEmoteRegistration567(t *testing.T) {
	c, x, _, _ := testCutsceneEmoteSource567(t)
	store, id, slot := ceraPackageBuyer(t, 10315631)
	if e := store.OpenQuestsAndWallets(t.Context()); e != nil {
		t.Fatal(e)
	}
	role := characters.Role{ID: id, Level: 115, Profession: 0, Growth: 1}
	p := make([]byte, 80)
	binary.LittleEndian.PutUint16(p, slot)
	binary.LittleEndian.PutUint32(p[7:], 199)
	p[63] = 1
	packets, handled, e := cutsceneEmoteRegistrationPackets567(store, role, c, x, p, 10, true, false)
	if e != nil || !handled || len(packets) != 3 || packets[0].ID != 1545 || packets[0].Body[0] != 3 || packets[1].ID != 507 || packets[2].ID != 13 {
		t.Fatal("native registration", packets, handled, e)
	}
	state, e := store.CutsceneEmotes567(t.Context(), id, c)
	if e != nil || len(state.EmoteAccount) != 7 || !slices.Contains(state.EmoteAccount, 10082) {
		t.Fatal("account bundle not registered", e)
	}
	_, handled, e = cutsceneEmoteRegistrationPackets567(store, role, c, x, p, 10, true, false)
	if !handled || e != nil {
		t.Fatal("exact replay not recognized", e)
	}
	if _, e = store.GrantBagItem(t.Context(), id, "repeat-emoticon", 10315631, 1, 1, "[waste]"); e != nil {
		t.Fatal(e)
	}
	before, _ := store.Items(t.Context(), id)
	_, handled, e = cutsceneEmoteRegistrationPackets567(store, role, c, x, p, 11, true, false)
	if !handled || e == nil {
		t.Fatal("duplicate bundle accepted")
	}
	after, _ := store.Items(t.Context(), id)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("duplicate bundle consumed")
	}
	// Register two different authored cutscenes sharing actual cooldown group110.
	now := time.Now()
	for index, template := range []uint32{10158026, 10158027, 10303220} {
		box, e := store.GrantBagItem(t.Context(), id, fmt.Sprintf("cutscene-%d", index), template, 1, 1, "[waste]")
		if e != nil {
			t.Fatal(e)
		}
		item, ok := x.StackableDef(template)
		if !ok {
			t.Fatal("native ticket absent")
		}
		rule, e := c.Unlock(item, 115, "[swordman]", true, true, false)
		if e != nil {
			t.Fatal(e)
		}
		digest := sha256.Sum256([]byte(fmt.Sprintf("%d", template)))
		req := characters.CutsceneEmoteRegistration567{Role: id, Slot: box.Slot, Rule: rule, Key: fmt.Sprintf("test-%d", index), Hash: digest[:], Response: make([]byte, 16), Now: now}
		if index > 0 {
			before, _ := store.Items(t.Context(), id)
			if _, _, e = store.RegisterCutsceneEmote567(t.Context(), c, req); e == nil {
				t.Fatal("shared cooldown allowed")
			}
			after, _ := store.Items(t.Context(), id)
			if !reflect.DeepEqual(before, after) {
				t.Fatal("cooldown consumed ticket")
			}
		}
		now = now.Add(time.Second + time.Millisecond)
		req.Now = now
		if _, _, e = store.RegisterCutsceneEmote567(t.Context(), c, req); e != nil {
			t.Fatal("valid cooldown registration", e)
		}
	}
	state, e = store.CutsceneEmotes567(context.Background(), id, c)
	if e != nil || !slices.Contains(state.CutsceneAccount, 30002) || !slices.Contains(state.CutsceneAccount, 30003) || !slices.Contains(state.CutsceneCharacter, 30023) {
		t.Fatal("account/character scope incorrect", e)
	}
	other, e := store.Create(t.Context(), "AccountAlt", 0, make([]byte, 12))
	if e != nil {
		t.Fatal(e)
	}
	shared, e := store.CutsceneEmotes567(t.Context(), other.ID, c)
	if e != nil || !slices.Contains(shared.CutsceneAccount, 30002) || slices.Contains(shared.CutsceneCharacter, 30023) {
		t.Fatal("registered scope leaked", e)
	}
}
