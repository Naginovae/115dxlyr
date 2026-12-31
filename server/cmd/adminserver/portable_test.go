package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableServerSelection(t *testing.T) {
	root := filepath.Join(t.TempDir(), "史诗之路 测试")
	cfg := filepath.Join(root, "launcher", "configs", "launcher-cn567-local.json")
	drop := filepath.Join(root, "修复包")
	exe := filepath.Join(root, "server", "bin", "channelprobe-v5-cn567.exe")
	for _, path := range []string{drop, filepath.Dir(cfg)} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(cfg, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	off := func(string) (bool, error) { return false, nil }
	on := func(p string) (bool, error) { return p == exe, nil }
	noPrompt := func() (string, error) { t.Fatal("unexpected picker"); return "", nil }
	want := func(c settings, dir string, live func(string) (bool, error), pick func() (string, error)) {
		t.Helper()
		base, file, err := c.discoverLauncher(dir, live, pick)
		if err != nil || base != root || file != cfg {
			t.Fatal(base, file, err)
		}
	}
	ui := settings{Open: true}
	want(ui, root, off, noPrompt)
	want(ui, filepath.Dir(exe), off, noPrompt)
	want(ui, drop, on, noPrompt)
	want(ui, drop, off, func() (string, error) { return root, nil })
	want(settings{AutoRoot: root}, t.TempDir(), off, noPrompt)
	if _, _, err := ui.discoverLauncher(drop, off, func() (string, error) { return "", nil }); !errors.Is(err, errSelectionCanceled) {
		t.Fatal("cancellation", err)
	}
	if _, _, err := ui.discoverLauncher(drop, off, func() (string, error) { return drop, nil }); !errors.Is(err, errNoLauncher) {
		t.Fatal("bad selection", err)
	}
	if _, _, err := (settings{}).discoverLauncher(drop, off, noPrompt); !errors.Is(err, errNoLauncher) {
		t.Fatal("headless", err)
	}
	ui.ExpectedSave = "specified.sqlite"
	if _, _, err := ui.discoverLauncher(drop, on, noPrompt); !errors.Is(err, errNoLauncher) {
		t.Fatal("desktop caller must not switch roots", err)
	}
}

func TestPortableProfileFollowsSelectedRoot(t *testing.T) {
	root := t.TempDir()
	cfg := filepath.Join(root, "launcher", "configs")
	data := filepath.Join(root, "launcher", "data", "cn-567-test")
	id := strings.Repeat("c", 32)
	profile := filepath.Join(data, "profiles", id, "characters.sqlite")
	for _, path := range []string{cfg, filepath.Dir(profile)} {
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"-source-pvf-sha256", "demo", "-item-name-index", "items.db", "-script-cache", "scripts.db", "-gameplay-catalog", "gameplay.json", "-quest-catalog", "quests.json", "-client-build", "56.7.15.0"}
	raw, _ := json.Marshal(map[string]any{"server": map[string]any{"databaseFile": "../data/cn-567-test/characters.sqlite", "cwd": ".", "args": args}})
	legacy := filepath.Join(cfg, "launcher.json")
	write(legacy, string(raw))
	c := settings{AutoRoot: root}
	if err := c.configure(""); err == nil || !strings.Contains(err.Error(), "56.7.15") {
		t.Fatal("external directory with only legacy settings should not be used", err)
	}
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(cfg, "launcher-cn567-local.json"), string(raw))
	write(filepath.Join(cfg, "items.db"), "test")
	write(filepath.Join(cfg, "source.json"), `{"checksum":"demo"}`)
	write(profile, "test")
	sel := filepath.Join(data, "selected-profile.json")
	write(sel, `{"id":"`+id+`"}`)
	c = settings{AutoRoot: root}
	if err := c.configure(""); err != nil || c.Database != profile || c.AutoRoot != root || c.Build != "56.7.15.0" {
		t.Fatal("wrong selected profile", c.Database, err)
	}
	write(sel, `{"id":"default"}`)
	if c.checkTarget(localServerRunning) == nil {
		t.Fatal("stale profile still writable")
	}
}
