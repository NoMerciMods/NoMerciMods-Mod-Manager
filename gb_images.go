package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	imgdraw "image/draw"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"strings"
	"time"
)

type gbImage struct {
	Base   string `json:"_sBaseUrl"`
	File   string `json:"_sFile"`
	Small  string `json:"_sFile220"`
	Medium string `json:"_sFile530"`
}

func (i gbImage) location(large bool) string {
	f := i.Small
	if large {
		f = i.Medium
	}
	if f == "" || strings.HasSuffix(strings.ToLower(i.File), ".gif") {
		f = i.File
	}
	if f == "" || !safeZipPart(f) {
		return ""
	}
	u, e := url.Parse(i.Base)
	if e != nil || u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "images.gamebanana.com") || u.User != nil {
		return ""
	}
	return strings.TrimRight(i.Base, "/") + "/" + url.PathEscape(f)
}
func (m gbMod) thumbnail(large bool) string {
	for _, i := range m.Media.Images {
		if s := i.location(large); s != "" {
			return s
		}
	}
	return ""
}

type previewPixels struct {
	W, H int
	Data []byte
}

func previewDecode(data []byte) (previewPixels, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return previewPixels{}, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 8192 || cfg.Height > 8192 || int64(cfg.Width)*int64(cfg.Height) > 16000000 {
		return previewPixels{}, fmt.Errorf("image dimensions too large")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return previewPixels{}, err
	}
	return imagePixels(img, 640, 480), nil
}
func imagePixels(img image.Image, maxW, maxH int) previewPixels {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w > maxW || h > maxH {
		if w*maxH > h*maxW {
			h = h * maxW / w
			w = maxW
		} else {
			w = w * maxH / h
			h = maxH
		}
		if w < 1 {
			w = 1
		}
		if h < 1 {
			h = 1
		}
	}
	out := previewPixels{w, h, make([]byte, w*h*4)}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := color.NRGBAModel.Convert(img.At(b.Min.X+x*b.Dx()/w, b.Min.Y+y*b.Dy()/h)).(color.NRGBA)
			k := (y*w + x) * 4
			out.Data[k] = p.B
			out.Data[k+1] = p.G
			out.Data[k+2] = p.R
			out.Data[k+3] = 255
		}
	}
	return out
}
func fetchPreview(s string) (previewPixels, error) {
	b, e := fetchPreviewBytes(s)
	if e != nil {
		return previewPixels{}, e
	}
	return previewDecode(b)
}
func fetchPreviewBytes(s string) ([]byte, error) {
	u, e := url.Parse(s)
	if e != nil || u.Scheme != "https" || u.Hostname() != "images.gamebanana.com" {
		return nil, fmt.Errorf("invalid image URL")
	}
	r, e := gbRequest(gbClient, s, gbMetadataTimeout)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 || r.Request.URL.Hostname() != "images.gamebanana.com" {
		return nil, fmt.Errorf("image not available")
	}
	b, e := io.ReadAll(io.LimitReader(r.Body, 8<<20+1))
	if e != nil || len(b) > 8<<20 {
		return nil, fmt.Errorf("image too large or unreadable")
	}
	return b, nil
}

func (m gbMod) galleryURLs() []string {
	var result []string
	seen := map[string]bool{}
	for _, im := range m.Media.Images {
		s := im.location(true)
		if s == "" {
			continue
		}
		if !seen[s] {
			seen[s] = true
			result = append(result, s)
		}
	}
	return result
}

