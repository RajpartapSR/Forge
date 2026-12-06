//go:build windows

// Command setup is the Windows installer (and uninstaller) for Forge.
package main

import (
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
	"forge/gfx"
)

func init() { runtime.LockOSThread() }

const className = "ForgeSetupWindow"

const (
	winW, winH = 720, 600 // client size in dp
)

type host struct {
	hwnd      uintptr
	hInst     uintptr
	s         *app.Setup
	c         *gfx.Canvas
	buf       []byte
	w, h      int
	mx, my    float32
	down      [3]bool
	inFrame   bool
	cursor    app.Cursor
	cursors   [4]uintptr
	chrome    app.Chrome
	chromeSet bool
	fit       float32 // 1, or less when the wizard had to shrink to fit a small screen
	tracking  bool
	surrogate rune
}

var H = &host{fit: 1}

type cliOptions struct {
	silent, uninstall, noDesktop, noMenu, removeData bool
	dir                                              string
}

func parseArgs() cliOptions {
	var o cliOptions
	if strings.HasPrefix(strings.ToLower(filepath.Base(selfPath())), "uninstall") {
		o.uninstall = true
	}
	for _, a := range os.Args[1:] {
		l := strings.ToLower(a)
		switch {
		case l == "/s" || l == "/silent" || l == "/verysilent" || l == "-s":
			o.silent = true
		case l == "/uninstall" || l == "--uninstall":
			o.uninstall = true
		case l == "/nodesktop":
			o.noDesktop = true
		case l == "/nostartmenu":
			o.noMenu = true
		case l == "/removedata":
			o.removeData = true
		case strings.HasPrefix(l, "/dir="):
			o.dir = strings.Trim(a[5:], `"`)
		case strings.HasPrefix(l, "/d="):
			o.dir = strings.Trim(a[3:], `"`)
		}
	}
	return o
}

