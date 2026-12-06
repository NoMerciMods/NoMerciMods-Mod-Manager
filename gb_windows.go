package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var gbOperation bool
var gbRows []gbMod
var gbSessionCatalog gbCatalogCache
var gbSort = "Newest"
var gbPage = 1
var gbOffset int
var gbErr string
var gbBusy bool
var gbSearch string
var gbEdit uintptr
var featured []gbMod
var featureIndex int
var featureStarted bool
var featureDone = make(chan []gbMod, 1)
var gbSearchPending bool
var gbBrush uintptr
var gbEditRect rect
var gbEditVisible bool
var gbEditEnabled bool
var gbFeatureY, gbFeatureX, gbFeatureW int
var gbDetailImage int
var gbDetailOffset, gbDetailMax int
var gbHover int
var gbHoverRects []gbCardHit
var gbInstallAfterDetail bool
var gbRequestedTarget Target
var gbTransfer gbProgress
var gbTransferUpdates = make(chan gbProgress, 1)

type gbCardHit struct {
	id int
	r  rect
}

func postGBProgress(p gbProgress) {
	select {
	case <-gbTransferUpdates:
	default:
	}
	select {
	case gbTransferUpdates <- p:
	default:
	}
	call(user, "PostMessageW", win, 0x8006, 0, 0)
}
func gbAction(m gbMod) string {
	m = cachedGB(m)
	if m.Version == "" {
		if a, ok := libraryMetadataCache[fmt.Sprintf("id:%d", m.ID)]; ok && time.Since(a.at) >= 0 && time.Since(a.at) < libraryCacheTTL {
			m.Version = a.mod.Version
		}
	}
	a, _, _ := gbState(m, mods, currentGBReceipts)
	return a
}
func gbInstallButton(dc uintptr, x, y, w, h int, m gbMod, valid bool, detail bool) {
	a := gbAction(m)
	if a == "Installed" {
		box(dc, x, y, w, h, side, edge)
		centeredButtonText(dc, x, y, w, h, a, gold)
		hitAt(x, y, w, h, func() {})
		return
	}
	button(dc, x, y, w, h, a, true, valid && !gbBusy, func() {
		if freshGBFiles(m) {
			chooseGB(cachedGB(m))
		} else {
			requestGB(m, true)
		}
	})
}
func showGBError(s string) { showOperationError("Installation failed", s) }
func showOperationError(title, s string) {
	showMenu(title, []menuOption{{"Close", "", true, func() {}}})
	menuMessage = strings.TrimSpace(strings.TrimPrefix(s, "ERROR:"))
	redraw()
}
func chooseGB(m gbMod) {
	m = cachedGB(m)
	if busy || target.Mods == "" || scanErr != "" {
		message("Select a valid game installation first.")
		return
	}
	a, existing, _ := gbState(m, mods, currentGBReceipts)
	if a == "Installed" {
		return
	}
	if a == "Update" && !gbUpdateSupported(existing, platform) {
		showGBError("This installed package requires updating through its official mod loader. Nothing changed.")
		return
	}
	if m.Files == nil {
		showGBError("GameBanana did not return the download list. Try again or open Mod Page.")
		return
	}
	var opts []menuOption
	var files []gbFile
	for _, f := range m.Files {
		if availableFile(f, platform) {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		showGBError("No supported archive found (ZIP, RAR, 7z or LSMOD). Open Mod Page for other formats.")
		return
	}
	if action, _, receipt := gbState(m, mods, currentGBReceipts); action == "Update" && receipt.File != "" {
		matches := []gbFile{}
		for _, f := range files {
			v := f.Version
			if v == "" {
				v = m.Version
			}
			if strings.EqualFold(f.Name, receipt.File) && newerGB(v, receipt.Version) {
				matches = append(matches, f)
			}
		}
		if len(matches) == 1 {
			installGB(m, matches[0])
			return
		}
	}
	if len(files) == 1 {
		installGB(m, files[0])
		return
	}
	for _, f := range files {
		file := f
		opts = append(opts, menuOption{f.Name, "Download and install", true, func() { installGB(m, file) }})
	}
	showMenu("Choose mod archive", opts)
}
func requestGB(m gbMod, install bool) {
	if gbBusy || busy {
		return
	}
	gbInstallAfterDetail = install
	gbRequestedTarget = target
	viewGB(m)
}

var gbDetailRow *gbMod
var gbDetailDone = make(chan gbResult, 1)

type gbResult struct {
	rows []gbMod
	err  string
}

var gbDone = make(chan gbResult, 1)

func startGBFeatured() {
	if !featureStarted {
		featureStarted = true
		go func() {
			var rows []gbMod
			for _, id := range []int{740777, 742819, 742810} {
				m, e := gbDetail(id)
				if gbTransportFailure(e) {
					break
				}
				if e == nil && m.Name != "" {
					m.ID = id
					rows = append(rows, m)
				}
			}
			featureDone <- rows
			call(user, "PostMessageW", win, 0x8005, 0, 0)
		}()
	}
}
func loadGB() {
	if gbBusy {
		return
	}
	gbBusy = true
	gbDetailRow = nil
	gbDetailImage = 0
	gbDetailOffset = 0
	gbInfoScroll.jump(0)
	gbErr = ""
	gbRows = nil
	sort, page, q := gbSort, gbPage, gbSearch
	go func() {
		// Render the listing as soon as the feed returns. Installed versions and
		// file metadata are hydrated by the existing background metadata workers.
		r, e := gbFetchRanked(sort, page, q)
		msg := ""
		k := gbCatalogKey{sort, page, q}
		if e != nil {
			msg = gbNetworkMessage(e)
			r = nil
			if gbTransportFailure(e) {
				if cached, ok := gbSessionCatalog.get(k); ok {
					r = cached
				} else {
					r, _ = loadCatalogPage(configPath(), k, time.Now())
				}
			}
		} else {
			gbSessionCatalog.put(k, r)
			storeCatalogPage(configPath(), k, r, time.Now())
		}
		gbDone <- gbResult{r, msg}
		call(user, "PostMessageW", win, 0x8002, 0, 0)
	}()
	redraw()
}
func viewGB(m gbMod) {
	if gbBusy {
		return
	}
	gbBusy = true
	go func() {
		d, e := gbDetail(m.ID)
		if e != nil {
			gbDetailDone <- gbResult{nil, e.Error()}
		} else {
			d.ID = m.ID
			if d.Name == "" {
				d.Name = m.Name
			}
			if len(d.Media.Images) < len(m.Media.Images) {
				d.Media = m.Media
			}
			if d.Submitter.Name == "" {
				d.Submitter = m.Submitter
			}
			if d.Version == "" {
				d.Version = m.Version
			}
			gbDetailDone <- gbResult{[]gbMod{d}, ""}
		}
		call(user, "PostMessageW", win, 0x8003, 0, 0)
	}()
	redraw()
}
func installGB(m gbMod, f gbFile) {
	m = cachedGB(m)
	if busy {
		return
	}
	a, existing, receipt := gbState(m, mods, currentGBReceipts)
	if a == "Installed" {
		return
	}
	if !availableFile(f, platform) {
		showGBError("This archive format or download is not supported for the selected installation. Nothing changed.")
		return
	}
	if a == "Update" && !gbUpdateSupported(existing, platform) {
		showGBError("This installed package requires updating through its official mod loader. Nothing changed.")
		return
	}
	version := m.Version
	if f.Version != "" {
		version = f.Version
	}
	if a == "Update" && !newerGB(version, receipt.Version) {
		showGBError("The selected file does not have a verified newer version. Choose the updated archive; no files changed.")
		return
	}
	before := append([]Mod(nil), mods...)
	gbOperation = true
	t := target
	var e *entry
	if activeNightly != nil {
		a := *activeNightly
		e = &a
	}
	gbTransfer = gbProgress{Name: f.Name, Phase: "Downloading", Total: -1}
	work("Downloading "+f.Name+"...", func() (string, error) {
		d, err := os.MkdirTemp("", "nomercimods-gb-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(d)
		p, err := gbDownload(f, d, func(p gbProgress) { p.Name = f.Name; p.Phase = "Downloading"; postGBProgress(p) })
		if err != nil {
			return "", err
		}
		postGBProgress(gbProgress{Name: f.Name, Phase: "Inspecting archive", Done: 1, Total: 1})
		var variant string
		choose := func(vs []packageVariant) int {
			if a == "Update" {
				if idx := findRecordedVariant(vs, receipt.Variant); idx >= 0 {
					return idx
				}
			}
			return chooseVariant(vs)
		}
		p, cleanup, _, err := prepareVariantRecorded(p, choose, t.Platform, &variant, receipt.Variant)
		if err != nil {
			return "", err
		}
		defer cleanup()
		postGBProgress(gbProgress{Name: f.Name, Phase: "Installing", Done: 1, Total: 1})
		var installed Mod
		if e != nil {
			if a == "Update" {
				err = updateLocalGB(*e, p, existing, version)
			} else {
				err = importArchiveVersion(*e, p, version)
			}
			if err != nil {
				return "", err
			}
			after, er := managedMods(*e)
			if er != nil {
				return "Installed, but mod rescan failed: " + er.Error(), nil
			}
			if a == "Update" {
				installed = existing
			} else {
				installed, err = newGBMod(before, after)
			}
		} else {
			var replace *Mod
			if a == "Update" {
				replace = &existing
			}
			name, er := t.install(p, replace)
			if er != nil {
				return "", er
			}
			installed.Rel = name
		}
		if err != nil || installed.Rel == "" {
			return "Installed, but GameBanana identity could not be recorded; verify in My Mods.", nil
		}
		v := version
		if v == "" && a == "Update" {
			v = receipt.Version
		}
		if err = saveGBReceipt(t.Mods, gbReceipt{ID: m.ID, Version: v, Rel: installed.Rel, File: f.Name, Variant: variant}); err != nil {
			return "Installed, but could not save GameBanana record: " + err.Error(), nil
		}
		return "Installed: " + m.Name, nil
	})
}
func searchGB() {
	if gbEdit == 0 || busy {
		return
	}
	b := make([]uint16, 512)
	call(user, "GetWindowTextW", gbEdit, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	q := strings.TrimSpace(syscall.UTF16ToString(b))
	if q == gbSearch {
		return
	}
	gbSearch = q
	gbPage = 1
	if gbBusy {
		gbSearchPending = true
		return
	}
	loadGB()
}
func drawGBTransfer(dc uintptr, x, y, w int) {
	p := gbTransfer
	if p.Name == "" || !busy {
		return
	}
	label := p.Phase + " — " + p.Name
	textAt(dc, x, y, w, 23, 14, label, gold, true)
	box(dc, x, y+25, w, 19, side, edge)
	fill := 0
	if p.Total > 0 {
		fill = (w - 4) * p.percent() / 100
	}
	if fill > 0 {
		rectFill(dc, rc(x+2, y+27, fill, 15), gold)
	}
	info := gbSize(p.Done) + " downloaded (total size unavailable)"
	if p.Total > 0 {
		info = fmt.Sprintf("%d%%   •   %s / %s", p.percent(), gbSize(p.Done), gbSize(p.Total))
	}
	if p.Rate > 0 {
		info += "   •   " + gbSize(int64(p.Rate)) + "/s"
	}
	if p.Phase == "Installing" {
		info = "Download complete — installing into selected profile..."
	}
	textAt(dc, x, y+46, w, 22, 13, info, muted, false)
}
func wrappedGB(dc uintptr, x, y, w int, s string, draw bool) int {
	if s == "" || w < 10 {
		return 0
	}
	r := rc(x, y, w, 0)
	old := call(gdi, "SelectObject", dc, font(15, false))
	call(gdi, "SetBkMode", dc, 1)
	call(gdi, "SetTextColor", dc, white)
	flags := uintptr(0x10 | 0x800) // DT_WORDBREAK | DT_NOPREFIX
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x400)
	height := int(r.B - r.T)
	if draw {
		r = rc(x, y, w, height)
		call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags)
	}
	call(gdi, "SelectObject", dc, old)
	return height
}
func drawGBDetail(dc uintptr, x, y, cw, bottom int, valid bool) {
	m := *gbDetailRow
	button(dc, x, y, 92, 32, "Back", false, true, backFromGBDetail)
	button(dc, x+cw-124, y, 124, 32, "Mod Page ↗", false, true, func() { openPath(fmt.Sprintf("https://gamebanana.com/mods/%d", m.ID)) })
	gbInstallButton(dc, x+cw-244, y, 112, 32, m, valid, true)
	y += 44
	textAt(dc, x, y, cw, 36, 22, m.Name, gold, true)
	y += 38
	meta := m.Submitter.Name
	if m.Version != "" {
		meta += "  •  Version " + m.Version
	}
	if meta != "" {
		textAt(dc, x, y, cw, 23, 14, meta, muted, false)
		y += 28
	}
	end := bottom - 12
	if end <= y {
		return
	}
	w := cw - 22
	if busy && gbTransfer.Name != "" {
		drawGBTransfer(dc, x, end-76, w)
		end -= 84
	}
	if end <= y {
		return
	}
	imgs := m.galleryURLs()
	desc := m.descriptionText()

	mainH := w * 9 / 16
	if mainH > 340 {
		mainH = 340
	}
	if mainH < 100 {
		mainH = 100
	}
	smallW := (w - 10) / 2
	smallH := smallW * 9 / 16
	if smallH > 220 {
		smallH = 220
	}
	total := 0
	if desc != "" {
		total = 35 + wrappedGB(dc, x, 0, w-20, desc, false) + 22
	}
	if len(imgs) > 0 {
		total += mainH + 12 + ((len(imgs)-1+1)/2)*(smallH+10)
	}
	gbInfoScroll.resize(total, end-y)
	gbDetailMax = gbInfoScroll.Max
	gbDetailOffset = gbInfoScroll.Pos
	saved := call(gdi, "SaveDC", dc)
	call(gdi, "IntersectClipRect", dc, uintptr(x), uintptr(y), uintptr(x+w), uintptr(end))
	yy := y - gbDetailOffset
	if len(imgs) > 0 {
		if yy+mainH > y && yy < end {
			drawPreview(dc, x, yy, w, mainH, imgs[0])
			if !busy {
				first := len(hits)
				hitAt(x, yy, w, mainH, func() { openGallery(m.originalGalleryURLs(), 0) })
				clipRowHits(first, y, end)
			}
		}
		yy += mainH + 12
	}
	if desc != "" {
		heading(dc, x, yy, w, 30, 22, "Description")
		yy += 35
		yy += wrappedGB(dc, x+5, yy, w-20, desc, true) + 22
	}
	for i := 1; i < len(imgs); i++ {
		px := x + ((i-1)%2)*(smallW+10)
		py := yy + ((i-1)/2)*(smallH+10)
		if py+smallH > y && py < end {
			drawPreview(dc, px, py, smallW, smallH, imgs[i])
			if !busy {
				idx := i
				first := len(hits)
				hitAt(px, py, smallW, smallH, func() { openGallery(m.originalGalleryURLs(), idx) })
				clipRowHits(first, y, end)
			}
		}
	}

	call(gdi, "RestoreDC", dc, saved)
	drawScrollbar(dc, x+w+9, y, end-y, total, &gbInfoScroll)
}
func drawGameBanana(dc uintptr, x, y, cw, bottom int, valid bool) {
	gbHoverRects = nil
	var cursor point
	call(user, "GetCursorPos", uintptr(unsafe.Pointer(&cursor)))
	call(user, "ScreenToClient", win, uintptr(unsafe.Pointer(&cursor)))
	inside := func(x, y, w, h int) bool {
		return int(cursor.X) >= x && int(cursor.X) < x+w && int(cursor.Y) >= y && int(cursor.Y) < y+h
	}
	gbHover = 0
	if gbDetailRow == nil {
		heading(dc, x, y, cw-175, 34, 25, "Discover Mods")
		button(dc, x+cw-165, y, 165, 34, "Open GameBanana", false, true, func() { openPath("https://gamebanana.com/mods/games/26242") })
		y += 46
	}
	if gbEdit == 0 {
		gbEdit = call(user, "CreateWindowExW", 0x200, uintptr(unsafe.Pointer(u("EDIT"))), uintptr(unsafe.Pointer(u(gbSearch))), 0x40010080, 0, 0, 0, 0, win, 500, 0, 0)
		call(user, "SendMessageW", gbEdit, 0x30, font(15, false), 1)
	}
	setGBEdit(x, y, cw-100, 32, len(menuOptions) == 0 && gbDetailRow == nil)

	if gbDetailRow == nil {
		button(dc, x+cw-90, y, 90, 32, "Clear", false, true, func() {
			gbSearch = ""
			call(user, "SetWindowTextW", gbEdit, uintptr(unsafe.Pointer(u(""))))
			gbPage = 1
			if gbBusy {
				gbSearchPending = true
			} else {
				loadGB()
			}
		})
		y += 42
	}
	if gbDetailRow != nil {
		drawGBDetail(dc, x, y, cw, bottom, valid)
		return
	}

	sorts := []string{"Newest", "MostLiked", "MostDownloaded", "MostViewed"}
	labels := []string{"Newest", "Most Liked", "Most Downloaded", "Most Viewed"}
	bw := (cw - 18) / 4
	for i, s := range sorts {
		s := s
		button(dc, x+i*(bw+6), y, bw, 32, labels[i], gbSort == s, !gbBusy, func() { gbSort = s; gbPage = 1; loadGB() })
	}
	y += 42
	gbFeatureY = 0
	if gbSearch == "" && len(featured) > 0 && gbErr == "" {
		m := featured[featureIndex%len(featured)]
		gbFeatureY = y
		gbFeatureX = x
		gbFeatureW = cw
		featureColor := rgb(41, 57, 39)
		if inside(x, y, cw, 54) && !busy && len(menuOptions) == 0 {
			featureColor = rgb(62, 78, 44)
			gbHover = m.ID
		}
		box(dc, x, y, cw, 54, featureColor, gold)
		gbHoverRects = append(gbHoverRects, gbCardHit{m.ID, rc(x, y, cw, 54)})
		if !busy && !gbBusy {
			hitAt(x, y, cw, 54, func() { requestGB(m, false) })
		}
		drawPreview(dc, x+7, y+5, 78, 44, m.thumbnail(false))
		textAt(dc, x+96, y+3, cw-245, 20, 12, "FEATURED BY NOMERCIMODS", gold, true)
		textAt(dc, x+96, y+22, cw-245, 27, 16, m.Name, white, true)
		gbInstallButton(dc, x+cw-153, y+10, 110, 34, m, valid, false)
		button(dc, x+cw-36, y+10, 29, 34, "›", false, true, func() { featureIndex++; redraw() })
		y += 62
	}
	if !gbBusy && gbErr != "" {
		textAt(dc, x, y, cw, 28, 16, gbErr, gold, true)
		if len(gbRows) == 0 {
			textAt(dc, x, y+30, cw, 24, 14, "Check the connection or security notification; retry when ready.", muted, false)
			button(dc, x, y+65, 110, 32, "Retry", false, true, loadGB)
			return
		}
		textAt(dc, x, y+30, cw-120, 24, 14, "Showing previously loaded results. Downloads require a live connection.", muted, false)
		button(dc, x+cw-110, y+24, 110, 32, "Retry", false, true, loadGB)
		y += 65
	}
	if gbBusy && len(gbRows) == 0 {
		textAt(dc, x, y, cw, 40, 16, "Loading GameBanana...", gold, true)
		return
	}

	end := bottom - 45
	if busy && gbTransfer.Name != "" {
		drawGBTransfer(dc, x, end-76, cw-22)
		end -= 84
	}
	if end <= y {
		return
	}
	cw -= 22
	content := max(0, len(gbRows)*99-8)
	gbListScroll.resize(content, end-y)
	gbOffset = gbListScroll.Pos
	saved := call(gdi, "SaveDC", dc)
	call(gdi, "IntersectClipRect", dc, uintptr(x), uintptr(y), uintptr(x+cw), uintptr(end))
	for i, m := range gbRows {
		yy := y + i*99 - gbOffset
		if yy+91 <= y || yy >= end {
			continue
		}
		m := m
		bgc, bd := panel, edge
		if inside(x, yy, cw, 91) && int(cursor.Y) >= y && int(cursor.Y) < end && len(menuOptions) == 0 && !busy {
			gbHover = m.ID
			bgc = rgb(62, 78, 44)
			bd = gold
		}
		box(dc, x, yy, cw, 91, bgc, bd)
		top, bot := yy, yy+91
		if top < y {
			top = y
		}
		if bot > end {
			bot = end
		}
		if bot > top {
			gbHoverRects = append(gbHoverRects, gbCardHit{m.ID, rc(x, top, cw, bot-top)})
			if !busy && !gbBusy && gbErr == "" {
				hitAt(x, top, cw, bot-top, func() { requestGB(m, false) })
			}
		}

		drawPreview(dc, x+9, yy+7, 134, 76, m.thumbnail(false))
		textAt(dc, x+155, yy+5, cw-395, 30, 18, m.Name, white, true)
		textAt(dc, x+155, yy+32, cw-395, 22, 13, m.Submitter.Name, muted, false)
		textAt(dc, x+155, yy+55, cw-395, 22, 13, cachedGB(m).statsLabel(), gold, false)
		before := len(hits)
		if !valid && !busy {
			hitAt(x+cw-226, yy+28, 100, 32, func() { message("Select a valid game installation first.") })
		}
		gbInstallButton(dc, x+cw-226, yy+28, 100, 32, m, valid && gbErr == "", false)
		button(dc, x+cw-120, yy+28, 112, 32, "Mod Page ↗", false, true, func() { openPath(fmt.Sprintf("https://gamebanana.com/mods/%d", m.ID)) })
		for k := before; k < len(hits); k++ {
			if hits[k].r.T < int32(y) {
				hits[k].r.T = int32(y)
			}
			if hits[k].r.B > int32(end) {
				hits[k].r.B = int32(end)
			}
		}
	}
	call(gdi, "RestoreDC", dc, saved)
	drawScrollbar(dc, x+cw+9, y, end-y, content, &gbListScroll)
	button(dc, x, bottom-38, 95, 32, "Previous", false, gbPage > 1, func() { gbPage--; loadGB() })
	textAt(dc, x+105, bottom-38, 100, 32, 14, fmt.Sprintf("Page %d", gbPage), muted, false)
	button(dc, x+210, bottom-38, 95, 32, "Next Page", false, len(gbRows) == 20, func() { gbPage++; loadGB() })
}

func hideGBEdit() {
	if gbEdit != 0 && gbEditVisible {
		call(user, "ShowWindow", gbEdit, 0)
		gbEditVisible = false
	}
}
func setGBEdit(x, y, w, h int, visible bool) {
	if gbEdit == 0 {
		return
	}
	if !visible {
		hideGBEdit()
		return
	}
	r := rc(x, y, w, h)
	if r != gbEditRect {
		call(user, "MoveWindow", gbEdit, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
		gbEditRect = r
	}
	if !gbEditVisible {
		call(user, "ShowWindow", gbEdit, 5)
		gbEditVisible = true
	}
	if gbEditEnabled != !busy {
		if busy {
			call(user, "EnableWindow", gbEdit, 0)
		} else {
			call(user, "EnableWindow", gbEdit, 1)
		}
		gbEditEnabled = !busy
	}
}
