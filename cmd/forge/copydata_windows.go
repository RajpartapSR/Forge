package main

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

// Files that Explorer hands to a second Forge are passed on to the window that is already open: the second program
// sends their paths in a WM_COPYDATA message (UTF-16, one path per line) and quits.

const copyDataTag = 0x46524745 // "FRGE": the message is ours

type copyDataStruct struct {
	tag  uintptr
	size uint32
	data uintptr
}

func sendFilesTo(hwnd uintptr, files []string) {
	u := syscall.StringToUTF16(strings.Join(files, "\n"))
	if len(u) == 0 {
		return
	}
	cd := copyDataStruct{tag: copyDataTag, size: uint32(len(u) * 2), data: uintptr(unsafe.Pointer(&u[0]))}
	pSendMessageW.Call(hwnd, wmCopyData, 0, uintptr(unsafe.Pointer(&cd)))
	// cd holds the address of u only as a number, which the garbage collector does not follow: keep both alive
	// until the other window has finished reading them
	runtime.KeepAlive(u)
	runtime.KeepAlive(&cd)
}

// filesFromCopyData reads the paths out of a WM_COPYDATA message (lp), or nothing when it is not ours or is not sane.
func filesFromCopyData(lp uintptr) []string {
	if lp == 0 {
		return nil
	}
	cd := (*copyDataStruct)(unsafe.Pointer(lp))
	if cd.tag != copyDataTag || cd.data == 0 || cd.size < 2 || cd.size > 1<<20 {
		return nil
	}
	n := int(cd.size / 2)
	u := unsafe.Slice((*uint16)(unsafe.Pointer(cd.data)), n)
	var files []string
	for _, f := range strings.Split(syscall.UTF16ToString(u), "\n") {
		if f = strings.TrimSpace(f); f != "" && len(files) < 16 {
			files = append(files, f)
		}
	}
	return files
}