// Reject excessive logical canvas/frame count before GIF decoding allocates frames.
func boundedGIF(b []byte) bool {
	if len(b) < 13 || (!bytes.HasPrefix(b, []byte("GIF87a")) && !bytes.HasPrefix(b, []byte("GIF89a"))) {
		return false
	}
	w, h := int(binary.LittleEndian.Uint16(b[6:8])), int(binary.LittleEndian.Uint16(b[8:10]))
	if w < 1 || h < 1 || w*h > 4000000 {
		return false
	}
	p := 13
	if b[10]&128 != 0 {
		p += 3 * (1 << ((b[10] & 7) + 1))
	}
	frames := 0
	pixels := 0
	blocks := func() bool {
		for p < len(b) {
			n := int(b[p])
			p++
			if n == 0 {
				return true
			}
			p += n
		}
		return false
	}
	for p < len(b) {
		tag := b[p]
		p++
		switch tag {
		case 0x3b:
			return frames > 1
		case 0x21:
			if p >= len(b) {
				return false
			}
			p++
			if !blocks() {
				return false
			}
		case 0x2c:
			if p+9 > len(b) {
				return false
			}
			fw, fh := int(binary.LittleEndian.Uint16(b[p+4:p+6])), int(binary.LittleEndian.Uint16(b[p+6:p+8]))
			if fw < 1 || fh < 1 || fw*fh > 4000000 {
				return false
			}
			pixels += fw * fh
			frames++
			if frames > 100 || pixels > 24000000 {
				return false
			}
			flags := b[p+8]
			p += 9
			if flags&128 != 0 {
				p += 3 * (1 << ((flags & 7) + 1))
			}
			p++
			if !blocks() {
				return false
			}
		default:
			return false
		}
	}
	return false
}

type previewAnimation struct {
	Frames   []previewPixels
	Delays   []time.Duration
	Duration time.Duration
	Loop     int
}

func decodeAnimation(b []byte) previewAnimation {
	if !boundedGIF(b) {
		return previewAnimation{}
	}
	g, e := gif.DecodeAll(bytes.NewReader(b))
	if e != nil {
		return previewAnimation{}
	}
	canvas := image.NewRGBA(image.Rect(0, 0, g.Config.Width, g.Config.Height))
	var a previewAnimation
	a.Loop = g.LoopCount
	// Limit cached animation memory to roughly 12 MB per image.
	limitW, limitH := 320, 240
	if len(g.Image) > 40 {
		limitW, limitH = 200, 150
	}
	for i, f := range g.Image {
		var before *image.RGBA
		d := byte(0)
		if i < len(g.Disposal) {
			d = g.Disposal[i]
		}
		if d == gif.DisposalPrevious {
			before = image.NewRGBA(canvas.Bounds())
			imgdraw.Draw(before, before.Bounds(), canvas, image.Point{}, imgdraw.Src)
		}
		imgdraw.Draw(canvas, f.Bounds(), f, f.Bounds().Min, imgdraw.Over)
		a.Frames = append(a.Frames, imagePixels(canvas, limitW, limitH))
		delay := 100 * time.Millisecond
		if i < len(g.Delay) {
			delay = time.Duration(g.Delay[i]) * 10 * time.Millisecond
			if delay < 30*time.Millisecond {
				delay = 100 * time.Millisecond
			}
		}
		a.Delays = append(a.Delays, delay)
		a.Duration += delay
		if d == gif.DisposalBackground {
			imgdraw.Draw(canvas, f.Bounds(), image.Transparent, image.Point{}, imgdraw.Src)
		} else if before != nil {
			canvas = before
		}
	}
	return a
}
func (a previewAnimation) frame(elapsed time.Duration) previewPixels {
	if len(a.Frames) == 0 || a.Duration <= 0 {
		return previewPixels{}
	}
	if a.Loop < 0 && elapsed >= a.Duration || a.Loop > 0 && elapsed/a.Duration > time.Duration(a.Loop) {
		return a.Frames[len(a.Frames)-1]
	}
	elapsed %= a.Duration
	for i, d := range a.Delays {
		if elapsed < d {
			return a.Frames[i]
		}
		elapsed -= d
	}
	return a.Frames[0]
}
func (m gbMod) originalGalleryURLs() []string {
	var out []string
	seen := map[string]bool{}
	for _, im := range m.Media.Images {
		preview := im.location(true)
		if preview == "" || seen[preview] {
			continue
		}
		seen[preview] = true
		im.Medium = im.File
		s := im.location(true)
		if s == "" {
			s = preview
		}
		out = append(out, s)
	}
	return out
}
