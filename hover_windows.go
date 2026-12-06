package main

import "unsafe"

var hoverOverlay bool

func hitIndexAt(p point) int {
	for i := len(hits) - 1; i >= 0; i-- {
		r := hits[i].r
		if p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B {
			return i + 1
		}
	}
	return 0
}
func hoverControl(dc uintptr, x, y, w, h int, enabled bool) bool {
	if !enabled || !saveMouseInside || scrollDragging || (!hoverOverlay && (len(menuOptions) > 0 || (page == "Home" && gameDropdown))) {
		return false
	}
	p := saveMousePos
	return p.X >= int32(x) && p.X < int32(x+w) && p.Y >= int32(y) && p.Y < int32(y+h) && call(gdi, "PtVisible", dc, uintptr(p.X), uintptr(p.Y)) != 0
}
func hoverPalette(dc uintptr, x, y, w, h int, enabled bool, fill, border uintptr) (uintptr, uintptr) {
	if hoverControl(dc, x, y, w, h, enabled) {
		return hoverColor(fill, rgb(255, 237, 191), 17), hoverColor(border, rgb(255, 239, 191), 55)
	}
	return fill, border
}
func pointerMove(h uintptr, p point) {
	wasInside := saveMouseInside
	old := 0
	if wasInside {
		old = hitIndexAt(saveMousePos)
	}
	if !wasInside {
		t := saveMouseTrack{Flags: 2, Window: h}
		t.Size = uint32(unsafe.Sizeof(t))
		call(user, "TrackMouseEvent", uintptr(unsafe.Pointer(&t)))
	}
	saveMouseInside = true
	saveMousePos = p
	if !wasInside || old != hitIndexAt(p) {
		redraw()
	}
}
func pointerLeave() {
	saveMouseInside = false
	saveHover = 0
	gbHover = 0
	libraryHover = ""
	redraw()
}
