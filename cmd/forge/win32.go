//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	pRegisterClassExW      = user32.NewProc("RegisterClassExW")
	pCreateWindowExW       = user32.NewProc("CreateWindowExW")
	pDefWindowProcW        = user32.NewProc("DefWindowProcW")
	pDestroyWindow         = user32.NewProc("DestroyWindow")
	pShowWindow            = user32.NewProc("ShowWindow")
	pUpdateWindow          = user32.NewProc("UpdateWindow")
	pGetMessageW           = user32.NewProc("GetMessageW")
	pTranslateMessage      = user32.NewProc("TranslateMessage")
	pDispatchMessageW      = user32.NewProc("DispatchMessageW")
	pPostMessageW          = user32.NewProc("PostMessageW")
	pPostQuitMessage       = user32.NewProc("PostQuitMessage")
	pInvalidateRect        = user32.NewProc("InvalidateRect")
	pBeginPaint            = user32.NewProc("BeginPaint")
	pEndPaint              = user32.NewProc("EndPaint")
	pSetTimer              = user32.NewProc("SetTimer")
	pKillTimer             = user32.NewProc("KillTimer")
	pSetCapture            = user32.NewProc("SetCapture")
	pReleaseCapture        = user32.NewProc("ReleaseCapture")
	pGetKeyState           = user32.NewProc("GetKeyState")
	pLoadCursorW           = user32.NewProc("LoadCursorW")
	pSetCursor             = user32.NewProc("SetCursor")
	pLoadImageW            = user32.NewProc("LoadImageW")
	pLoadIconW             = user32.NewProc("LoadIconW")
	pGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	pSetWindowPos          = user32.NewProc("SetWindowPos")
	pSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	pTrackMouseEvent       = user32.NewProc("TrackMouseEvent")
	pFindWindowW           = user32.NewProc("FindWindowW")
	pSetForegroundWindow   = user32.NewProc("SetForegroundWindow")
	pMessageBoxW           = user32.NewProc("MessageBoxW")
	pOpenClipboard         = user32.NewProc("OpenClipboard")
	pCloseClipboard        = user32.NewProc("CloseClipboard")
	pEmptyClipboard        = user32.NewProc("EmptyClipboard")
	pGetClipboardData      = user32.NewProc("GetClipboardData")
	pSetClipboardData      = user32.NewProc("SetClipboardData")
	pSetProcessDpiCtx      = user32.NewProc("SetProcessDpiAwarenessContext")
	pTimeBeginPeriod       = winmm.NewProc("timeBeginPeriod")
	pGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
	pGetDpiForSystem       = user32.NewProc("GetDpiForSystem")
	pAdjustWindowRectExDpi = user32.NewProc("AdjustWindowRectExForDpi")
	pAdjustWindowRectEx    = user32.NewProc("AdjustWindowRectEx")
	pIsZoomed              = user32.NewProc("IsZoomed")
	pScreenToClient        = user32.NewProc("ScreenToClient")
	pGetSystemMetricsDpi   = user32.NewProc("GetSystemMetricsForDpi")

	pStretchDIBits = gdi32.NewProc("StretchDIBits")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	pGlobalLock       = kernel32.NewProc("GlobalLock")
	pGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	pGlobalSize       = kernel32.NewProc("GlobalSize")
	pGlobalFree       = kernel32.NewProc("GlobalFree")
	pCreateMutexW     = kernel32.NewProc("CreateMutexW")

	pShellExecuteW    = shell32.NewProc("ShellExecuteW")
	pDragQueryFileW   = shell32.NewProc("DragQueryFileW")
	pDragFinish       = shell32.NewProc("DragFinish")
	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	pGetOpenFileNameW = comdlg32.NewProc("GetOpenFileNameW")
	pGetSaveFileNameW = comdlg32.NewProc("GetSaveFileNameW")
	pDwmSetWindowAttr = dwmapi.NewProc("DwmSetWindowAttribute")
	pRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	pRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	pRegCloseKey      = advapi32.NewProc("RegCloseKey")
)