func main() {
	if pSetProcessDpiCtx.Find() == nil {
		pSetProcessDpiCtx.Call(^uintptr(3)) // per-monitor v2
	}
	cli := parseArgs()
	h := H
	if cli.silent {
		os.Exit(h.runSilent(cli))
	}

	mu, _, e := pCreateMutexW.Call(0, 0, ptr(unsafe.Pointer(u16ptr("Local\\ForgeSetup.SingleInstance"))))
	if e == syscall.Errno(183) && mu != 0 {
		if w, _, _ := pFindWindowW.Call(ptr(unsafe.Pointer(u16ptr(className))), 0); w != 0 {
			pShowWindow.Call(w, swRestore)
			pSetForegroundWindow.Call(w)
		}
		return
	}
	pCoInitializeEx.Call(0, 2)

	inst, _, _ := pGetModuleHandleW.Call(0)
	h.hInst = inst
	mode := app.SetupInstall
	if cli.uninstall {
		mode = app.SetupUninstall
	}
	h.s = app.NewSetup(h, app.LoadAssets(), mode, appVersion)

	for i, id := range []uintptr{idcArrow, idcHand, idcIBeam, idcSizeAll} {
		h.cursors[i], _, _ = pLoadCursorW.Call(0, id)
	}
	big, _, _ := pLoadImageW.Call(inst, 1, imageIcon, uintptr(sysMetric(11)), uintptr(sysMetric(12)), 0)
	small, _, _ := pLoadImageW.Call(inst, 1, imageIcon, uintptr(sysMetric(49)), uintptr(sysMetric(50)), 0)
	if big == 0 {
		big, _, _ = pLoadIconW.Call(0, 32512)
	}
	wc := wndClassEx{
		size: uint32(unsafe.Sizeof(wndClassEx{})), style: csDblClks,
		wndProc: syscall.NewCallback(wndProc), instance: inst, icon: big, iconSm: small,
		cursor: h.cursors[0], className: u16ptr(className),
	}
	if r, _, _ := pRegisterClassExW.Call(ptr(unsafe.Pointer(&wc))); r == 0 {
		fatal("Setup could not register its window.")
	}

	dpi := uintptr(96)
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d != 0 {
			dpi = d
		}
	}
	var wa rect
	pSystemParametersInfoW.Call(spiGetWorkArea, 0, ptr(unsafe.Pointer(&wa)), 0)
	if wa.right <= wa.left {
		wa = rect{0, 0, int32(sysMetric(0)), int32(sysMetric(1))}
	}
	// The wizard is a fixed-size window. If the usable screen area is too small for it at the
	// current display scale (a small laptop at 125-150%), shrink it to fit instead of overflowing.
	outer := func(f float32) (int, int) {
		rc := rect{0, 0, int32(float32(winW) * float32(dpi) / 96 * f), int32(float32(winH) * float32(dpi) / 96 * f)}
		if pAdjustWindowRectExDpi.Find() == nil {
			pAdjustWindowRectExDpi.Call(ptr(unsafe.Pointer(&rc)), wsSetupWindow, 0, 0, dpi)
		} else {
			pAdjustWindowRectEx.Call(ptr(unsafe.Pointer(&rc)), wsSetupWindow, 0, 0)
		}
		// the title bar is drawn by the wizard inside the window: no frame above the client area
		return int(rc.right - rc.left), int(rc.bottom)
	}
	h.fit = 1
	waW, waH := int(wa.right-wa.left), int(wa.bottom-wa.top)
	ww, wh := outer(1)
	if lim := waH * 92 / 100; wh > lim {
		frame := wh - int(float32(winH)*float32(dpi)/96)
		h.fit = float32(lim-frame) / (float32(winH) * float32(dpi) / 96)
	}
	if lim := waW * 92 / 100; ww > lim {
		frame := ww - int(float32(winW)*float32(dpi)/96)
		if f := float32(lim-frame) / (float32(winW) * float32(dpi) / 96); f < h.fit {
			h.fit = f
		}
	}
	if h.fit < 0.75 {
		h.fit = 0.75
	}
	ww, wh = outer(h.fit)
	x, y := int(wa.left)+(waW-ww)/2, int(wa.top)+(waH-wh)/2
	x, y = max(x, int(wa.left)), max(y, int(wa.top))
	title := "Forge Setup"
	if cli.uninstall {
		title = "Uninstall Forge"
	}
	hwnd, _, _ := pCreateWindowExW.Call(0, ptr(unsafe.Pointer(u16ptr(className))), ptr(unsafe.Pointer(u16ptr(title))),
		wsSetupWindow, uintptr(x), uintptr(y), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	if hwnd == 0 {
		fatal("Setup could not create its window.")
	}
	h.hwnd = hwnd
	setWindowIcons(hwnd, inst)
	h.updateScale()
	pSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)
	pSetForegroundWindow.Call(hwnd)

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(ptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(ptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(ptr(unsafe.Pointer(&m)))
	}
	finalize()
}

// runSilent installs or removes without a window (for /S).
func (h *host) runSilent(cli cliOptions) int {
	logf := func(s string) {
		os.WriteFile(filepath.Join(os.TempDir(), "forge-setup.log"), []byte(time.Now().Format(time.RFC3339)+" "+s+"\r\n"), 0o644)
	}
	nop := func(float32, string) {}
	dir, _, ok := installed()
	if cli.dir != "" {
		dir = cli.dir
	}
	if dir == "" {
		dir = h.DefaultDir()
	}
	var err error
	if cli.uninstall {
		if !ok && cli.dir == "" {
			return 0
		}
		err = doUninstall(app.SetupOptions{Dir: dir, RemoveData: cli.removeData}, nop)
		finalize()
	} else {
		err = doInstall(app.SetupOptions{Dir: dir, Desktop: !cli.noDesktop, StartMenu: !cli.noMenu}, nop)
	}
	if err != nil {
		logf(err.Error())
		return 1
	}
	return 0
}

