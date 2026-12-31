//go:build windows

package gui

import (
	"fmt"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	folderOle32             = syscall.NewLazyDLL("ole32.dll")
	folderCoInitializeEx    = folderOle32.NewProc("CoInitializeEx")
	folderCoUninitialize    = folderOle32.NewProc("CoUninitialize")
	folderCoCreateInstance  = folderOle32.NewProc("CoCreateInstance")
	folderCoTaskMemFree     = folderOle32.NewProc("CoTaskMemFree")
	folderCreateShellItem   = syscall.NewLazyDLL("shell32.dll").NewProc("SHCreateItemFromParsingName")
	folderStringLength      = kernel32.NewProc("lstrlenW")
	folderCLSIDFileOpen     = syscall.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	folderIIDFileOpenDialog = syscall.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
	folderIIDShellItem      = syscall.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
)

// Only the prefixes through IFileDialog::GetResult and IShellItem::GetDisplayName
// are needed. Each blank field skips unused COM methods in declaration order.
type folderDialog struct {
	vtbl *struct {
		_                      [2]uintptr
		release, show          uintptr
		_                      [5]uintptr
		setOptions, getOptions uintptr
		_                      uintptr
		setFolder              uintptr
		_                      [4]uintptr
		setTitle               uintptr
		_                      [2]uintptr
		getResult              uintptr
	}
}

type folderItem struct {
	vtbl *struct {
		_              [2]uintptr
		release        uintptr
		_              [2]uintptr
		getDisplayName uintptr
	}
}

func folderError(operation string, hr uintptr) error {
	return fmt.Errorf("%s 失败（HRESULT 0x%08X）", operation, uint32(hr))
}

// PickClientFolder runs on the GUI thread. Cancelling leaves the current
// selection unchanged. A stale initial directory must not prevent browsing.
func (u *UI) PickClientFolder(initial string) (path string, err error) {
	const (
		coinitApartmentThreaded = 0x2
		clsctxInprocServer      = 0x1
		fosNoChangeDir          = 0x8
		fosPickFolders          = 0x20
		fosForceFileSystem      = 0x40
		fosPathMustExist        = 0x800
		fosDontAddToRecent      = 0x02000000
		sigdnFileSystemPath     = 0x80058000
		cancelled               = 0x800704c7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)
	)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hr, _, _ := folderCoInitializeEx.Call(0, coinitApartmentThreaded)
	if int32(hr) < 0 {
		return "", folderError("初始化目录选择器", hr)
	}
	defer folderCoUninitialize.Call() // Balance both S_OK and S_FALSE.

	var dialog *folderDialog
	hr, _, _ = folderCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&folderCLSIDFileOpen)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&folderIIDFileOpenDialog)), uintptr(unsafe.Pointer(&dialog)))
	if int32(hr) < 0 {
		return "", folderError("创建目录选择器", hr)
	}
	self := uintptr(unsafe.Pointer(dialog))
	defer syscall.SyscallN(dialog.vtbl.release, self)

	var options uint32
	hr, _, _ = syscall.SyscallN(dialog.vtbl.getOptions, self, uintptr(unsafe.Pointer(&options)))
	if int32(hr) < 0 {
		return "", folderError("获取目录选择选项", hr)
	}
	options |= fosPickFolders | fosForceFileSystem | fosPathMustExist | fosNoChangeDir | fosDontAddToRecent
	hr, _, _ = syscall.SyscallN(dialog.vtbl.setOptions, self, uintptr(options))
	if int32(hr) < 0 {
		return "", folderError("设置目录选择选项", hr)
	}
	title := utf16ptr("选择包含 DNF.exe 的客户端目录")
	hr, _, _ = syscall.SyscallN(dialog.vtbl.setTitle, self, uintptr(unsafe.Pointer(title)))
	runtime.KeepAlive(title)
	if int32(hr) < 0 {
		return "", folderError("设置目录选择器标题", hr)
	}
	if initial != "" {
		var item *folderItem
		name := utf16ptr(filepath.FromSlash(initial))
		hr, _, _ = folderCreateShellItem.Call(uintptr(unsafe.Pointer(name)), 0,
			uintptr(unsafe.Pointer(&folderIIDShellItem)), uintptr(unsafe.Pointer(&item)))
		runtime.KeepAlive(name)
		if int32(hr) >= 0 && item != nil {
			syscall.SyscallN(dialog.vtbl.setFolder, self, uintptr(unsafe.Pointer(item)))
			syscall.SyscallN(item.vtbl.release, uintptr(unsafe.Pointer(item)))
		}
	}

	hr, _, _ = syscall.SyscallN(dialog.vtbl.show, self, u.hwnd)
	if uint32(hr) == cancelled {
		return "", nil
	}
	if int32(hr) < 0 {
		return "", folderError("显示目录选择器", hr)
	}
	var result *folderItem
	hr, _, _ = syscall.SyscallN(dialog.vtbl.getResult, self, uintptr(unsafe.Pointer(&result)))
	if int32(hr) < 0 {
		return "", folderError("获取所选目录", hr)
	}
	defer syscall.SyscallN(result.vtbl.release, uintptr(unsafe.Pointer(result)))

	var value *uint16
	hr, _, _ = syscall.SyscallN(result.vtbl.getDisplayName, uintptr(unsafe.Pointer(result)),
		sigdnFileSystemPath, uintptr(unsafe.Pointer(&value)))
	if int32(hr) < 0 {
		return "", folderError("获取目录路径", hr)
	}
	defer folderCoTaskMemFree.Call(uintptr(unsafe.Pointer(value)))
	n, _, _ := folderStringLength.Call(uintptr(unsafe.Pointer(value)))
	return syscall.UTF16ToString(unsafe.Slice(value, n)), nil
}