const (
	wmDestroy        = 0x0002
	wmSize           = 0x0005
	wmKillFocus      = 0x0008
	wmCancelMode     = 0x001F
	wmPaint          = 0x000F
	wmClose          = 0x0010
	wmEraseBkgnd     = 0x0014
	wmEndSession     = 0x0016
	wmSettingChange  = 0x001A
	wmSetCursor      = 0x0020
	wmGetMinMaxInfo  = 0x0024
	wmNCCalcSize     = 0x0083
	wmNCHitTest      = 0x0084
	wmNCLButtonDown  = 0x00A1
	wmKeyDown        = 0x0100
	wmChar           = 0x0102
	wmTimer          = 0x0113
	wmMouseMove      = 0x0200
	wmLButtonDown    = 0x0201
	wmLButtonUp      = 0x0202
	wmLButtonDblClk  = 0x0203
	wmRButtonDown    = 0x0204
	wmRButtonUp      = 0x0205
	wmRButtonDblClk  = 0x0206
	wmMButtonDown    = 0x0207
	wmMButtonUp      = 0x0208
	wmMButtonDblClk  = 0x0209
	wmMouseWheel     = 0x020A
	wmDropFiles      = 0x0233
	wmCopyData       = 0x004A
	wmCaptureChanged = 0x0215
	wmMouseLeave     = 0x02A3
	wmDpiChanged     = 0x02E0
	wmApp            = 0x8000
	wmTray           = wmApp + 1
	ninBalloonClick  = 0x0405

	csDblClks          = 0x0008
	wsOverlapped       = 0x00CF0000
	wsExAcceptFiles    = 0x00000010
	swShow             = 5
	swMaximize         = 3
	swMinimize         = 6
	htClient           = 1
	htCaption          = 2
	htTop              = 12
	htTopLeft          = 13
	htTopRight         = 14
	smCyFrame          = 33
	smPaddedBorder     = 92
	swpFrameChanged    = 0x0020
	swpNoMove          = 0x0002
	swpNoSize          = 0x0001
	swRestore          = 9
	srcCopy            = 0x00CC0020
	biRGB              = 0
	dibRGBColors       = 0
	idcArrow           = 32512
	idcIBeam           = 32513
	idcSizeAll         = 32646
	idcSizeWE          = 32644
	idcHand            = 32649
	imageIcon          = 1
	cfUnicodeText      = 13
	gmemMoveable       = 0x0002
	hkeyCurrentUser    = 0x80000001
	keyRead            = 0x20019
	swpNoZOrder        = 0x0004
	swpNoActivate      = 0x0010
	tmeLeave           = 0x00000002
	ofnOverwritePrompt = 0x00000002
	ofnNoChangeDir     = 0x00000008
	ofnPathMustExist   = 0x00000800
	ofnFileMustExist   = 0x00001000
	ofnExplorer        = 0x00080000
	ofnHideReadOnly    = 0x00000004
	nimAdd             = 0
	nimModify          = 1
	nimDelete          = 2
	nifMessage         = 1
	nifIcon            = 2
	nifTip             = 4
	nifInfo            = 0x10
	niifInfo           = 1
	spiGetWorkArea     = 0x0030
	timerFrame         = 1
	timerTray          = 2
)

type point struct{ x, y int32 }
type rect struct{ left, top, right, bottom int32 }

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   uintptr
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type paintStruct struct {
	hdc       uintptr
	erase     int32
	rcPaint   rect
	restore   int32
	incUpdate int32
	reserved  [32]byte
}

type bitmapInfoHeader struct {
	size          uint32
	width         int32
	height        int32
	planes        uint16
	bitCount      uint16
	compression   uint32
	sizeImage     uint32
	xPelsPerMeter int32
	yPelsPerMeter int32
	clrUsed       uint32
	clrImportant  uint32
}

type trackMouseEvent struct {
	size      uint32
	flags     uint32
	hwnd      uintptr
	hoverTime uint32
}

type openFileName struct {
	structSize    uint32
	owner         uintptr
	instance      uintptr
	filter        *uint16
	customFilter  *uint16
	maxCustFilter uint32
	filterIndex   uint32
	file          *uint16
	maxFile       uint32
	fileTitle     *uint16
	maxFileTitle  uint32
	initialDir    *uint16
	title         *uint16
	flags         uint32
	fileOffset    uint16
	fileExtension uint16
	defExt        *uint16
	custData      uintptr
	hook          uintptr
	templateName  *uint16
	reserved      uintptr
	reserved2     uint32
	flagsEx       uint32
}

type notifyIconData struct {
	size            uint32
	hwnd            uintptr
	id              uint32
	flags           uint32
	callbackMessage uint32
	icon            uintptr
	tip             [128]uint16
	state           uint32
	stateMask       uint32
	info            [256]uint16
	timeoutVersion  uint32
	infoTitle       [64]uint16
	infoFlags       uint32
	guid            [16]byte
	balloonIcon     uintptr
}

func loword(v uintptr) int { return int(v & 0xffff) }
func hiword(v uintptr) int { return int((v >> 16) & 0xffff) }
func sword(v uintptr) int  { return int(int16(v & 0xffff)) }

func u16ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func ptr(p unsafe.Pointer) uintptr { return uintptr(p) }