func fatal(s string) {
	pMessageBoxW.Call(0, ptr(unsafe.Pointer(u16ptr(s))), ptr(unsafe.Pointer(u16ptr("Forge Setup"))), 0x10)
	os.Exit(1)
}

func (h *host) updateScale() {
	dpi := uintptr(96)
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(h.hwnd); d != 0 {
			dpi = d
		}
	}
	h.s.SetScale(float32(dpi) / 96 * h.fit)
}

func (h *host) invalidate() { pInvalidateRect.Call(h.hwnd, 0, 0) }

// event runs one logic frame (or the final draw frame).
func (h *host) event(in app.Input, draw bool) {
	if h.inFrame || h.c == nil {
		return
	}
	h.inFrame = true
	defer func() {
		h.inFrame = false
		if r := recover(); r != nil {
			h.invalidate()
		}
	}()
	in.MX, in.MY = h.mx, h.my
	in.Down = h.down
	in.Shift = keyDown(0x10)
	in.Now = time.Now()
	d, cur := h.s.Frame(h.c, &in, draw)
	h.cursor = cur
	if draw && d > 0 {
		ms := uintptr(d / time.Millisecond)
		if ms < 10 {
			ms = 10
		}
		pSetTimer.Call(h.hwnd, timerFrame, ms, 0)
	}
}

func (h *host) syncTitle() {
	c := h.s.Chrome()
	if h.chromeSet && c == h.chrome {
		return
	}
	h.chrome, h.chromeSet = c, true
	colorref := func(c gfx.Color) int32 { return int32(c.R) | int32(c.G)<<8 | int32(c.B)<<16 }
	dark := int32(0)
	if c.DarkGlyphs {
		dark = 1
	}
	pDwmSetWindowAttr.Call(h.hwnd, 20, ptr(unsafe.Pointer(&dark)), 4)
	pDwmSetWindowAttr.Call(h.hwnd, 19, ptr(unsafe.Pointer(&dark)), 4)
	for attr, col := range map[uintptr]gfx.Color{34: c.Border, 35: c.Caption, 36: c.Text} {
		v := colorref(col)
		pDwmSetWindowAttr.Call(h.hwnd, attr, ptr(unsafe.Pointer(&v)), 4)
	}
}

