package main

import "fmt"

var gallery []string
var galleryIndex int

func openGallery(images []string, i int) {
	if len(images) == 0 || i < 0 || i >= len(images) {
		return
	}
	gallery = append([]string(nil), images...)
	galleryIndex = i
	hideGBEdit()
	redraw()
}
func closeGallery() { gallery = nil; redraw() }
func moveGallery(d int) {
	if len(gallery) > 0 {
		galleryIndex = (galleryIndex + d + len(gallery)) % len(gallery)
		redraw()
	}
}
func drawGallery(dc uintptr, w, h int) {
	if len(gallery) == 0 {
		return
	}
	hits = nil
	activeScroll = nil
	scrollBar.state = nil
	rectFill(dc, rc(0, 0, w, h), bg)
	heading(dc, 24, 12, w-160, 42, 25, fmt.Sprintf("Image %d of %d", galleryIndex+1, len(gallery)))
	button(dc, w-112, 16, 88, 34, "Close", false, true, closeGallery)
	drawPreview(dc, 24, 64, w-48, h-126, gallery[galleryIndex])
	button(dc, 24, h-50, 110, 34, "Previous", false, len(gallery) > 1, func() { moveGallery(-1) })
	button(dc, w-134, h-50, 110, 34, "Next", false, len(gallery) > 1, func() { moveGallery(1) })
	button(dc, (w-180)/2, h-50, 180, 34, "Open original ↗", false, true, func() { openPath(gallery[galleryIndex]) })
}
