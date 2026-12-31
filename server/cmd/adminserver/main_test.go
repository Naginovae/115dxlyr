package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestGMReadsLauncherAndChecksSaveSource(t *testing.T) {
	folder := t.TempDir()
	save := filepath.Join(folder, "save.sqlite")
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	file := func(name string, data any) {
		raw, err := json.Marshal(data)
		check(err)
		check(os.WriteFile(filepath.Join(folder, name), raw, 0600))
	}
	file("source.json", map[string]any{"checksum": "example", "permanent_items": true})
	file("items.db", "unused")
	d, err := sql.Open("sqlite", save)
	check(err)
	for _, table := range []string{"characters", "items", "stackable_items", "experience", "wallets", "account_cera_v109", "quests", "item_growth", "tutorial_progress"} {
		_, err = d.Exec("CREATE TABLE " + table + "(id INTEGER)")
		check(err)
	}
	_, err = d.Exec("CREATE TABLE character_initial_state(source_sha256 TEXT); INSERT INTO character_initial_state VALUES('example')")
	check(err)
	check(d.Close())
	args := []string{"-source-pvf-sha256", "example", "-item-name-index", "items.db", "-script-cache", "scripts.db", "-gameplay-catalog", "gameplay.json", "-quest-catalog", "quests.json", "-permanent-items", "true"}
	write := func() {
		file("launcher.json", map[string]any{"server": map[string]any{"databaseFile": "save.sqlite", "cwd": ".", "args": args}})
	}
	write()
	var c settings
	config := filepath.Join(folder, "launcher.json")
	check(c.configure(config))
	if c.Database != save || !c.Permanent || c.Catalog != folder || c.CNMail {
		t.Fatal("wrong launcher target")
	}
	check(checkSave(c))
	args = append(args, "-client-build", "56.0.21.0")
	args[5] = "scripts-conquest.db"
	write()
	var cn settings
	check(cn.configure(config))
	if cn.ScriptCache != filepath.Join(folder, "scripts-conquest.db") {
		t.Fatal("GM ignored configured script cache")
	}
	if !cn.CNMail {
		t.Fatal("CN mailbox not enabled for 56.0.21.0")
	}
	args[len(args)-1] = "56.7.15.0"
	write()
	var cn567 settings
	check(cn567.configure(config))
	if !cn567.CNMail || cn567.Build != "56.7.15.0" {
		t.Fatal("new CN mail disabled")
	}
	args = args[:len(args)-2]
	c.Source = "unrelated"
	if checkSave(c) == nil {
		t.Fatal("other catalog accepted")
	}
	args[len(args)-1] = "false"
	write()
	if (&settings{}).configure(config) == nil {
		t.Fatal("mixed lifetime accepted")
	}
	args[len(args)-1] = "true"
	args[5] = "elsewhere/scripts.db"
	write()
	if (&settings{}).configure(config) == nil {
		t.Fatal("mixed directories accepted")
	}
}