func wndProc(hwnd, m, wp, lp uintptr) (ret uintptr) {
	h := H
	if h.hwnd == 0 {
		h.hwnd = hwnd
	}
	defer func() {
		if r := recover(); r != nil {
			h.inFrame = false
			ret, _, _ = pDefWindowProcW.Call(hwnd, m, wp, lp)
		}
	}()
	switch m {
	case wmEraseBkgnd:
		return 1
	case wmNCCalcSize:
		// the wizard draws its own title bar: the client area reaches up to the top of the window
		if wp != 0 {
			p := (*[4]int32)(unsafe.Pointer(lp)) // the first rectangle: left, top, right, bottom
			top := p[1]
			r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
			p[1] = top
			return r
		}
	case wmNCHitTest:
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		if r != htClient || h.s == nil || h.hwnd == 0 {
			return r
		}
		pt := point{int32(sword(lp)), int32(sword(lp >> 16))}
		pScreenToClient.Call(hwnd, ptr(unsafe.Pointer(&pt)))
		if h.s.TitleDrag(float32(pt.x), float32(pt.y)) {
			return htCaption
		}
		return htClient
	case wmPaint:
		h.hwnd = hwnd
		h.paint()
		return 0
	case wmSize:
		if wp != 1 {
			h.resize(loword(lp), hiword(lp))
			h.invalidate()
		}
		return 0
	case wmDpiChanged:
		r := (*rect)(unsafe.Pointer(lp))
		pSetWindowPos.Call(hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), swpNoZOrder|swpNoActivate)
		h.hwnd = hwnd
		h.updateScale()
		h.invalidate()
		return 0
	case wmMouseMove:
		h.mx, h.my = float32(sword(lp)), float32(sword(lp>>16))
		if !h.tracking {
			h.tracking = true
			t := trackMouseEvent{size: uint32(unsafe.Sizeof(trackMouseEvent{})), flags: tmeLeave, hwnd: hwnd}
			pTrackMouseEvent.Call(ptr(unsafe.Pointer(&t)))
		}
		h.event(app.Input{}, false)
		h.invalidate()
		return 0
	case wmMouseLeave:
		h.tracking = false
		if !(h.down[0] || h.down[1] || h.down[2]) {
			h.mx, h.my = -1, -1
			h.event(app.Input{}, false)
			h.invalidate()
		}
		return 0
	case wmLButtonDown, wmLButtonDblClk, wmLButtonUp:
		h.mx, h.my = float32(sword(lp)), float32(sword(lp>>16))
		h.mouseButton(0, m != wmLButtonUp, m == wmLButtonDblClk)
		return 0
	case wmMouseWheel: // the wheel scrolls the licence and notice pages
		h.event(app.Input{Wheel: float32(int16(hiword(wp))) / 120}, false)
		h.invalidate()
		return 0
	case wmKeyDown:
		if k := vkToKey(wp); k != app.KeyNone {
			h.event(app.Input{Keys: []app.KeyPress{{Key: k, Ctrl: keyDown(0x11), Shift: keyDown(0x10)}}}, false)
			h.invalidate()
			if k == app.KeyTab {
				return 0
			}
		}
	case wmChar:
		r := rune(wp)
		switch {
		case r >= 0xD800 && r < 0xDC00:
			h.surrogate = r
			return 0
		case r >= 0xDC00 && r < 0xE000:
			if h.surrogate != 0 {
				r = utf16.DecodeRune(h.surrogate, r)
				h.surrogate = 0
			}
		case r < 32 || r == 127:
			return 0
		}
		h.event(app.Input{Chars: []rune{r}}, false)
		h.invalidate()
		return 0
	case wmKillFocus:
		if h.down[0] {
			h.mouseButton(0, false, false)
		}
	case wmSetCursor:
		if loword(lp) == 1 {
			c := h.cursor
			if int(c) >= len(h.cursors) {
				c = 0
			}
			pSetCursor.Call(h.cursors[c])
			return 1
		}
	case wmSettingChange, wmSysColorChang, wmThemeChanged:
		setWindowIcons(h.hwnd, h.hInst) // the taskbar or High Contrast settings may have changed
		h.invalidate()
	case wmTimer:
		if wp == timerFrame {
			pKillTimer.Call(hwnd, timerFrame)
			h.invalidate()
		}
		return 0
	case wmApp:
		h.event(app.Input{}, false)
		h.invalidate()
		return 0
	case wmClose:
		if h.s != nil && h.s.Busy() {
			return 0 // never leave a half-copied install
		}
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

// ---------------------------------------------------------------- app.SetupHost

func (h *host) Wake() {
	if h.hwnd != 0 {
		pPostMessageW.Call(h.hwnd, wmApp, 0, 0)
	}
}
func (h *host) Quit()                                                        { pPostMessageW.Call(h.hwnd, wmClose, 0, 0) }
func (h *host) Minimize()                                                    { pShowWindow.Call(h.hwnd, swMinimize) }
func (h *host) ToggleMaximize()                                              {} // the wizard has a fixed size
func (h *host) Maximized() bool                                              { return false }
func (h *host) DataDir() string                                              { return os.TempDir() }
func (h *host) Notify(title, message, path string)                           {}
func (h *host) RevealFile(path string)                                       {}
func (h *host) OpenFile(string, []app.Filter, string) (string, bool)         { return "", false }
func (h *host) SaveFile(string, string, []app.Filter, string) (string, bool) { return "", false }

func (h *host) DefaultDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if d, err := os.UserCacheDir(); err == nil {
			base = d
		}
	}
	if base == "" {
		base = `C:\Users\Public`
	}
	return filepath.Join(base, "Programs", "Forge")
}

