package main

import (
	"image"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var saveAlphaDLL = syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", "msimg32.dll"))

type saveSpriteKey struct {
	im   image.Image
	w, h int
}

var saveSpriteCache = map[saveSpriteKey][]byte{}

func paintSaveSprite(dc uintptr, x, y, w, h int, im image.Image) {
	if im == nil || w < 1 || h < 1 {
		return
	}
	key := saveSpriteKey{im, w, h}
	pix := saveSpriteCache[key]
	if pix == nil {
		pix = saveSpritePixels(im, w, h)
		if len(saveSpriteCache) > 256 {
			saveSpriteCache = map[saveSpriteKey][]byte{}
		}
		saveSpriteCache[key] = pix
	}
	if len(pix) == 0 {
		return
	}
	hdr := bmpHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	bmp := call(gdi, "CreateDIBSection", dc, uintptr(unsafe.Pointer(&hdr)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 {
		return
	}
	defer call(gdi, "DeleteObject", bmp)
	if bits == nil {
		return
	}
	copy(unsafe.Slice((*byte)(bits), len(pix)), pix)
	mem := call(gdi, "CreateCompatibleDC", dc)
	if mem == 0 {
		return
	}
	defer call(gdi, "DeleteDC", mem)
	old := call(gdi, "SelectObject", mem, bmp)
	if old == 0 || old == ^uintptr(0) {
		return
	}
	defer call(gdi, "SelectObject", mem, old)
	// AC_SRC_OVER | SourceConstantAlpha=255 | AC_SRC_ALPHA
	call(saveAlphaDLL, "AlphaBlend", dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), mem, 0, 0, uintptr(w), uintptr(h), 0x01ff0000)
}
