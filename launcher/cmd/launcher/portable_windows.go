package main

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dnflocal-launcher/internal/config"
	"dnflocal-launcher/internal/gui"
	"dnflocal-launcher/internal/logininfo"
)

// Set only in the standalone client build. The original launcher still uses
// its own configuration and manages its own server.
var portableBuild string

//go:embed portable.json
var portableProfile []byte

const localSDKDigest = "d8c9fd6d2047b534f49f482b0bacf81052afc161d794ceca4071fb58f2981a84"
const originalSDKDigest = "af49b6f9671126887c98b5a2f92c33f824af7521b485431fccb9f0f7e9a661c4"

// The local login component also needs the original SDK in the client root.
// Check it before starting the game, including when a saved directory is reused.
func checkOriginalSDK(dir string) error {
	const filename = "glauncher_sdk_orig.dll"
	path := filepath.Join(dir, filename)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("缺少 glauncher_sdk_orig.dll。请使用完整客户端，或从同版本备份恢复此文件。")
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return errors.New("glauncher_sdk_orig.dll 为空或不可读，请检查文件和读取权限。")
	}
	sum, err := fileSHA256(path)
	if err != nil {
		return errors.New("无法读取 glauncher_sdk_orig.dll，请检查文件权限。")
	}
	if sum != originalSDKDigest {
		return errors.New("glauncher_sdk_orig.dll 与本版不匹配，请检查原始登录组件备份。")
	}
	return nil
}

type clientPreference struct {
	Directory string
	Render    string
}

func loadPortable(requireClient bool) (*config.Config, error) {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return nil, errors.New("无法定位 Windows 用户设置目录")
	}
	return portableProfileAt(filepath.Join(base, "Road115", "Launcher"), requireClient)
}

func portableProfileAt(root string, requireClient bool) (*config.Config, error) {
	var cfg config.Config
	if err := json.Unmarshal(portableProfile, &cfg); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	cfg.ConfigDir = root
	cfg.ConfigPath = filepath.Join(root, "client.json")
	cfg.UI.AccountFile = filepath.Join(root, "account.json")
	cfg.Logging.EventsPath = filepath.Join(root, "events.jsonl")
	cfg.LoginInfo.JSONFile = filepath.Join(root, "login-info.json")
	if f, err := os.OpenFile(cfg.LoginInfo.JSONFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600); err == nil {
		_, err = f.WriteString("{}\n")
		closeErr := f.Close()
		if err != nil {
			return nil, err
		}
		if closeErr != nil {
			return nil, closeErr
		}
	} else if !errors.Is(err, os.ErrExist) {
		return nil, err
	}
	var pref clientPreference
	if b, err := os.ReadFile(cfg.ConfigPath); err == nil && json.Unmarshal(b, &pref) == nil {
		if mode, err := config.ParseRenderMode(pref.Render); err == nil {
			cfg.Render.Mode = mode
		}
		if filepath.IsAbs(pref.Directory) {
			setDirectory(&cfg, pref.Directory)
		}
	}
	// The picker must remain usable when a saved folder was moved or deleted.
	if requireClient {
		if err := checkPortableClient(&cfg); err != nil {
			return nil, err
		}
	}
	return &cfg, nil
}

func setDirectory(cfg *config.Config, dir string) {
	cfg.Client.Dir = dir
	cfg.LoginInfo.ProxyDLL = filepath.Join(dir, logininfo.DLLName)
}

func checkPortableClient(cfg *config.Config) error {
	dir := cfg.Client.Dir
	if dir == "" {
		return errors.New("请先选择包含 DNF.exe 的客户端目录")
	}
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, "\\\\") {
		return errors.New("请选择本机客户端文件夹")
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return errors.New("原客户端目录不可用，请重新选择")
	}
	for _, n := range []string{"DNF.exe", "Script.pvf", logininfo.DLLName} {
		f, e := os.Stat(filepath.Join(dir, n))
		if e != nil || !f.Mode().IsRegular() || f.Size() == 0 {
			return fmt.Errorf("目录中缺少有效的 %s，请选择客户端根目录", n)
		}
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	if sum, e := fileSHA256(cfg.LoginInfo.ProxyDLL); e != nil || sum != localSDKDigest {
		return errors.New("登录组件不匹配。请选择已适配本地服的 115 客户端副本")
	}
	if err := checkOriginalSDK(dir); err != nil {
		return err
	}
	if sum, e := fileSHA256(cfg.ClientExecutable()); e != nil || !strings.EqualFold(sum, cfg.PrimaryForce.ExpectedExeSHA256) {
		return errors.New("DNF.exe 版本不匹配，请使用配套的 115 本地客户端")
	}
	return nil
}

func saveClientPreference(cfg *config.Config) error {
	b, err := json.MarshalIndent(clientPreference{cfg.Client.Dir, cfg.Render.Mode}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(cfg.ConfigDir, ".client-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), cfg.ConfigPath)
}

// Validate a copy before replacing the saved choice. Cancelled picks and
// unusable folders must leave the last working choice untouched.
func selectClient(cfg *config.Config, dir string) error {
	next := *cfg
	setDirectory(&next, filepath.Clean(dir))
	if err := checkPortableClient(&next); err != nil {
		return err
	}
	if err := saveClientPreference(&next); err != nil {
		return fmt.Errorf("无法保存目录，请检查用户目录写权限：%w", err)
	}
	cfg.Client = next.Client
	cfg.LoginInfo = next.LoginInfo
	return nil
}

func (s *guiSession) pickClient(u *gui.UI) {
	s.attachUI(u)
	s.mu.Lock()
	busy := s.closing || s.launching || s.clientCmd != nil
	s.mu.Unlock()
	if busy {
		return
	}
	dir, err := u.PickClientFolder(s.cfg.Client.Dir)
	if err != nil {
		u.SetFlowStatusNow("选择目录失败："+err.Error(), gui.LevelError)
		return
	}
	if dir == "" {
		return
	}
	if err = selectClient(s.cfg, dir); err != nil {
		u.SetFlowStatusNow(err.Error(), gui.LevelError)
		return
	}
	u.SetClientDirectory(dir)
	if s.allPortsListening(150 * time.Millisecond) {
		u.SetServerStatusNow("本机服务已就绪", gui.LevelOK)
		u.SetFlowStatusNow("客户端目录已保存。输入本地账号后即可进入游戏。", gui.LevelOK)
	} else {
		u.SetServerStatusNow("等待本机服务端启动", gui.LevelWarn)
		u.SetFlowStatusNow("客户端目录已保存。请先启动服务端。", gui.LevelWarn)
	}
}

func (s *guiSession) refreshLocal(u *gui.UI) {
	s.attachUI(u)
	if s.allPortsListening(150 * time.Millisecond) {
		u.SetServerStatusNow("本机服务已就绪", gui.LevelOK)
		if err := checkPortableClient(s.cfg); err != nil {
			u.SetFlowStatusNow(err.Error(), gui.LevelWarn)
		} else {
			u.SetFlowStatusNow("可以输入本地账号并进入游戏。", gui.LevelOK)
		}
	} else {
		u.SetServerStatusNow("等待本机服务端启动", gui.LevelWarn)
		u.SetFlowStatusNow("请先启动服务端，等待 ready 后重新检测。", gui.LevelWarn)
	}
}
