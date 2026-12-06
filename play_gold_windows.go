package main

import "unsafe"

var goldPlayPixels = func() []byte {
	pixels := make([]byte, playGoldW*playGoldH*3)
	goldButtonPixels(pixels)
	return pixels
}()

var goldPlayHoverPixels = func() []byte {
	pixels := append([]byte(nil), goldPlayPixels...)
	for i := 0; i < len(pixels); i += 3 {
		if pixels[i] == 20 && pixels[i+1] == 33 && pixels[i+2] == 23 {
			continue
		}
		c := rgb(uint32(pixels[i+2]), uint32(pixels[i+1]), uint32(pixels[i]))
		c = hoverColor(c, rgb(255, 235, 170), 18)
		pixels[i], pixels[i+1], pixels[i+2] = byte(c>>16), byte(c>>8), byte(c)
	}
	return pixels
}()

func drawPlayButton(dc uintptr, x, y, w, h int, enabled bool) {
	if !enabled || busy {
		button(dc, x, y, w, h, "Play Game", true, false, launch)
		return
	}
	pixels := goldPlayPixels
	if hoverControl(dc, x, y, w, h, true) {
		pixels = goldPlayHoverPixels
	}
	info := bmpHeader{Size: 40, Width: playGoldW, Height: -playGoldH, Planes: 1, BitCount: 24}
	call(gdi, "SetStretchBltMode", dc, 4)
	call(gdi, "StretchDIBits", dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, playGoldW, playGoldH, uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&info)), 0, 0x00CC0020)
	centeredButtonText(dc, x, y+1, w, h, "Play Game", rgb(74, 43, 9))
	centeredButtonText(dc, x, y, w, h, "Play Game", rgb(255, 247, 217))
	hitAt(x, y, w, h, launch)
}