func (h *host) Existing() (string, string, bool) { return installed() }

func (h *host) DiskNeedMB() int {
	n := payloadSize()
	if st, err := os.Stat(selfPath()); err == nil {
		n += int(st.Size())
	}
	return n/(1<<20) + 1
}

func (h *host) Install(o app.SetupOptions, p func(float32, string)) error   { return doInstall(o, p) }
func (h *host) Uninstall(o app.SetupOptions, p func(float32, string)) error { return doUninstall(o, p) }

func (h *host) Launch(dir string) {
	cmd := exec.Command(filepath.Join(dir, "Forge.exe"))
	cmd.Dir = dir
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

func (h *host) BrowseFolder(start string) (string, bool) {
	name := make([]uint16, 520)
	bi := browseInfo{owner: h.hwnd, displayName: &name[0], title: u16ptr("Choose where to install Forge"), flags: 0x41} // return only file-system folders, new dialog style
	pidl, _, _ := pSHBrowseForFolderW.Call(ptr(unsafe.Pointer(&bi)))
	h.down = [3]bool{}
	pReleaseCapture.Call()
	if pidl == 0 {
		return "", false
	}
	defer pCoTaskMemFree.Call(pidl)
	path := make([]uint16, 520)
	if r, _, _ := pSHGetPathFromIDListW.Call(pidl, ptr(unsafe.Pointer(&path[0]))); r == 0 {
		return "", false
	}
	d := syscall.UTF16ToString(path)
	if !strings.EqualFold(filepath.Base(d), "Forge") {
		d = filepath.Join(d, "Forge") // keep Forge's files in a folder of their own
	}
	return d, true
}

var _ app.SetupHost = (*host)(nil)

func keyDown(vk uintptr) bool {
	r, _, _ := pGetKeyState.Call(vk)
	return r&0x8000 != 0
}

func sysMetric(i int) int { r, _, _ := pGetSystemMetrics.Call(uintptr(i)); return int(r) }

func vkToKey(vk uintptr) app.Key {
	switch vk {
	case 0x08:
		return app.KeyBackspace
	case 0x09:
		return app.KeyTab
	case 0x0D:
		return app.KeyEnter
	case 0x1B:
		return app.KeyEscape
	case 0x23:
		return app.KeyEnd
	case 0x24:
		return app.KeyHome
	case 0x25:
		return app.KeyLeft
	case 0x26:
		return app.KeyUp
	case 0x27:
		return app.KeyRight
	case 0x28:
		return app.KeyDown
	case 0x2E:
		return app.KeyDelete
	case 0x41:
		return app.KeyA
	case 0x43:
		return app.KeyC
	case 0x56:
		return app.KeyV
	case 0x58:
		return app.KeyX
	case 0xBB, 0x6B:
		return app.KeyPlus
	case 0xBD, 0x6D:
		return app.KeyMinus
	}
	return app.KeyNone
}

func (h *host) ClipboardGet() string {
	if r, _, _ := pOpenClipboard.Call(h.hwnd); r == 0 {
		return ""
	}
	defer pCloseClipboard.Call()
	hm, _, _ := pGetClipboardData.Call(cfUnicodeText)
	if hm == 0 {
		return ""
	}
	p, _, _ := pGlobalLock.Call(hm)
	if p == 0 {
		return ""
	}
	defer pGlobalUnlock.Call(hm)
	size, _, _ := pGlobalSize.Call(hm)
	n := int(size / 2)
	if n == 0 {
		return ""
	}
	u := unsafe.Slice((*uint16)(unsafe.Pointer(p)), n)
	end := 0
	for end < n && u[end] != 0 {
		end++
	}
	return strings.ReplaceAll(string(utf16.Decode(u[:end])), "\r", "")
}

func (h *host) ClipboardSet(s string) {
	u := utf16.Encode([]rune(strings.ReplaceAll(s, "\n", "\r\n")))
	u = append(u, 0)
	hm, _, _ := pGlobalAlloc.Call(gmemMoveable, uintptr(len(u)*2))
	if hm == 0 {
		return
	}
	p, _, _ := pGlobalLock.Call(hm)
	if p == 0 {
		pGlobalFree.Call(hm)
		return
	}
	copy(unsafe.Slice((*uint16)(unsafe.Pointer(p)), len(u)), u)
	pGlobalUnlock.Call(hm)
	if r, _, _ := pOpenClipboard.Call(h.hwnd); r == 0 {
		pGlobalFree.Call(hm)
		return
	}
	pEmptyClipboard.Call()
	if r, _, _ := pSetClipboardData.Call(cfUnicodeText, hm); r == 0 {
		pGlobalFree.Call(hm)
	}
	pCloseClipboard.Call()
}

func (h *host) SystemDark() bool {
	var key uintptr
	sub := u16ptr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	if r, _, _ := pRegOpenKeyExW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(sub)), 0, keyRead, ptr(unsafe.Pointer(&key))); r != 0 {
		return false
	}
	defer pRegCloseKey.Call(key)
	var val, typ uint32
	size := uint32(4)
	if r, _, _ := pRegQueryValueExW.Call(key, ptr(unsafe.Pointer(u16ptr("AppsUseLightTheme"))), 0,
		ptr(unsafe.Pointer(&typ)), ptr(unsafe.Pointer(&val)), ptr(unsafe.Pointer(&size))); r != 0 {
		return false
	}
	return val == 0
}

