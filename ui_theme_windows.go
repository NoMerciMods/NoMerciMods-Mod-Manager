package main

import (
	"fmt"
	"image"
	"image/color"
	"unsafe"
)

type themeKey struct {
	w, h  int
	kind  themeKind
	hover bool
}

var themeCache = map[themeKey]image.Image{}

func drawTheme(dc uintptr, x, y, w, h int, kind themeKind, hover bool) {
	if w < 2 || h < 2 {
		return
	}
	k := themeKey{w, h, kind, hover}
	im := themeCache[k]
	if im == nil {
		if len(themeCache) > 28 {
			for _, old := range themeCache {
				b := old.Bounds()
				delete(saveSpriteCache, saveSpriteKey{old, b.Dx(), b.Dy()})
			}
			themeCache = map[themeKey]image.Image{}
		}
		im = themeSurface(w, h, kind, hover)
		themeCache[k] = im
	}
	paintSaveSprite(dc, x, y, w, h, im)
}
func drawStatusBadge(dc uintptr, x, y, w, h int, state string, fg uintptr) {
	if state == "ENABLED" {
		drawTheme(dc, x, y, w, h, themeBadge, false)
		badgeLabel(dc, x, y, w, h, state)
		return
	}
	box(dc, x, y, w, h, side, edge)
	centeredButtonText(dc, x, y, w, h, state, fg)
}
func startupWindowBounds() (int, int, int, int) {
	var p point
	call(user, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
	packed := uintptr(uint64(uint32(p.X)) | uint64(uint32(p.Y))<<32)
	monitor := call(user, "MonitorFromPoint", packed, 2)
	var mi struct {
		Size          uint32
		Monitor, Work rect
		Flags         uint32
	}
	mi.Size = uint32(unsafe.Sizeof(mi))
	if monitor != 0 && call(user, "GetMonitorInfoW", monitor, uintptr(unsafe.Pointer(&mi))) != 0 {
		return centeredWindow(int(mi.Work.L), int(mi.Work.T), int(mi.Work.R), int(mi.Work.B), homeStartupWidth, homeStartupHeight)
	}
	var r rect
	if call(user, "SystemParametersInfoW", 0x0030, 0, uintptr(unsafe.Pointer(&r)), 0) != 0 {
		return centeredWindow(int(r.L), int(r.T), int(r.R), int(r.B), homeStartupWidth, homeStartupHeight)
	}
	return centeredWindow(0, 0, int(call(user, "GetSystemMetrics", 0)), int(call(user, "GetSystemMetrics", 1)), homeStartupWidth, homeStartupHeight)
}
func decorativeRule(dc uintptr, x, y, w int) {
	if w > 0 {
		rectFill(dc, rc(x, y, w, 1), edge)
	}
}

// Preserve the existing action colors while giving them a restrained metallic finish.
func actionSurface(dc uintptr, x, y, w, h int, c, b uintptr) {
	// Native rounded base and inset vertical lighting; clip to rounded interior.
	box(dc, x, y, w, h, c, b)
	if w < 12 || h < 12 {
		return
	}
	saved := call(gdi, "SaveDC", dc)
	if saved == 0 {
		return
	}
	defer call(gdi, "RestoreDC", dc, saved)
	rgn := call(gdi, "CreateRoundRectRgn", uintptr(x+1), uintptr(y+1), uintptr(x+w-1), uintptr(y+h-1), 8, 8)
	if rgn == 0 {
		return
	}
	call(gdi, "ExtSelectClipRgn", dc, rgn, 1)
	call(gdi, "DeleteObject", rgn)
	base := themeRGB(uint8(c), uint8(c>>8), uint8(c>>16))
	for j := 1; j < h-1; j++ {
		t := float64(j) / float64(h-1)
		var shade color.NRGBA
		if t < .42 {
			shade = themeMix(base, themeRGB(255, 241, 192), .23*(1-t/.42))
		} else {
			shade = themeMix(base, themeRGB(0, 0, 0), .15*(t-.42)/.58)
		}
		rectFill(dc, rc(x+1, y+j, w-2, 1), rgb(uint32(shade.R), uint32(shade.G), uint32(shade.B)))
	}
}

func navLabel(dc uintptr, x, y, w, h int, s string, active bool) {
	size := 16
	key := fmt.Sprintf("Georgia/%d", size)
	f := fontCache[key]
	if f == 0 {
		f = call(gdi, "CreateFontW", uintptr(-size), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u("Georgia"))))
		fontCache[key] = f
	}
	old := call(gdi, "SelectObject", dc, f)
	defer call(gdi, "SelectObject", dc, old)
	call(gdi, "SetBkMode", dc, 1)
	r := rc(x, y+1, w, h)
	call(gdi, "SetTextColor", dc, rgb(66, 39, 10))
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x1|0x20|0x4|0x8000|0x800)
	r = rc(x, y, w, h)
	fg := white
	if active {
		fg = rgb(255, 249, 223)
	}
	call(gdi, "SetTextColor", dc, fg)
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x1|0x20|0x4|0x8000|0x800)
}

// Native antialiased label, centered independently of the badge artwork.
func badgeLabel(dc uintptr, x, y, w, h int, label string) {
	size := 14
	if h >= 25 {
		size = 15
	}
	key := fmt.Sprintf("status/%d", size)
	f := fontCache[key]
	if f == 0 {
		f = call(gdi, "CreateFontW", uintptr(-size), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(u("Segoe UI"))))
		fontCache[key] = f
	}
	old := call(gdi, "SelectObject", dc, f)
	defer call(gdi, "SelectObject", dc, old)
	call(gdi, "SetBkMode", dc, 1)
	call(gdi, "SetTextColor", dc, rgb(48, 27, 5))
	r := rc(x, y, w, h)
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(label))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x1|0x4|0x20|0x8000|0x800)
}
