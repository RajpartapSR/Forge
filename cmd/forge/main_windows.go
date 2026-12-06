//go:build windows

// Command forge is the native Windows version of Forge.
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

const className = "ForgeToolWindow"

// Window sizes in dp (96 dpi pixels): the preferred first size and the smallest the layout supports.
const (
	prefW, prefH = 1280, 800
	minW, minH   = 560, 420
)

// host owns the window and implements app.Host.
type host struct {
	hwnd      uintptr
	hInst     uintptr
	a         *app.App
	c         *gfx.Canvas
	buf       []byte
	w, h      int
	mx, my    float32
	down      [3]bool
	inFrame   bool
	cursor    app.Cursor
	cursors   [5]uintptr
	chrome    app.Chrome
	chromeSet bool
	tracking  bool
	surrogate rune
	trayAdded bool
	notePath  string
	timerSet  bool
}

var H = &host{}

func main() {
	// Windows timers tick every 15.6 ms unless asked for finer steps; animations (the start-up film) run
	// visibly smoother with 1 ms steps.
	if pTimeBeginPeriod.Find() == nil {
		pTimeBeginPeriod.Call(1)
	}
	if pSetProcessDpiCtx.Find() == nil {
		pSetProcessDpiCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}
	// one window at a time: the saved project lives in a single folder
	mu, _, e := pCreateMutexW.Call(0, 0, ptr(unsafe.Pointer(u16ptr("Local\\ForgeTool.SingleInstance"))))
	if e == syscall.Errno(183) && mu != 0 { // ERROR_ALREADY_EXISTS
		if w, _, _ := pFindWindowW.Call(ptr(unsafe.Pointer(u16ptr(className))), 0); w != 0 {
			pShowWindow.Call(w, swRestore)
			pSetForegroundWindow.Call(w)
			if len(os.Args) > 1 { // a file opened from Explorer: hand it to the window that is already open
				sendFilesTo(w, os.Args[1:])
			}
		}
		return
	}

	inst, _, _ := pGetModuleHandleW.Call(0)
	H.hInst = inst
	H.a = app.New(H, app.LoadAssets())

	for i, id := range []uintptr{idcArrow, idcHand, idcIBeam, idcSizeAll, idcSizeWE} {
		H.cursors[i], _, _ = pLoadCursorW.Call(0, id)
	}
	big, _, _ := pLoadImageW.Call(inst, 1, imageIcon, uintptr(sysMetric(11)), uintptr(sysMetric(12)), 0)
	small, _, _ := pLoadImageW.Call(inst, 1, imageIcon, uintptr(sysMetric(49)), uintptr(sysMetric(50)), 0)
	if big == 0 {
		big, _, _ = pLoadIconW.Call(0, 32512)
	}
	wc := wndClassEx{
		size: uint32(unsafe.Sizeof(wndClassEx{})), style: csDblClks,
		wndProc: syscall.NewCallback(wndProc), instance: inst, icon: big, iconSm: small,
		cursor: H.cursors[0], className: u16ptr(className),
	}
	if r, _, _ := pRegisterClassExW.Call(ptr(unsafe.Pointer(&wc))); r == 0 {
		fatal("Forge could not register its window.")
	}

	dpi := uintptr(96)
	if pGetDpiForSystem.Find() == nil {
		if d, _, _ := pGetDpiForSystem.Call(); d != 0 {
			dpi = d
		}
	}
	// Start centered in the usable screen area (not under the taskbar), at the preferred size or at
	// most 80% of that area, so the window never opens bigger than the display allows.
	style := uintptr(wsOverlapped)
	outer := func(cw, ch int) (int, int) {
		rc := rect{0, 0, int32(cw) * int32(dpi) / 96, int32(ch) * int32(dpi) / 96}
		if pAdjustWindowRectExDpi.Find() == nil {
			pAdjustWindowRectExDpi.Call(ptr(unsafe.Pointer(&rc)), style, 0, wsExAcceptFiles, dpi)
		} else {
			pAdjustWindowRectEx.Call(ptr(unsafe.Pointer(&rc)), style, 0, wsExAcceptFiles)
		}
		// the title bar is drawn by the app inside the window, so there is no frame above the client area
		return int(rc.right - rc.left), int(rc.bottom)
	}
	var wa rect
	pSystemParametersInfoW.Call(spiGetWorkArea, 0, ptr(unsafe.Pointer(&wa)), 0)
	waW, waH := int(wa.right-wa.left), int(wa.bottom-wa.top)
	if waW <= 0 || waH <= 0 {
		waW, waH = sysMetric(0), sysMetric(1)
		wa = rect{0, 0, int32(waW), int32(waH)}
	}
	ww, wh := outer(prefW, prefH)
	if lim := waW * 80 / 100; ww > lim {
		ww = lim
	}
	if lim := waH * 80 / 100; wh > lim {
		wh = lim
	}
	if mw, mh := outer(minW, minH); true { // never smaller than the layout can handle, never larger than the screen
		ww, wh = max(ww, min(mw, waW)), max(wh, min(mh, waH))
	}
	wx, wy := int(wa.left)+(waW-ww)/2, int(wa.top)+(waH-wh)/2
	hwnd, _, _ := pCreateWindowExW.Call(wsExAcceptFiles, ptr(unsafe.Pointer(u16ptr(className))), ptr(unsafe.Pointer(u16ptr("Forge"))),
		style, uintptr(wx), uintptr(wy), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	if hwnd == 0 {
		fatal("Forge could not create its window.")
	}
	H.hwnd = hwnd
	setWindowIcons(hwnd, inst)
	H.updateScale()
	// make Windows ask for the client area again now that the title bar is ours (wmNCCalcSize)
	pSetWindowPos.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	pShowWindow.Call(hwnd, swShow)
	pUpdateWindow.Call(hwnd)
	if len(os.Args) > 1 {
		H.event(app.Input{Files: os.Args[1:]}, false)
		H.invalidate()
	}

	var m msg
	for {
		r, _, _ := pGetMessageW.Call(ptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(ptr(unsafe.Pointer(&m)))
		pDispatchMessageW.Call(ptr(unsafe.Pointer(&m)))
	}
}

func fatal(s string) {
	pMessageBoxW.Call(0, ptr(unsafe.Pointer(u16ptr(s))), ptr(unsafe.Pointer(u16ptr("Forge"))), 0x10)
	os.Exit(1)
}

func sysMetric(i int) int { r, _, _ := pGetSystemMetrics.Call(uintptr(i)); return int(r) }

func (h *host) updateScale() {
	dpi := uintptr(96)
	if pGetDpiForWindow.Find() == nil {
		if d, _, _ := pGetDpiForWindow.Call(h.hwnd); d != 0 {
			dpi = d
		}
	}
	h.a.SetScale(float32(dpi) / 96)
}

func (h *host) invalidate() { pInvalidateRect.Call(h.hwnd, 0, 0) }

func keyDown(vk uintptr) bool {
	r, _, _ := pGetKeyState.Call(vk)
	return r&0x8000 != 0
}

// event runs one logic frame (or the final draw frame) of the app.
func (h *host) event(in app.Input, draw bool) {
	if h.inFrame || h.c == nil {
		return
	}
	h.inFrame = true
	defer func() {
		h.inFrame = false
		if r := recover(); r != nil {
			// keep the window alive; the project is autosaved, so nothing is lost. The problem is written to the
			// crash reports on this computer (Help > Crash Reports).
			if h.a != nil {
				h.a.CrashRecovered(r)
			}
			h.invalidate()
		}
	}()
	in.MX, in.MY = h.mx, h.my
	in.Down = h.down
	in.Shift = keyDown(0x10)
	in.Ctrl = keyDown(0x11)
	in.Now = time.Now()
	d, cur := h.a.Frame(h.c, &in, draw)
	h.cursor = cur
	if draw && d > 0 {
		ms := uintptr(d / time.Millisecond)
		if ms < 10 {
			ms = 10
		}
		pSetTimer.Call(h.hwnd, timerFrame, ms, 0)
		h.timerSet = true
	}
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

// syncTitle colors the title bar with the app's accent (Windows 11 honours custom caption
// colors; Windows 10 only follows the dark/light flag, so there it keeps the system look).
func (h *host) syncTitle() {
	c := h.a.Chrome()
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
	pDwmSetWindowAttr.Call(h.hwnd, 19, ptr(unsafe.Pointer(&dark)), 4) // older Windows 10 builds
	for attr, col := range map[uintptr]gfx.Color{34: c.Border, 35: c.Caption, 36: c.Text} {
		v := colorref(col)
		pDwmSetWindowAttr.Call(h.hwnd, attr, ptr(unsafe.Pointer(&v)), 4)
	}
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
	case 0x59:
		return app.KeyY
	case 0x5A:
		return app.KeyZ
	case 0x31, 0x61:
		return app.Key1
	case 0x33, 0x63:
		return app.Key3
	case 0x37, 0x67:
		return app.Key7
	case 0x30, 0x60:
		return app.Key0
	case 0x48:
		return app.KeyH
	case 0x4C:
		return app.KeyL
	case 0x4F:
		return app.KeyO
	case 0x4B:
		return app.KeyK
	case 0x21:
		return app.KeyPageUp
	case 0x22:
		return app.KeyPageDown
	case 0xBB, 0x6B:
		return app.KeyPlus
	case 0xBD, 0x6D:
		return app.KeyMinus
	}
	return app.KeyForVK(vk)
}

func wndProc(hwnd, m, wp, lp uintptr) (ret uintptr) {
	h := H
	if h.hwnd == 0 {
		h.hwnd = hwnd
	}
	defer func() {
		if r := recover(); r != nil {
			h.inFrame = false
			if h.a != nil {
				h.a.CrashRecovered(r)
			}
			ret, _, _ = pDefWindowProcW.Call(hwnd, m, wp, lp)
		}
	}()
	switch m {
	case wmEraseBkgnd:
		return 1
	case wmPaint:
		h.hwnd = hwnd
		h.paint()
		return 0
	case wmSize:
		if wp != 1 { // not minimized
			h.resize(loword(lp), hiword(lp))
			h.invalidate()
		}
		return 0
	case wmNCCalcSize:
		// Forge draws its own title bar: the client area reaches up to the top of the window. The side and bottom
		// borders stay Windows' own, so the window keeps its shadow, its resizing and its snapping.
		if wp != 0 {
			p := (*[4]int32)(unsafe.Pointer(lp)) // the first rectangle: left, top, right, bottom
			top := p[1]
			r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
			p[1] = top
			if isZoomed(hwnd) {
				p[1] += h.frameThickness() // a maximised window reaches past the screen by the frame's width
			}
			return r
		}
	case wmNCHitTest:
		r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
		if r != htClient || h.a == nil || h.hwnd == 0 {
			return r
		}
		pt := point{int32(sword(lp)), int32(sword(lp >> 16))}
		pScreenToClient.Call(hwnd, ptr(unsafe.Pointer(&pt)))
		if !isZoomed(hwnd) { // the top edge, which has no frame of its own any more, still resizes
			edge := int32(6 * h.a.Scale)
			if pt.y >= 0 && pt.y < edge {
				switch {
				case pt.x < 2*edge:
					return htTopLeft
				case pt.x >= int32(h.w)-2*edge:
					return htTopRight
				}
				return htTop
			}
		}
		if h.a.TitleDrag(float32(pt.x), float32(pt.y)) {
			return htCaption
		}
		return htClient
	case wmNCLButtonDown:
		if wp == htCaption { // a press on the title bar closes an open menu, as a press anywhere else does
			h.a.DismissMenus()
			h.event(app.Input{}, false)
			h.invalidate()
		}
	case wmGetMinMaxInfo:
		mm := (*[10]int32)(unsafe.Pointer(lp))
		sc := float32(1)
		if h.a != nil {
			sc = h.a.Scale
		}
		rc := rect{0, 0, int32(float32(minW) * sc), int32(float32(minH) * sc)}
		if pAdjustWindowRectExDpi.Find() == nil {
			pAdjustWindowRectExDpi.Call(ptr(unsafe.Pointer(&rc)), wsOverlapped, 0, wsExAcceptFiles, uintptr(sc*96))
		} else {
			pAdjustWindowRectEx.Call(ptr(unsafe.Pointer(&rc)), wsOverlapped, 0, wsExAcceptFiles)
		}
		mm[6], mm[7] = rc.right-rc.left, rc.bottom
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
		// A button-up can be lost (released over another window, a dialog
		// or the title bar); the move message still says what is really held.
		for b, flag := range [3]uintptr{0x0001, 0x0002, 0x0010} {
			if h.down[b] && wp&flag == 0 {
				h.mouseButton(b, false, false)
			}
		}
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
	case wmLButtonDown, wmLButtonDblClk, wmLButtonUp, wmRButtonDown, wmRButtonDblClk, wmRButtonUp, wmMButtonDown, wmMButtonDblClk, wmMButtonUp:
		h.mx, h.my = float32(sword(lp)), float32(sword(lp>>16))
		btn := 0
		switch m {
		case wmRButtonDown, wmRButtonDblClk, wmRButtonUp:
			btn = 1
		case wmMButtonDown, wmMButtonDblClk, wmMButtonUp:
			btn = 2
		}
		switch m {
		case wmLButtonUp, wmRButtonUp, wmMButtonUp:
			h.mouseButton(btn, false, false)
		default:
			h.mouseButton(btn, true, m == wmLButtonDblClk)
		}
		return 0
	case wmMouseWheel:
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
		// let TranslateMessage turn the rest into WM_CHAR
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
	case wmKillFocus, wmCancelMode, wmCaptureChanged:
		// Focus or mouse capture was taken away mid-drag: no button-up will
		// ever arrive, so let go of everything that is held.
		for b := 0; b < 3; b++ {
			if h.down[b] {
				h.mouseButton(b, false, false)
			}
		}
	case wmCopyData: // files from a second Forge started by Explorer ("Import with Forge" or a double-click)
		if files := filesFromCopyData(lp); len(files) > 0 {
			h.event(app.Input{Files: files}, false)
			h.invalidate()
			return 1
		}
		return 0
	case wmDropFiles:
		n, _, _ := pDragQueryFileW.Call(wp, 0xFFFFFFFF, 0, 0)
		var files []string
		for i := uintptr(0); i < n; i++ {
			l, _, _ := pDragQueryFileW.Call(wp, i, 0, 0)
			b := make([]uint16, l+1)
			pDragQueryFileW.Call(wp, i, ptr(unsafe.Pointer(&b[0])), l+1)
			files = append(files, syscall.UTF16ToString(b))
		}
		pDragFinish.Call(wp)
		h.event(app.Input{Files: files}, false)
		h.invalidate()
		return 0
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
		switch wp {
		case timerFrame:
			pKillTimer.Call(hwnd, timerFrame)
			h.invalidate()
		case timerTray:
			pKillTimer.Call(hwnd, timerTray)
			h.removeTray()
		}
		return 0
	case wmApp:
		// background work finished: run its follow-up on this thread
		h.event(app.Input{}, false)
		h.invalidate()
		return 0
	case wmTray:
		if lp == ninBalloonClick && h.notePath != "" {
			h.RevealFile(h.notePath)
		}
		return 0
	case wmEndSession:
		if wp != 0 {
			h.a.Shutdown()
		}
	case wmClose:
		h.a.Shutdown()
		h.removeTray()
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, m, wp, lp)
	return r
}

// ---------------------------------------------------------------- app.Host

func (h *host) Wake() {
	if h.hwnd != 0 {
		pPostMessageW.Call(h.hwnd, wmApp, 0, 0)
	}
}

func (h *host) Quit() { pPostMessageW.Call(h.hwnd, wmClose, 0, 0) }

func isZoomed(hwnd uintptr) bool {
	r, _, _ := pIsZoomed.Call(hwnd)
	return r != 0
}

// frameThickness is the width of the sizing frame at the window's scale.
func (h *host) frameThickness() int32 {
	dpi := uintptr(96 * h.a.Scale)
	if pGetSystemMetricsDpi.Find() == nil {
		a, _, _ := pGetSystemMetricsDpi.Call(smCyFrame, dpi)
		b, _, _ := pGetSystemMetricsDpi.Call(smPaddedBorder, dpi)
		return int32(a + b)
	}
	return int32(sysMetric(smCyFrame) + sysMetric(smPaddedBorder))
}

func (h *host) Minimize() { pShowWindow.Call(h.hwnd, swMinimize) }
func (h *host) ToggleMaximize() {
	if isZoomed(h.hwnd) {
		pShowWindow.Call(h.hwnd, swRestore)
	} else {
		pShowWindow.Call(h.hwnd, swMaximize)
	}
}
func (h *host) Maximized() bool { return h.hwnd != 0 && isZoomed(h.hwnd) }

func (h *host) DataDir() string {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	d := filepath.Join(base, "Forge")
	os.MkdirAll(d, 0o755)
	return d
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

func filterString(filters []app.Filter) []uint16 {
	var out []uint16
	add := func(s string) { out = append(out, utf16.Encode([]rune(s))...); out = append(out, 0) }
	for _, f := range filters {
		var pats []string
		for _, e := range f.Exts {
			pats = append(pats, "*."+e)
		}
		p := strings.Join(pats, ";")
		add(f.Name + " (" + strings.Join(pats, ", ") + ")")
		add(p)
	}
	add("All files (*.*)")
	add("*.*")
	return append(out, 0)
}

func (h *host) dialog(save bool, title, defName string, filters []app.Filter, startDir string) (string, bool) {
	file := make([]uint16, 32768)
	copy(file, utf16.Encode([]rune(defName)))
	flt := filterString(filters)
	ofn := openFileName{
		structSize: uint32(unsafe.Sizeof(openFileName{})), owner: h.hwnd,
		filter: &flt[0], filterIndex: 1, file: &file[0], maxFile: uint32(len(file)),
		title: u16ptr(title),
		flags: ofnExplorer | ofnNoChangeDir | ofnPathMustExist | ofnHideReadOnly,
	}
	if startDir != "" {
		if st, err := os.Stat(startDir); err == nil && st.IsDir() {
			ofn.initialDir = u16ptr(startDir)
		}
	}
	proc := pGetOpenFileNameW
	if save {
		proc = pGetSaveFileNameW
		ofn.flags |= ofnOverwritePrompt
		if len(filters) > 0 && len(filters[0].Exts) > 0 {
			ofn.defExt = u16ptr(filters[0].Exts[0])
		}
	} else {
		ofn.flags |= ofnFileMustExist
	}
	r, _, _ := proc.Call(ptr(unsafe.Pointer(&ofn)))
	// the dialog reads these through addresses stored in ofn as plain pointers; keep them alive while it is open
	runtime.KeepAlive(&ofn)
	runtime.KeepAlive(flt)
	h.down = [3]bool{}
	pReleaseCapture.Call()
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(file), true
}

func (h *host) OpenFile(title string, filters []app.Filter, startDir string) (string, bool) {
	return h.dialog(false, title, "", filters, startDir)
}

func (h *host) SaveFile(title, defaultName string, filters []app.Filter, startDir string) (string, bool) {
	return h.dialog(true, title, defaultName, filters, startDir)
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

func (h *host) RevealFile(path string) {
	path = filepath.Clean(path)
	if _, err := os.Stat(path); err != nil {
		// the file is gone (moved or renamed): open the folder it was in, or the closest one that still exists
		for dir := filepath.Dir(path); dir != "" && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if st, e := os.Stat(dir); e == nil && st.IsDir() {
				pShellExecuteW.Call(0, ptr(unsafe.Pointer(u16ptr("open"))), ptr(unsafe.Pointer(u16ptr(dir))), 0, 0, swShow)
				return
			}
		}
		return
	}
	// Explorer with /select opens the folder with the file highlighted; ShellExecute makes Windows find Explorer itself
	args := `/select,"` + path + `"`
	if r, _, _ := pShellExecuteW.Call(0, ptr(unsafe.Pointer(u16ptr("open"))), ptr(unsafe.Pointer(u16ptr("explorer.exe"))),
		ptr(unsafe.Pointer(u16ptr(args))), 0, swShow); r > 32 {
		return
	}
	cmd := exec.Command("explorer.exe")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe ` + args}
	if cmd.Start() == nil {
		go cmd.Wait()
		return
	}
	pShellExecuteW.Call(0, ptr(unsafe.Pointer(u16ptr("open"))), ptr(unsafe.Pointer(u16ptr(filepath.Dir(path)))), 0, 0, swShow)
}

func (h *host) OpenURL(url string) {
	pShellExecuteW.Call(0, ptr(unsafe.Pointer(u16ptr("open"))), ptr(unsafe.Pointer(u16ptr(url))), 0, 0, swShow)
}

// Notify shows a Windows notification (a tray balloon that Windows presents as a toast).
func (h *host) Notify(title, message, path string) {
	h.notePath = path
	nd := notifyIconData{size: uint32(unsafe.Sizeof(notifyIconData{})), hwnd: h.hwnd, id: 1,
		flags: nifMessage | nifIcon | nifTip | nifInfo, callbackMessage: wmTray, infoFlags: niifInfo}
	nd.icon = loadAppIcon(h.hInst, iconResource(), true)
	if nd.icon == 0 {
		nd.icon, _, _ = pLoadIconW.Call(0, 32512)
	}
	copy(nd.tip[:127], utf16.Encode([]rune("Forge")))
	copy(nd.info[:255], utf16.Encode([]rune(message)))
	copy(nd.infoTitle[:63], utf16.Encode([]rune(title)))
	cmd := uintptr(nimAdd)
	if h.trayAdded {
		cmd = nimModify
	}
	if r, _, _ := pShellNotifyIconW.Call(cmd, ptr(unsafe.Pointer(&nd))); r != 0 {
		h.trayAdded = true
		pSetTimer.Call(h.hwnd, timerTray, 12000, 0)
	}
}

func (h *host) removeTray() {
	if !h.trayAdded {
		return
	}
	nd := notifyIconData{size: uint32(unsafe.Sizeof(notifyIconData{})), hwnd: h.hwnd, id: 1}
	pShellNotifyIconW.Call(nimDelete, ptr(unsafe.Pointer(&nd)))
	h.trayAdded = false
}

var _ app.Host = (*host)(nil)
