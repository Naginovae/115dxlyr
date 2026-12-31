package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDesktopProfileSeparation567(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, "launcher-cn567-local.json")
	base := filepath.Join(root, "characters.sqlite")
	user := strings.Repeat("a", 32)
	p := filepath.Join(root, "selected-profile.json")
	choose := func(id string) {
		v, _ := json.Marshal(map[string]string{"id": id})
		if err := os.WriteFile(p, v, 0600); err != nil {
			t.Fatal(err)
		}
	}
	choose(user)
	if got, e := desktopSave(root, cfg, base); e != nil || got != filepath.Join(root, "profiles", user, "characters.sqlite") {
		t.Fatal(got, e)
	}
	choose("../foreign")
	if _, e := desktopSave(root, cfg, base); e == nil {
		t.Fatal("path escaped")
	}
	choose("default")
	if got, e := desktopSave(root, cfg, base); e != nil || got != base {
		t.Fatal(got, e)
	}
}

func TestDesktopSwitchRefusesPreviousGM567(t *testing.T) {
	root := t.TempDir()
	config := filepath.Join(root, "launcher", "configs")
	data := filepath.Join(root, "launcher", "data", "cn-567-test")
	for _, dir := range []string{config, data} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	base := filepath.Join(data, "characters.sqlite")
	cfg, _ := json.Marshal(map[string]any{"server": map[string]string{"databaseFile": base}})
	if err := os.WriteFile(filepath.Join(config, "launcher-cn567-local.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	off := func(string) (bool, error) { return false, nil }
	panel := settings{AutoRoot: root, Database: base}
	if err := panel.checkTarget(off); err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("b", 32)
	selection, _ := json.Marshal(map[string]string{"id": id, "name": "角色测试"})
	if err := os.WriteFile(filepath.Join(data, "selected-profile.json"), selection, 0600); err != nil {
		t.Fatal(err)
	}
	if panel.checkTarget(off) == nil {
		t.Fatal("stale dashboard can still write to original save")
	}
	panel.Database = filepath.Join(data, "profiles", id, "characters.sqlite")
	if err := panel.checkTarget(off); err != nil {
		t.Fatal(err)
	}
	if got := desktopSaveLabel(root, panel.Database); got != "角色测试 · 独立存档" {
		t.Fatal(got)
	}
	if got := desktopSaveLabel(root, base); got != "local_test01 · 原存档" {
		t.Fatal(got)
	}
}

func TestDefaultGMTracksMatchingServer(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "launcher", "configs")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	add := func(name, db, exe string) string {
		raw, _ := json.Marshal(map[string]any{"server": map[string]string{"exePath": exe, "databaseFile": db}})
		p := filepath.Join(dir, name)
		if e := os.WriteFile(p, raw, 0600); e != nil {
			t.Fatal(e)
		}
		return p
	}
	old := add("launcher.json", "old.sqlite", "old.exe")
	active := "old.exe"
	running := func(s string) (bool, error) { return filepath.Base(s) == active, nil }
	if got, e := localLauncher(root, running); e != nil || got != old {
		t.Fatal(got, e)
	}
	cur := add("launcher-cn567-local.json", "cn-567-test.sqlite", "new.exe")
	cfg := settings{AutoRoot: root, Database: filepath.Join(dir, "cn-567-test.sqlite")}
	if got, e := localLauncher(root, running); e != nil || got != old || cfg.checkTarget(running) == nil {
		t.Fatal("did not block stale GM", got, e)
	}
	for _, active = range []string{"", "new.exe"} {
		if got, e := localLauncher(root, running); e != nil || got != cur {
			t.Fatal(got, e)
		}
		if e := cfg.checkTarget(running); e != nil {
			t.Fatal(e)
		}
	}
	if err := os.WriteFile(cur, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, e := localLauncher(root, running); e == nil || strings.HasSuffix(got, "launcher.json") {
		t.Fatal("invalid new profile silently fell back")
	}
}