func (h *host) OpenURL(url string) {
	pShellExecuteW.Call(0, ptr(unsafe.Pointer(u16ptr("open"))), ptr(unsafe.Pointer(u16ptr(url))), 0, 0, swShow)
}

func (h *host) paint() {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(h.hwnd, ptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(h.hwnd, ptr(unsafe.Pointer(&ps)))
	if h.c == nil {
		return
	}
	if !h.inFrame { // a dialog can pump paint messages while a frame is running; then show the last picture
		h.event(app.Input{}, true)
		h.syncTitle()
	}
	pix := h.c.Img.Pix
	n := h.w * h.h
	src := unsafe.Slice((*uint32)(unsafe.Pointer(&pix[0])), n)
	dst := unsafe.Slice((*uint32)(unsafe.Pointer(&h.buf[0])), n)
	for i, v := range src {
		dst[i] = (v & 0xff00ff00) | (v>>16)&0xff | (v&0xff)<<16
	}
	bi := bitmapInfoHeader{size: 40, width: int32(h.w), height: -int32(h.h), planes: 1, bitCount: 32, compression: biRGB}
	pStretchDIBits.Call(hdc, 0, 0, uintptr(h.w), uintptr(h.h), 0, 0, uintptr(h.w), uintptr(h.h),
		ptr(unsafe.Pointer(&h.buf[0])), ptr(unsafe.Pointer(&bi)), dibRGBColors, srcCopy)
}

func (h *host) resize(w, hh int) {
	if w <= 0 || hh <= 0 {
		return
	}
	if h.c != nil && w == h.w && hh == h.h {
		return
	}
	h.w, h.h = w, hh
	h.c = gfx.NewCanvas(w, hh)
	h.buf = make([]byte, w*hh*4)
}

func (h *host) mouseButton(b int, down bool, dbl bool) {
	in := app.Input{DoubleClick: dbl}
	if down {
		any := h.down[0] || h.down[1] || h.down[2]
		if !any {
			pSetCapture.Call(h.hwnd)
		}
		h.down[b] = true
		in.Pressed[b] = true
	} else {
		h.down[b] = false
		in.Released[b] = true
	}
	h.event(in, false)
	if !down && !(h.down[0] || h.down[1] || h.down[2]) {
		pReleaseCapture.Call()
	}
	h.invalidate()
}
