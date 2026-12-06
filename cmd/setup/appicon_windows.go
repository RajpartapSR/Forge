package main

import "unsafe"

// The icon follows the Windows appearance. Forge.exe carries five icons: the default one that Explorer shows (it
// suits any background), one tuned for dark taskbars and title bars, one for light ones, and two single-color
// versions for the High Contrast themes. The window and the notification pick the one that matches the settings, and
// change it as soon as the settings change.
const (
	iconDefault = 1
	iconOnDark  = 2
	iconOnLight = 3
	iconHCWhite = 4 // white mark, for High Contrast themes with a dark window color
	iconHCBlack = 5 // black mark, for High Contrast themes with a light window color

	wmSetIcon       = 0x0080
	wmSysColorChang = 0x0015
	wmThemeChanged  = 0x031A
	lrShared        = 0x8000
	spiGetHighCont  = 0x0042
	colorWindow     = 5
)

var (
	pSendMessageW = user32.NewProc("SendMessageW")
	pGetSysColor  = user32.NewProc("GetSysColor")
)

type highContrast struct {
	size, flags uint32
	scheme      *uint16
}

func highContrastOn() bool {
	hc := highContrast{size: uint32(unsafe.Sizeof(highContrast{}))}
	r, _, _ := pSystemParametersInfoW.Call(spiGetHighCont, uintptr(hc.size), ptr(unsafe.Pointer(&hc)), 0)
	return r != 0 && hc.flags&1 != 0
}

// systemTaskbarDark reads "Choose your default Windows mode"; known is false when the setting is missing.
func systemTaskbarDark() (dark, known bool) {
	var key uintptr
	sub := u16ptr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	if r, _, _ := pRegOpenKeyExW.Call(hkeyCurrentUser, ptr(unsafe.Pointer(sub)), 0, keyRead, ptr(unsafe.Pointer(&key))); r != 0 {
		return false, false
	}
	defer pRegCloseKey.Call(key)
	var val, typ uint32
	size := uint32(4)
	if r, _, _ := pRegQueryValueExW.Call(key, ptr(unsafe.Pointer(u16ptr("SystemUsesLightTheme"))), 0,
		ptr(unsafe.Pointer(&typ)), ptr(unsafe.Pointer(&val)), ptr(unsafe.Pointer(&size))); r != 0 {
		return false, false
	}
	return val == 0, true
}

// iconResource is the icon that suits the Windows settings right now.
func iconResource() uintptr {
	if highContrastOn() {
		c, _, _ := pGetSysColor.Call(colorWindow)
		r, g, b := c&0xff, c>>8&0xff, c>>16&0xff
		if (r*299+g*587+b*114)/1000 < 128 {
			return iconHCWhite
		}
		return iconHCBlack
	}
	if dark, ok := systemTaskbarDark(); ok {
		if dark {
			return iconOnDark
		}
		return iconOnLight
	}
	return iconDefault
}

// loadAppIcon loads one of the icons at the size Windows wants for a big (taskbar, Alt+Tab) or small (title bar,
// tray) icon. Shared icons belong to the system, so changing icons again and again leaks nothing.
func loadAppIcon(inst, id uintptr, small bool) uintptr {
	w, h := 11, 12
	if small {
		w, h = 49, 50
	}
	ic, _, _ := pLoadImageW.Call(inst, id, imageIcon, uintptr(sysMetric(w)), uintptr(sysMetric(h)), lrShared)
	return ic
}

// setWindowIcons gives the window the icons for the current settings.
func setWindowIcons(hwnd, inst uintptr) {
	id := iconResource()
	if big := loadAppIcon(inst, id, false); big != 0 {
		pSendMessageW.Call(hwnd, wmSetIcon, 1, big)
	}
	if small := loadAppIcon(inst, id, true); small != 0 {
		pSendMessageW.Call(hwnd, wmSetIcon, 0, small)
	}
}
