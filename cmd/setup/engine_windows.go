//go:build windows

package main

import (
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"forge/app"
)

// payloadFS holds Forge.exe, gzip-compressed, put in payload/ by the build (see README). A source checkout has only a
// note there, in which case the installer reports that it is incomplete.
//
//go:embed payload
var payloadFS embed.FS

var payloadGz, _ = payloadFS.ReadFile("payload/Forge.exe.gz")

const (
	appVersion   = "1.0"
	uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\Forge`
	forgeClass   = "ForgeToolWindow"
)

// ---------------------------------------------------------------- helpers

func payload() ([]byte, error) {
	zr, err := gzip.NewReader(bytes.NewReader(payloadGz))
	if err != nil {
		return nil, errors.New("the installer is damaged (payload unreadable)")
	}
	b, err := io.ReadAll(zr)
	if err != nil || len(b) < 1<<20 {
		return nil, errors.New("the installer is damaged (payload incomplete)")
	}
	return b, nil
}

func payloadSize() int {
	if n := len(payloadGz); n > 4 {
		t := payloadGz[n-4:]
		return int(uint32(t[0]) | uint32(t[1])<<8 | uint32(t[2])<<16 | uint32(t[3])<<24)
	}
	return 0
}

func selfPath() string {
	p, err := os.Executable()
	if err != nil {
		return ""
	}
	return p
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func shellFolder(csidl int) string {
	buf := make([]uint16, 520)
	if r, _, _ := pSHGetFolderPathW.Call(0, uintptr(csidl), 0, 0, ptr(unsafe.Pointer(&buf[0]))); int32(r) < 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func desktopLink() string {
	if d := shellFolder(csidlDesktopDirectory); d != "" {
		return filepath.Join(d, "Forge.lnk")
	}
	return ""
}

func startMenuLink() string {
	if d := shellFolder(csidlPrograms); d != "" {
		return filepath.Join(d, "Forge.lnk")
	}
	return ""
}

func dataFolder() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return ""
	}
	return filepath.Join(base, "Forge")
}

// friendly turns a file-system error into one plain sentence.
func friendly(err error) string {
	switch {
	case errors.Is(err, os.ErrPermission):
		return "Access was denied. Choose a folder inside your user folder, or close any program that is using the files."
	case errors.Is(err, syscall.Errno(112)):
		return "There is not enough free space on that drive."
	}
	return err.Error()
}

func retry(n int, f func() error) (err error) {
	for i := 0; i < n; i++ {
		if err = f(); err == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond) // antivirus scanners often hold a new file for a moment
	}
	return err
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".new"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if err := retry(8, func() error { return os.Rename(tmp, path) }); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func copyFile(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return writeFileAtomic(dst, b)
}

// closeForge asks a running Forge to close (it saves its work first).
func closeForge() error {
	find := func() uintptr {
		w, _, _ := pFindWindowW.Call(ptr(unsafe.Pointer(u16ptr(forgeClass))), 0)
		return w
	}
	w := find()
	if w == 0 {
		return nil
	}
	pPostMessageW.Call(w, wmClose, 0, 0)
	for i := 0; i < 40; i++ {
		time.Sleep(150 * time.Millisecond)
		if find() == 0 {
			time.Sleep(300 * time.Millisecond) // let the process exit and release its file
			return nil
		}
	}
	return errors.New("Forge is still open. Close it, then try again.")
}

// ---------------------------------------------------------------- shortcuts (IShellLinkW)

func createShortcut(lnk, target, workDir, desc string) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := pCoInitializeEx.Call(0, 2); int32(hr) >= 0 {
		defer pCoUninitialize.Call()
	}
	var psl uintptr
	hr, _, _ := pCoCreateInstance.Call(ptr(unsafe.Pointer(&clsidShellLink)), 0, 1,
		ptr(unsafe.Pointer(&iidIShellLinkW)), ptr(unsafe.Pointer(&psl)))
	if int32(hr) < 0 || psl == 0 {
		return fmt.Errorf("Setup could not create a shortcut (0x%08x)", uint32(hr))
	}
	defer syscall.SyscallN(vtbl(psl, 2), psl) // Release

	pTarget, pWork, pDesc := u16ptr(target), u16ptr(workDir), u16ptr(desc)
	syscall.SyscallN(vtbl(psl, 20), psl, uintptr(unsafe.Pointer(pTarget))) // SetPath
	syscall.SyscallN(vtbl(psl, 9), psl, uintptr(unsafe.Pointer(pWork)))    // SetWorkingDirectory
	syscall.SyscallN(vtbl(psl, 7), psl, uintptr(unsafe.Pointer(pDesc)))    // SetDescription
	syscall.SyscallN(vtbl(psl, 17), psl, uintptr(unsafe.Pointer(pTarget)), 0)

	var ppf uintptr
	if r, _, _ := syscall.SyscallN(vtbl(psl, 0), psl, ptr(unsafe.Pointer(&iidIPersistFile)), ptr(unsafe.Pointer(&ppf))); int32(r) < 0 || ppf == 0 {
		return errors.New("Setup could not save the shortcut")
	}
	defer syscall.SyscallN(vtbl(ppf, 2), ppf)
	pLnk := u16ptr(lnk)
	r, _, _ := syscall.SyscallN(vtbl(ppf, 6), ppf, uintptr(unsafe.Pointer(pLnk)), 1) // Save
	runtime.KeepAlive(pTarget)
	runtime.KeepAlive(pWork)
	runtime.KeepAlive(pDesc)
	runtime.KeepAlive(pLnk)
	if int32(r) < 0 {
		return fmt.Errorf("Setup could not save the shortcut (0x%08x)", uint32(r))
	}
	return nil
}

// ---------------------------------------------------------------- registry (Installed apps entry)

func regString(key syscall.Handle, name, val string) {
	u := utf16.Encode([]rune(val))
	u = append(u, 0)
	pRegSetValueExW.Call(uintptr(key), ptr(unsafe.Pointer(u16ptr(name))), 0, regSZ, ptr(unsafe.Pointer(&u[0])), uintptr(len(u)*2))
}

func regDword(key syscall.Handle, name string, v uint32) {
	pRegSetValueExW.Call(uintptr(key), ptr(unsafe.Pointer(u16ptr(name))), 0, regDWORD, ptr(unsafe.Pointer(&v)), 4)
}

func registerUninstall(dir string, sizeKB uint32) error {
	var key syscall.Handle
	r, _, _ := pRegCreateKeyExW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(u16ptr(uninstallKey))), 0, 0, 0, keyWrite, 0, ptr(unsafe.Pointer(&key)), 0)
	if r != 0 {
		return fmt.Errorf("Setup could not register Forge (error %d)", r)
	}
	defer pRegCloseKey.Call(uintptr(key))
	un := filepath.Join(dir, "Uninstall.exe")
	regString(key, "DisplayName", "Forge")
	regString(key, "DisplayVersion", appVersion)
	regString(key, "Publisher", "EmberForge Labs")
	regString(key, "DisplayIcon", filepath.Join(dir, "Forge.exe"))
	regString(key, "InstallLocation", dir)
	regString(key, "InstallDate", time.Now().Format("20060102"))
	regString(key, "UninstallString", `"`+un+`" /uninstall`)
	regString(key, "QuietUninstallString", `"`+un+`" /uninstall /S`)
	regDword(key, "NoModify", 1)
	regDword(key, "NoRepair", 1)
	regDword(key, "EstimatedSize", sizeKB)
	return nil
}

func regQuery(key syscall.Handle, name string) string {
	var typ, size uint32
	np := u16ptr(name)
	if r, _, _ := pRegQueryValueExW.Call(uintptr(key), ptr(unsafe.Pointer(np)), 0, ptr(unsafe.Pointer(&typ)), 0, ptr(unsafe.Pointer(&size))); r != 0 || typ != regSZ || size < 2 {
		return ""
	}
	buf := make([]uint16, size/2+1)
	if r, _, _ := pRegQueryValueExW.Call(uintptr(key), ptr(unsafe.Pointer(np)), 0, ptr(unsafe.Pointer(&typ)), ptr(unsafe.Pointer(&buf[0])), ptr(unsafe.Pointer(&size))); r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// installed reads the existing installation, if there is a usable one.
func installed() (dir, version string, ok bool) {
	var key uintptr
	if r, _, _ := pRegOpenKeyExW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(u16ptr(uninstallKey))), 0, keyRead, ptr(unsafe.Pointer(&key))); r != 0 {
		return "", "", false
	}
	defer pRegCloseKey.Call(key)
	dir = regQuery(syscall.Handle(key), "InstallLocation")
	version = regQuery(syscall.Handle(key), "DisplayVersion")
	if dir == "" || !app.ValidSetupDir(dir) {
		return "", "", false
	}
	if _, err := os.Stat(filepath.Join(dir, "Forge.exe")); err != nil {
		if _, err2 := os.Stat(filepath.Join(dir, "Uninstall.exe")); err2 != nil {
			return "", "", false
		}
	}
	if version == "" {
		version = appVersion
	}
	return dir, version, true
}

// ---------------------------------------------------------------- Explorer: "Import with Forge" and .forge projects

// Forge adds to the shell only for the current user (HKCU\Software\Classes), and removes every key it made when it is
// uninstalled:
//   - an "Import with Forge" entry in the right-click menu of .xml and .obj files, which opens Forge and imports the
//     model at once (it does not change which program opens those files);
//   - the .forge file type: Forge Project, with Forge's icon, opened by a double-click.
const classesKey = `Software\Classes\`

var shellImportExts = []string{".xml", ".obj"}

func regSet(path, name, val string) bool {
	var key syscall.Handle
	r, _, _ := pRegCreateKeyExW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(u16ptr(path))), 0, 0, 0, keyWrite, 0, ptr(unsafe.Pointer(&key)), 0)
	if r != 0 {
		return false
	}
	defer pRegCloseKey.Call(uintptr(key))
	regString(key, name, val)
	return true
}

func registerShell(exe string) {
	cmd := `"` + exe + `" "%1"`
	icon := `"` + exe + `",0`
	for _, ext := range shellImportExts {
		k := classesKey + `SystemFileAssociations\` + ext + `\shell\ForgeImport`
		regSet(k, "", "Import with Forge")
		regSet(k, "Icon", icon)
		regSet(k+`\command`, "", cmd)
	}
	// "Open with": Forge is offered for the model types in the list of programs (the only place Windows 11's short
	// right-click menu shows a program; the full Import with Forge entry is under "Show more options" there). Nothing
	// here changes which program a file opens in by itself.
	regSet(classesKey+"Forge.Model", "", "Model file")
	regSet(classesKey+`Forge.Model\DefaultIcon`, "", icon)
	regSet(classesKey+`Forge.Model\shell\open`, "", "Import with Forge")
	regSet(classesKey+`Forge.Model\shell\open\command`, "", cmd)
	app := classesKey + `Applications\Forge.exe`
	regSet(app, "FriendlyAppName", "Forge")
	regSet(app+`\shell\open`, "", "Import with Forge")
	regSet(app+`\shell\open\command`, "", cmd)
	for _, ext := range append(append([]string{}, shellImportExts...), ".forge") {
		regSet(app+`\SupportedTypes`, ext, "")
	}
	for _, ext := range shellImportExts {
		regSet(classesKey+ext+`\OpenWithProgids`, "Forge.Model", "")
	}
	regSet(classesKey+".forge", "", "Forge.Project")
	regSet(classesKey+"Forge.Project", "", "Forge Project")
	regSet(classesKey+`Forge.Project\DefaultIcon`, "", icon)
	regSet(classesKey+`Forge.Project\shell\open`, "", "Open with Forge")
	regSet(classesKey+`Forge.Project\shell\open\command`, "", cmd)
	pSHChangeNotify.Call(0x08000000, 0, 0, 0) // SHCNE_ASSOCCHANGED: Explorer reads the new entries now
}

func unregisterShell() {
	del := func(path string) {
		pRegDeleteTreeW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(u16ptr(path))))
	}
	for _, ext := range shellImportExts {
		del(classesKey + `SystemFileAssociations\` + ext + `\shell\ForgeImport`)
	}
	del(classesKey + ".forge")
	del(classesKey + "Forge.Project")
	del(classesKey + "Forge.Model")
	del(classesKey + `Applications\Forge.exe`)
	for _, ext := range shellImportExts {
		pRegDeleteKeyValueW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(u16ptr(classesKey+ext+`\OpenWithProgids`))), ptr(unsafe.Pointer(u16ptr("Forge.Model"))))
	}
	pSHChangeNotify.Call(0x08000000, 0, 0, 0)
}

func unregister() {
	pRegDeleteKeyW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(u16ptr(uninstallKey))))
}

// ---------------------------------------------------------------- install / uninstall

func doInstall(o app.SetupOptions, p func(float32, string)) error {
	dir := filepath.Clean(strings.TrimSpace(o.Dir))
	if !app.ValidSetupDir(dir) {
		return errors.New("That is not a valid folder path.")
	}
	p(0.05, "Checking your computer...")
	if err := closeForge(); err != nil {
		return err
	}
	p(0.15, "Creating the install folder...")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("Setup could not create %s.\n\n%s", dir, friendly(err))
	}
	p(0.30, "Copying Forge...")
	data, err := payload()
	if err != nil {
		return err
	}
	exe := filepath.Join(dir, "Forge.exe")
	if err := writeFileAtomic(exe, data); err != nil {
		return fmt.Errorf("Setup could not write Forge.exe to %s.\n\n%s", dir, friendly(err))
	}
	p(0.55, "Adding the uninstaller...")
	un := filepath.Join(dir, "Uninstall.exe")
	if self := selfPath(); self != "" && !samePath(self, un) {
		if err := copyFile(self, un); err != nil {
			return fmt.Errorf("Setup could not add the uninstaller.\n\n%s", friendly(err))
		}
	}
	p(0.72, "Creating shortcuts...")
	for _, s := range []struct {
		want bool
		path string
	}{{o.Desktop, desktopLink()}, {o.StartMenu, startMenuLink()}} {
		if s.path == "" {
			continue
		}
		if s.want {
			if err := createShortcut(s.path, exe, dir, "Forge - 3D model editor"); err != nil {
				return err
			}
		} else {
			os.Remove(s.path) // an update with the option switched off removes the old shortcut
		}
	}
	p(0.88, "Registering Forge with Windows...")
	size := uint32((len(data) + 12<<20) / 1024)
	if st, err := os.Stat(un); err == nil {
		size = uint32((len(data) + int(st.Size())) / 1024)
	}
	if err := registerUninstall(dir, size); err != nil {
		return err
	}
	registerShell(filepath.Join(dir, "Forge.exe")) // the Explorer entries are a convenience: setup does not fail without them
	p(1, "Finishing up...")
	return nil
}

func doUninstall(o app.SetupOptions, p func(float32, string)) error {
	dir := filepath.Clean(strings.TrimSpace(o.Dir))
	if !app.ValidSetupDir(dir) {
		return errors.New("The install folder could not be found.")
	}
	p(0.10, "Closing Forge...")
	if err := closeForge(); err != nil {
		return err
	}
	p(0.30, "Removing shortcuts...")
	for _, s := range []string{desktopLink(), startMenuLink()} {
		if s != "" {
			os.Remove(s)
		}
	}
	removeOldMenuEntry(dir)
	p(0.50, "Removing Forge...")
	for _, f := range []string{"Forge.exe", "Forge.exe.new", "Uninstall.exe.new"} {
		path := filepath.Join(dir, f)
		if err := retry(8, func() error {
			if e := os.Remove(path); e != nil && !errors.Is(e, os.ErrNotExist) {
				return e
			}
			return nil
		}); err != nil {
			return fmt.Errorf("Setup could not remove %s.\n\n%s", path, friendly(err))
		}
	}
	if o.RemoveData {
		p(0.70, "Deleting saved project data...")
		if d := dataFolder(); d != "" {
			os.RemoveAll(d)
		}
	}
	p(0.85, "Unregistering Forge...")
	unregisterShell()
	unregister()
	un := filepath.Join(dir, "Uninstall.exe")
	if self := selfPath(); self != "" && samePath(self, un) {
		pendingDelete = dir // this running copy is removed after the window closes
	} else {
		os.Remove(un)
		os.Remove(dir) // only succeeds when the folder is empty, so nobody's files are touched
	}
	p(1, "Finishing up...")
	return nil
}

var pendingDelete string

// finalize removes the running Uninstall.exe once the process has ended.
func finalize() {
	dir := pendingDelete
	if dir == "" {
		return
	}
	pendingDelete = ""
	un := filepath.Join(dir, "Uninstall.exe")
	cmd := exec.Command("cmd.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow,
		CmdLine: `cmd.exe /D /C "ping 127.0.0.1 -n 3 >nul & del /F /Q "` + un + `" & rmdir "` + dir + `""`}
	cmd.Start()
}
