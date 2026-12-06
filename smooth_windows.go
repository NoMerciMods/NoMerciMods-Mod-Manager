package main

var gbListScroll, gbInfoScroll, homeScroll, libraryScroll pixelScroll
var activeScroll *pixelScroll
var scrollBar struct {
	x, y, h, thumb, top int
	state               *pixelScroll
}
var scrollDragging bool
var scrollDragOffset int

func drawScrollbar(dc uintptr, x, y, h, content int, s *pixelScroll) {
	activeScroll = s
	if s.Max <= 0 || h <= 0 {
		return
	}
	thumb, top := thumbMetrics(h, content, s.Pos)
	box(dc, x, y, 10, h, side, edge)
	box(dc, x, y+top, 10, thumb, gold, gold)
	scrollBar.x = x
	scrollBar.y = y
	scrollBar.h = h
	scrollBar.thumb = thumb
	scrollBar.top = top
	scrollBar.state = s
}
func scrollStart(h uintptr, x, y int) bool {
	b := scrollBar
	if b.state == nil || b.h <= 0 || x < b.x-3 || x > b.x+13 || y < b.y || y >= b.y+b.h {
		return false
	}
	if y >= b.y+b.top && y < b.y+b.top+b.thumb {
		scrollDragOffset = y - b.y - b.top
	} else {
		scrollDragOffset = b.thumb / 2
	}
	scrollDragging = true
	call(user, "SetCapture", h)
	scrollMove(y)
	return true
}
func scrollMove(y int) {
	b := scrollBar
	if b.state == nil || b.h <= b.thumb {
		return
	}
	b.state.jump((y - b.y - scrollDragOffset) * b.state.Max / (b.h - b.thumb))
	redraw()
}
func scrollEnd() {
	if scrollDragging {
		scrollDragging = false
		call(user, "ReleaseCapture")
	}
}
func animateScroll(h uintptr) {
	if activeScroll == nil {
		call(user, "KillTimer", h, 504)
		return
	}
	changed := activeScroll.tick()
	if !changed || activeScroll.Pos == activeScroll.Goal {
		call(user, "KillTimer", h, 504)
	}
	if changed {
		redraw()
	}
}
