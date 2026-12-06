package main

import (
	"bytes"
	"image"
	"time"
	"unsafe"
)

type previewResult struct {
	url       string
	pixels    previewPixels
	animation previewAnimation
}

var previewCache = map[string]previewPixels{}
var previewAnimations = map[string]previewAnimation{}
var animationStarts = map[string]time.Time{}
var animationVisible bool
var previewPending = map[string]bool{}
var previewDone = make(chan previewResult, 64)
var previewJobs = make(chan struct{}, 4)

func drawPreview(dc uintptr, x, y, w, h int, s string) {
	if w < 1 || h < 1 {
		return
	}
	box(dc, x, y, w, h, side, edge)
	if s == "" {
		return
	}
	if p, ok := previewCache[s]; ok {
		if a, ok := previewAnimations[s]; ok {
			animationVisible = true
			p = a.frame(time.Since(animationStarts[s]))
		}
		if p.W < 1 || p.H < 1 {
			return
		}
		ww, hh := w-2, h-2
		if ww*p.H > hh*p.W {
			ww = hh * p.W / p.H
		} else {
			hh = ww * p.H / p.W
		}
		if ww < 1 || hh < 1 {
			return
		}
		hdr := bmpHeader{Size: 40, Width: int32(p.W), Height: -int32(p.H), Planes: 1, BitCount: 32}
		call(gdi, "SetStretchBltMode", dc, 4)
		call(gdi, "StretchDIBits", dc, uintptr(x+(w-ww)/2), uintptr(y+(h-hh)/2), uintptr(ww), uintptr(hh), 0, 0, uintptr(p.W), uintptr(p.H), uintptr(unsafe.Pointer(&p.Data[0])), uintptr(unsafe.Pointer(&hdr)), 0, 0x00CC0020)
		return
	}
	if gbErr != "" || previewPending[s] {
		return
	}
	select {
	case previewJobs <- struct{}{}:
	default:
		return
	}
	previewPending[s] = true
	go func() {
		b, e := fetchPreviewBytes(s)
		var p previewPixels
		var a previewAnimation
		if e == nil {
			p, _ = previewDecode(b)
			if cfg, _, err := image.DecodeConfig(bytes.NewReader(b)); err == nil && cfg.Width*cfg.Height <= 4000000 {
				a = decodeAnimation(b)
				if len(a.Frames) == 0 && cfg.Width > 640 {
					if im, _, err := image.Decode(bytes.NewReader(b)); err == nil {
						p = imagePixels(im, 1600, 1200)
					}
				}
			}
		}
		previewDone <- previewResult{s, p, a}
		<-previewJobs
		call(user, "PostMessageW", win, 0x8004, 0, 0)
	}()
}
func receivePreview() {
	for {
		select {
		case r := <-previewDone:
			delete(previewPending, r.url)
			total := len(r.pixels.Data)
			for _, p := range previewCache {
				total += len(p.Data)
			}
			for len(previewCache) > 0 && (len(previewCache) >= 160 || total > 64<<20) {
				for k := range previewCache {
					total -= len(previewCache[k].Data)
					delete(previewCache, k)
					delete(previewAnimations, k)
					delete(animationStarts, k)
					break
				}
			}
			previewCache[r.url] = r.pixels
			if len(r.animation.Frames) > 1 {
				if len(previewAnimations) >= 4 {
					for k := range previewAnimations {
						delete(previewAnimations, k)
						delete(animationStarts, k)
						break
					}
				}
				previewAnimations[r.url] = r.animation
				animationStarts[r.url] = time.Now()
			}
		default:
			redraw()
			return
		}
	}
}
