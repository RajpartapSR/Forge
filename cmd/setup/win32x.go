//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	ole32 = syscall.NewLazyDLL("ole32.dll")

	pCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	pCoUninitialize   = ole32.NewProc("CoUninitialize")
	pCoCreateInstance = ole32.NewProc("CoCreateInstance")
	pCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")

	pSHGetFolderPathW     = shell32.NewProc("SHGetFolderPathW")
	pSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	pRegCreateKeyExW      = advapi32.NewProc("RegCreateKeyExW")
	pRegSetValueExW       = advapi32.NewProc("RegSetValueExW")
	pRegDeleteKeyW        = advapi32.NewProc("RegDeleteKeyW")
	pRegDeleteTreeW       = advapi32.NewProc("RegDeleteTreeW")
	pRegDeleteKeyValueW   = advapi32.NewProc("RegDeleteKeyValueW")
	pSHChangeNotify       = shell32.NewProc("SHChangeNotify")
)

const (
	csidlDesktopDirectory = 0x0010
	csidlPrograms         = 0x0002
	wsSetupWindow         = 0x00CA0000 // caption, system menu, minimise; no resize or maximise
	regSZ                 = 1
	regDWORD              = 4
	keyWrite              = 0x20006
	createNoWindow        = 0x08000000
)

type guid struct {
	d1 uint32
	d2 uint16
	d3 uint16
	d4 [8]byte
}

var (
	clsidShellLink  = guid{0x00021401, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW  = guid{0x000214F9, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile = guid{0x0000010B, 0, 0, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

type browseInfo struct {
	owner       uintptr
	root        uintptr
	displayName *uint16
	title       *uint16
	flags       uint32
	fn          uintptr
	lparam      uintptr
	image       int32
}

func vtbl(obj uintptr, idx int) uintptr {
	tbl := *(*uintptr)(unsafe.Pointer(obj))
	return *(*uintptr)(unsafe.Pointer(tbl + uintptr(idx)*unsafe.Sizeof(uintptr(0))))
}
