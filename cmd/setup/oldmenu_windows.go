//go:build windows

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

// Cleanup for a short right-click menu package (with its certificate, trusted for this computer) that an older
// install may have left behind. Uninstalling takes it away when this folder still holds it; a folder without it is
// left alone.
const (
	oldMenuPackage    = "EmberForgeLabs.Forge"
	oldMenuThumbprint = "961CEED05E97F9819BDEEA0FCE8094DD1222EC46"
	oldMenuLibrary    = "ForgeShell.dll"
)

var (
	pShellExecuteExW  = shell32.NewProc("ShellExecuteExW")
	pWaitForSingleObj = kernel32.NewProc("WaitForSingleObject")
	pCloseHandleShell = kernel32.NewProc("CloseHandle")
)

type shellExecInfo struct {
	size     uint32
	mask     uint32
	hwnd     uintptr
	verb     *uint16
	file     *uint16
	params   *uint16
	dir      *uint16
	show     int32
	instApp  uintptr
	idList   uintptr
	class    *uint16
	keyClass uintptr
	hotKey   uint32
	icon     uintptr
	process  uintptr
}

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// powershell runs a script for the current user, without a window, and returns what it printed.
func powershell(script string) (string, error) {
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// powershellAdmin runs a script with administrator rights (Windows shows its permission prompt) and waits for it.
func powershellAdmin(script string) {
	params := `-NoProfile -NonInteractive -WindowStyle Hidden -ExecutionPolicy Bypass -Command "` + strings.ReplaceAll(script, `"`, `\"`) + `"`
	sei := shellExecInfo{
		mask: 0x40 | 0x8000, // SEE_MASK_NOCLOSEPROCESS | SEE_MASK_NOASYNC
		verb: u16ptr("runas"), file: u16ptr("powershell.exe"), params: u16ptr(params), show: 0,
	}
	sei.size = uint32(unsafe.Sizeof(sei))
	if r, _, _ := pShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei))); r == 0 || sei.process == 0 {
		return // the person said no, or Windows could not ask
	}
	defer pCloseHandleShell.Call(sei.process)
	pWaitForSingleObj.Call(sei.process, 60000)
}

// removeOldMenuEntry takes the package, its certificate and its files away; when none of it is here it does nothing.
func removeOldMenuEntry(dir string) {
	_, errShell := os.Stat(filepath.Join(dir, "shell"))
	_, errDLL := os.Stat(filepath.Join(dir, oldMenuLibrary))
	if errShell != nil && errDLL != nil {
		return
	}
	if _, err := powershell(`if (Get-AppxPackage -Name ` + oldMenuPackage + `) { exit 0 } else { exit 1 }`); err == nil {
		powershell(`Get-AppxPackage -Name ` + oldMenuPackage + ` | Remove-AppxPackage`)
	}
	if _, err := powershell(`if (Test-Path ` + psQuote(`Cert:\LocalMachine\TrustedPeople\`+oldMenuThumbprint) + `) { exit 0 } else { exit 1 }`); err == nil {
		powershellAdmin(`Get-ChildItem Cert:\LocalMachine\TrustedPeople | Where-Object { $_.Thumbprint -eq ` + psQuote(oldMenuThumbprint) + ` } | Remove-Item`)
	}
	os.RemoveAll(filepath.Join(dir, "shell"))
	for _, f := range []string{oldMenuLibrary, oldMenuLibrary + ".old"} {
		if os.Remove(filepath.Join(dir, f)) != nil {
			// still loaded by Windows: a rename frees the name, and the file goes when the folder does
			os.Rename(filepath.Join(dir, f), filepath.Join(dir, f+".old"))
		}
	}
}
