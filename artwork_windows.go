package main

import (
	_ "embed"
	"unsafe"
)

//go:embed logo.bgr
var logoPixels []byte

type bmpHeader struct {
	Size                   uint32
	Width, Height          int32
	Planes, BitCount       uint16
	Compression, ImageSize uint32
	XPels, YPels           int32
	ClrUsed, ClrImportant  uint32
}

func drawLogo(dc uintptr, x, y int) {
	h := bmpHeader{Size: 40, Width: 176, Height: -176, Planes: 1, BitCount: 24}
	call(gdi, "StretchDIBits", dc, uintptr(x), uintptr(y), 176, 176, 0, 0, 176, 176, uintptr(unsafe.Pointer(&logoPixels[0])), uintptr(unsafe.Pointer(&h)), 0, 0x00CC0020)
}

//go:embed banner.bgr
var bannerPixels []byte

func drawBanner(dc uintptr, x, y, w, h int) {
	if w <= 0 || h <= 0 {
		return
	}
	b := bmpHeader{Size: 40, Width: 1280, Height: -360, Planes: 1, BitCount: 24}
	call(gdi, "SetStretchBltMode", dc, 4)
	call(gdi, "StretchDIBits", dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, 1280, 360, uintptr(unsafe.Pointer(&bannerPixels[0])), uintptr(unsafe.Pointer(&b)), 0, 0x00CC0020)
}
