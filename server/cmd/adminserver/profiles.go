package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Only the built-in desktop profile may override the base save. Explicit
// launcher files (and the legacy game) retain their original paths.
func desktopSave(root, launcher, base string) (string, error) {
	if root == "" || !strings.EqualFold(filepath.Base(launcher), "launcher-cn567-local.json") {
		return base, nil
	}
	dir := filepath.Dir(base)
	check := func(p string) (string, error) {
		if strings.EqualFold(p, base) {
			return base, nil
		}
		folder := filepath.Dir(p)
		if !strings.EqualFold(filepath.Dir(folder), filepath.Join(dir, "profiles")) ||
			!profileID.MatchString(filepath.Base(folder)) || filepath.Base(p) != "characters.sqlite" {
			return "", fmt.Errorf("新版服务端使用了独立测试存档，请核对启动器")
		}
		return p, nil
	}
	active := filepath.Join(root, "server", "logs", "cn567-active.json")
	if raw, e := os.ReadFile(active); e == nil {
		var v struct {
			Database string
			PID      int
		}
		if json.Unmarshal(raw, &v) != nil || v.PID <= 0 {
			return "", fmt.Errorf("服务端状态不可读")
		}
		if matchesDesktopProcess(v.PID, filepath.Join(root, "server", "bin", "channelprobe-v5-cn567.exe")) {
			return check(filepath.Clean(v.Database))
		}
	} else if !os.IsNotExist(e) {
		return "", e
	}
	raw, e := os.ReadFile(filepath.Join(dir, "selected-profile.json"))
	if os.IsNotExist(e) {
		return base, nil
	}
	if e != nil {
		return "", e
	}
	var sel struct{ ID string }
	if json.Unmarshal(raw, &sel) != nil || sel.ID != "default" && !profileID.MatchString(sel.ID) {
		return "", fmt.Errorf("账号存档选择记录无效，请重新登录")
	}
	if sel.ID == "default" {
		return base, nil
	}
	return check(filepath.Join(dir, "profiles", sel.ID, "characters.sqlite"))
}

var profileID = regexp.MustCompile("^[0-9a-f]{32}$")

func desktopSaveLabel(root, db string) string {
	dir := filepath.Join(root, "launcher", "data", "cn-567-test")
	if strings.EqualFold(db, filepath.Join(dir, "characters.sqlite")) {
		return "local_test01 · 原存档"
	}
	var selected struct{ ID, Name string }
	if raw, e := os.ReadFile(filepath.Join(dir, "selected-profile.json")); e == nil && json.Unmarshal(raw, &selected) == nil &&
		profileID.MatchString(selected.ID) && selected.Name != "" &&
		strings.EqualFold(db, filepath.Join(dir, "profiles", selected.ID, "characters.sqlite")) {
		return selected.Name + " · 独立存档"
	}
	return filepath.Base(filepath.Dir(db))
}

// A copy of a save can have the same character IDs and the same script
// checksum as its parent. Resolve the server executable before choosing a DB.
func localLauncher(root string, running func(string) (bool, error)) (string, error) {
	dir := filepath.Join(root, "launcher", "configs")
	legacy := filepath.Join(dir, "launcher.json")
	current := filepath.Join(dir, "launcher-cn567-local.json")
	if _, err := os.Stat(current); os.IsNotExist(err) {
		return legacy, nil
	} else if err != nil {
		return "", err
	}
	if _, err := os.Stat(legacy); os.IsNotExist(err) {
		return current, nil
	} else if err != nil {
		return "", err
	}
	for _, name := range []string{current, legacy} {
		var cfg struct{ Server struct{ ExePath string } }
		raw, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		if err = json.Unmarshal(raw, &cfg); err != nil {
			return "", err
		}
		if cfg.Server.ExePath == "" {
			return "", fmt.Errorf("登录器配置缺少服务端路径 %s", name)
		}
		active, err := running(resolve(dir, cfg.Server.ExePath))
		if err != nil {
			return "", err
		}
		if active {
			return name, nil
		}
	}
	// Both stopped: prefer the new save. Do not silently fall back to a
	// similarly named character if the selected database is missing.
	return current, nil
}

func (c settings) checkTarget(running func(string) (bool, error)) error {
	file, err := localLauncher(c.AutoRoot, running)
	if err != nil {
		return err
	}
	var cfg struct{ Server struct{ DatabaseFile string } }
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &cfg); err != nil {
		return err
	}
	db, err := desktopSave(c.AutoRoot, file, resolve(filepath.Dir(file), cfg.Server.DatabaseFile))
	if err != nil {
		return err
	}
	if !strings.EqualFold(db, c.Database) {
		return fmt.Errorf("服务端已切换，未写入。请关闭 GM 工具并重新打开，再确认存档和角色")
	}
	return nil
}
