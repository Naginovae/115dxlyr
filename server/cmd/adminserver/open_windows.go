package main

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// SHBrowseForFolder's editable dialog needs an STA for its whole lifetime.
func chooseServerFolder() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err != nil && err != windows.Errno(1) { // S_FALSE
		return "", err
	}
	defer windows.CoUninitialize()
	shell := windows.NewLazySystemDLL("shell32.dll")
	browse := shell.NewProc("SHBrowseForFolderW")
	getPath := shell.NewProc("SHGetPathFromIDListEx")
	title, _ := windows.UTF16PtrFromString("选择服务端根目录（包含史诗之路启动器.exe、launcher、server）")
	var display [windows.MAX_PATH]uint16
	info := struct {
		owner, root        uintptr
		displayName, title *uint16
		flags              uint32
		callback, param    uintptr
		image              int32
	}{
		displayName: &display[0], title: title,
		flags: 0x0001 | 0x0010 | 0x0040 | 0x0200, // file system, edit box, new UI, no new folder
	}
	pidl, _, _ := browse.Call(uintptr(unsafe.Pointer(&info)))
	if pidl == 0 {
		return "", errSelectionCanceled
	}
	// Keep the returned PIDL opaque until it is freed by the shell allocator.
	defer windows.NewLazySystemDLL("ole32.dll").NewProc("CoTaskMemFree").Call(pidl)
	path := make([]uint16, 32768)
	ok, _, _ := getPath.Call(pidl, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)), 0)
	if ok == 0 {
		return "", errors.New("无法读取所选目录，请将服务端根文件夹直接拖到 GM 程序上")
	}
	return windows.UTF16ToString(path), nil
}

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
