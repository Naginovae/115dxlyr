package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dnflocal-launcher/internal/config"
)

func TestPortableFreshInstall(t *testing.T) {
	root := filepath.Join(t.TempDir(), "玩家 目录")
	cfg, err := portableProfileAt(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Client.Dir != "" || cfg.Account.Name != "" || cfg.Server.Enabled || cfg.Server.DatabaseFile != "" || cfg.Server.Host != "127.0.0.1" || cfg.Channel.Host != "127.0.0.1" || cfg.Client.Exe != "DNF.exe" {
		t.Fatal("published profile must be local, client-only and unconfigured")
	}
	if _, err := portableProfileAt(root, true); err == nil {
		t.Fatal("cannot launch without a client")
	}
	if data, err := os.ReadFile(cfg.LoginInfo.JSONFile); err != nil || strings.TrimSpace(string(data)) != "{}" {
		t.Fatal("not an empty local profile")
	}
	if _, err := os.Stat(cfg.UI.AccountFile); !os.IsNotExist(err) {
		t.Fatal("unexpected account")
	}
}

func TestPortableMissingAndMoved(t *testing.T) {
	root := t.TempDir()
	cfg, err := portableProfileAt(root, false)
	if err != nil {
		t.Fatal(err)
	}
	setDirectory(cfg, filepath.Join(root, "原目录 & 游戏"))
	cfg.Render.Mode = config.RenderModeD3D9
	if err := saveClientPreference(cfg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"DNF.exe", "Script.pvf", "glauncher_sdk.dll"} {
		if err := selectClient(cfg, root); err == nil || !strings.Contains(err.Error(), name) {
			t.Fatalf("%s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := selectClient(cfg, root); err == nil {
		t.Fatal("unexpected client accepted")
	}
	reloaded, err := portableProfileAt(root, false)
	if err != nil || reloaded.Client.Dir != cfg.Client.Dir || reloaded.Render.Mode != "d3d9" {
		t.Fatal("lost last choice", err)
	}
	if _, err := portableProfileAt(root, true); err == nil {
		t.Fatal("moved client unexpectedly launched")
	}
	if err := os.WriteFile(cfg.ConfigPath, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	recovered, err := portableProfileAt(root, false)
	if err != nil || recovered.Client.Dir != "" {
		t.Fatal("picker does not recover from bad saved preference")
	}
}

func TestPortableOriginalSDKChecks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "glauncher_sdk_orig.dll")
	check := func(want string) {
		t.Helper()
		err := checkOriginalSDK(dir)
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "glauncher_sdk_orig.dll") {
			t.Fatalf("want %s with filename, got %v", want, err)
		}
	}
	check("缺少")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	check("为空")
	if err := os.WriteFile(path, []byte("wrong version"), 0600); err != nil {
		t.Fatal(err)
	}
	check("不匹配")
}

func TestPortableCompatibleCopy(t *testing.T) {
	path := os.Getenv("ROAD_TEST_CLIENT")
	if path == "" {
		t.Skip("set ROAD_TEST_CLIENT for the optional local-client check")
	}
	root := t.TempDir()
	cfg, err := portableProfileAt(root, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := selectClient(cfg, path); err != nil {
		t.Fatal(err)
	}
	if err := selectClient(cfg, root); err == nil {
		t.Fatal("empty folder accepted")
	}
	next, err := portableProfileAt(root, true)
	if err != nil || next.Client.Dir != path {
		t.Fatal("failed to restore", err)
	}
	data, err := os.ReadFile(next.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	var keys map[string]any
	if err := json.Unmarshal(data, &keys); err != nil || len(keys) != 2 || keys["Directory"] != path {
		t.Fatal("preference should store only directory and render mode")
	}
}
