package main

import (
	"bufio"
	"context"
	"dnflocal-launcher/internal/config"
	"dnflocal-launcher/internal/gui"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Keep a strict allow-list. Log lines also contain user paths and account data
// that must not enter the report.
type diagRow struct {
	Kind     string    `json:"event"`
	Time     time.Time `json:"ts"`
	Mode     string    `json:"render_mode"`
	Exit     int64     `json:"exit_code"`
	Duration int64     `json:"elapsed_ms"`
}

func lastSession(r io.Reader) (start, stop diagRow) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		var row diagRow
		if json.Unmarshal(sc.Bytes(), &row) != nil {
			continue
		}
		switch row.Kind {
		case "client_started":
			start, stop = row, diagRow{}
		case "client_exited":
			stop = row
		}
	}
	return
}

func faultModule(row diagRow) string {
	if row.Time.IsZero() || row.Exit == 0 {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	// Only the timestamp, as a decimal integer, changes between queries.
	script := fmt.Sprintf("$t=[DateTimeOffset]::FromUnixTimeSeconds(%d).LocalDateTime; Get-WinEvent -FilterHashtable @{LogName='Application';Id=1000;ProviderName='Application Error';StartTime=$t.AddSeconds(-30);EndTime=$t.AddSeconds(90)} -ErrorAction SilentlyContinue | Where-Object { $_.Properties[0].Value -eq 'DNF.exe' } | Select-Object -First 1 | ForEach-Object { $_.Properties[3].Value }", row.Time.Unix())
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	result, err := cmd.Output()
	name := strings.TrimSpace(string(result))
	if err == nil && regexp.MustCompile("(?i)^[a-z0-9_.-]{1,90}[.](dll|exe)$").MatchString(name) {
		return name
	}
	return "未找到对应的 Windows 故障模块记录"
}

func diagnosticText(cfg config.Config, start, stop diagRow, mod string) string {
	var out strings.Builder
	fmt.Fprintln(&out, "史诗之路启动检查  /  2026.12.30 v2")
	if start.Time.IsZero() {
		fmt.Fprintln(&out, "最近启动记录不完整")
	} else {
		mode := "未知"
		if start.Mode == "d3d11" || start.Mode == "d3d9" {
			mode = start.Mode
		}
		fmt.Fprintln(&out, "最近启动", start.Time.Local().Format("2006-01-02 15:04:05"), mode)
	}
	if !stop.Time.IsZero() {
		fmt.Fprintf(&out, "最近退出 0x%08X，运行 %d 毫秒\n", uint32(stop.Exit), stop.Duration)
		if mod != "" {
			fmt.Fprintln(&out, "故障模块", mod)
		}
	} else {
		fmt.Fprintln(&out, "暂无对应的退出记录")
	}
	fmt.Fprintln(&out, "\n当前已保存的客户端目录")
	dir := cfg.Client.Dir
	if !filepath.IsAbs(dir) || strings.HasPrefix(dir, "\\\\") {
		fmt.Fprintln(&out, "还没有保存有效目录，请先选择客户端目录。")
	} else {
		if err := checkPortableClient(&cfg); err != nil {
			fmt.Fprintln(&out, "启动条件", err)
		} else {
			fmt.Fprintln(&out, "启动文件检查通过")
		}
		for _, n := range []string{"DNF.exe", "glauncher_sdk.dll", "glauncher_sdk_orig.dll", "Script.pvf"} {
			if f, err := os.Stat(filepath.Join(dir, n)); err != nil || !f.Mode().IsRegular() {
				fmt.Fprintln(&out, n, "缺失或不可读")
			} else {
				fmt.Fprintln(&out, n, f.Size(), "字节")
			}
		}
		for _, n := range []string{"ImagePacks2", "SoundPacks", "Music", "Video", "Fonts"} {
			state := "缺失或不可读"
			if d, err := os.Open(filepath.Join(dir, n)); err == nil {
				names, e := d.Readdirnames(1)
				d.Close()
				if e == io.EOF {
					state = "空目录"
				} else if len(names) > 0 {
					state = "有内容"
				}
			}
			fmt.Fprintln(&out, n, state)
		}
	}
	return strings.ReplaceAll(out.String(), "\n", "\r\n")
}

var reportInProgress atomic.Bool

func (s *guiSession) portableReport(u *gui.UI) {
	if !reportInProgress.CompareAndSwap(false, true) {
		return
	}
	cfg := *s.cfg
	u.SetFlowStatusNow("正在检查客户端文件和最近一次启动记录…", gui.LevelNeutral)
	go func() {
		defer reportInProgress.Store(false)
		var start, stop diagRow
		if f, err := os.Open(cfg.Logging.EventsPath); err == nil {
			if st, e := f.Stat(); e == nil && st.Size() > 2<<20 {
				f.Seek(-(2 << 20), io.SeekEnd)
			}
			start, stop = lastSession(f)
			f.Close()
		}
		text := diagnosticText(cfg, start, stop, faultModule(stop))
		path := filepath.Join(cfg.ConfigDir, "启动诊断.txt")
		if err := os.WriteFile(path, []byte("\uFEFF"+text), 0600); err != nil {
			u.SetFlowStatus("无法保存诊断报告，请检查用户目录权限。", gui.LevelError)
			return
		}
		if s.isClosing() {
			return
		}
		if err := startDetached(filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe"), path); err != nil {
			u.SetFlowStatus("报告在 %LOCALAPPDATA%\\Road115\\Launcher\\启动诊断.txt", gui.LevelWarn)
			return
		}
		u.SetFlowStatus("已打开本地诊断报告。报告不会自动发送。", gui.LevelOK)
	}()
}
