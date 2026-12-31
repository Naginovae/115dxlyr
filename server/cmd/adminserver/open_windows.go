package main

import (
	"golang.org/x/sys/windows"
	"path/filepath"
	"strings"
	"unsafe"
)

func openPage(u string) error {
	p, err := windows.UTF16PtrFromString(u)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, p, nil, nil, windows.SW_SHOWNORMAL)
}
func showError(msg string) {
	text, _ := windows.UTF16PtrFromString(msg)
	caption, _ := windows.UTF16PtrFromString("史诗之路 GM")
	_, _ = windows.MessageBox(0, text, caption, windows.MB_ICONERROR)
}

// Match only the configured local server, even when another copy is running.
func matchesDesktopProcess(pid int, exe string) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	p := make([]uint16, 32768)
	n := uint32(len(p))
	return windows.QueryFullProcessImageName(h, 0, &p[0], &n) == nil && strings.EqualFold(windows.UTF16ToString(p[:n]), exe)
}
func localServerRunning(exe string) (bool, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, err
	}
	defer windows.CloseHandle(snap)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if !strings.EqualFold(filepath.Base(exe), windows.UTF16ToString(entry.ExeFile[:])) {
			continue
		}
		h, e := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if e != nil {
			return false, e
		}
		path := make([]uint16, 32768)
		length := uint32(len(path))
		e = windows.QueryFullProcessImageName(h, 0, &path[0], &length)
		windows.CloseHandle(h)
		if e != nil {
			return false, e
		}
		if strings.EqualFold(exe, windows.UTF16ToString(path[:length])) {
			return true, nil
		}
	}
	if err != windows.ERROR_NO_MORE_FILES {
		return false, err
	}
	return false, nil
}
