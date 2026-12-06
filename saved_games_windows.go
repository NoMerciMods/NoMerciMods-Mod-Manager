package main

import (
	"fmt"
	"image"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var saveBrowse *entry
var saveRows []saveSlot
var saveError string
var saveOffset int
var saveEditing bool
var saveEditName string
var saveEditAction func(string) error
var saveProfileOffset int
var saveScroll pixelScroll
var profilePreview = map[string][]saveSlot{}
var gameDropdown bool
var gameDropdownOffset int
var saveHoverRects []rect
var saveHover int
var saveMouseInside bool
var saveMousePos point

type saveMouseTrack struct {
	Size, Flags uint32
	Window      uintptr
	HoverTime   uint32
}

func saveHoverAt(p point) int {
	for i, r := range saveHoverRects {
		if p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B {
			return i + 1
		}
	}
	return 0
}
func saveMouseMove(p point) {
	if page != "Saved Games" {
		return
	}
	n := 0
	if !busy && len(menuOptions) == 0 {
		n = saveHoverAt(p)
	}
	if n != saveHover {
		saveHover = n
		redraw()
	}
}
func saveHoverRow(x, y, w, h, top, bottom int) bool {
	t, b, visible := visibleSpan(y, h, top, bottom)
	if !visible {
		return false
	}
	r := rc(x, t, w, b-t)
	saveHoverRects = append(saveHoverRects, r)
	p := saveMousePos
	hover := saveMouseInside && !busy && len(menuOptions) == 0 && p.X >= r.L && p.X < r.R && p.Y >= r.T && p.Y < r.B
	if hover {
		saveHover = len(saveHoverRects)
	}
	return hover
}

func resetSaveBrowser() {
	saveBrowse = nil
	saveHoverRects = nil
	saveHover = 0
	saveScroll.jump(0)
	profilePreview = map[string][]saveSlot{}
	saveRows = nil
	saveError = ""
	saveOffset = 0
	saveProfileOffset = 0
	saveEditing = false
	saveEditAction = nil
	hideLibraryEdit()
}
func openSaveProfile(e entry) { saveBrowse = &e; refreshSaveRows(); redraw() }
func refreshSaveRows() {
	saveScroll.jump(0)
	saveOffset = 0
	saveError = ""
	saveRows = nil
	if saveBrowse != nil {
		var err error
		saveRows, err = listSaveSlots(*saveBrowse)
		if err != nil {
			saveError = err.Error()
		}
	}
}
func chooseGameProfile() { gameDropdown = !gameDropdown; gameDropdownOffset = 0; redraw() }
func drawGameDropdown(dc uintptr, x, y, w, bottom int) {
	if !gameDropdown || activeNightly == nil || busy || len(menuOptions) > 0 {
		return
	}
	es := saveProfileEntries(*activeNightly)
	if len(es) == 0 {
		return
	}
	rows := min(len(es), max(1, (bottom-y-8)/32))
	gameDropdownOffset = bound(gameDropdownOffset, 0, max(0, len(es)-rows))
	// Block click-through; selection rows are registered after the dismissal hit.
	hits = nil
	hoverOverlay = true
	defer func() { hoverOverlay = false }()
	hitAt(0, 0, 30000, 30000, func() { gameDropdown = false; redraw() })
	box(dc, x, y, w, rows*32+2, panel, gold)
	for j := 0; j < rows; j++ {
		q := es[j+gameDropdownOffset]
		yy := y + 1 + j*32
		label := q.Profile.Name
		c := side
		if sameEntry(q, selectedGame(*activeNightly)) {
			c = rgb(38, 68, 43)
		}
		c, b := hoverPalette(dc, x+1, yy, w-2, 32, true, c, edge)
		box(dc, x+1, yy, w-2, 32, c, b)
		textAt(dc, x+10, yy, w-20, 32, 14, label, white, true)
		hitAt(x, yy, w, 32, func() { gameDropdown = false; activateSaveProfile(q); redraw() })
	}
}
func activateSaveProfile(e entry) bool {
	base, err := physicalGame(e)
	if err == nil {
		err = switchSingleGame(base, e.Profile.ID)
	}
	if err != nil {
		showOperationError("Game profile", err.Error())
		return false
	}
	setPhysicalNightly(base)
	profilePreview = map[string][]saveSlot{}
	return true
}

func beginSaveEdit(name string, fn func(string) error) {
	saveEditing = true
	saveEditName = name
	saveEditAction = fn
	redraw()
}
func beginNewSave(e entry) {
	beginSaveEdit("New adventure", func(name string) error {

		if err := initSingleGames(e); err != nil {
			return err
		}
		flags, err := snapshotFlags(e)
		if err != nil {
			return err
		}
		q, err := createSaveProfile(e, name)
		if err != nil {
			return err
		}
		if err = storeFlags(e, q.Profile.ID, flags); err != nil {
			return err
		}
		updateSaveInstallationEntries(q)
		profilePreview = map[string][]saveSlot{}
		if !activateSaveProfile(q) {
			return fmt.Errorf("Game created but could not be selected")
		}
		openSaveProfile(q)
		return nil
	})
}
func finishSaveEdit() {
	var buf [512]uint16
	call(user, "GetWindowTextW", libraryEdit, uintptr(unsafe.Pointer(&buf[0])), 512)
	name := strings.TrimSpace(syscall.UTF16ToString(buf[:]))
	if !validSaveName(name) {
		showOperationError("Name", "Enter a name of 1–64 characters.")
		return
	}
	fn := saveEditAction
	saveEditing = false
	saveEditAction = nil
	hideLibraryEdit()
	if fn != nil {
		if err := fn(name); err != nil {
			showOperationError("Saved Games", err.Error())
		}
	}
	redraw()
}
func renameGameProfile(e entry) {
	profilePreview = map[string][]saveSlot{}
	beginSaveEdit(e.Profile.Name, func(name string) error {
		if err := renameSavedGame(e, nil, name); err != nil {
			return err
		}
		if activeNightly != nil && sameEntry(e, selectedGame(*activeNightly)) {
			if e.Profile.ID == "default" {
				activeNightly.Profile.Name = name
			}
			saveConfig()
		}
		q := *e.Profile
		q.Name = name
		e.Profile = &q
		updateSaveInstallationEntries(e)
		openSaveProfile(e)
		return nil
	})
}
func renameGameSlot(e entry, s saveSlot) {
	beginSaveEdit(s.Name, func(name string) error {
		if err := renameSavedGame(e, &s, name); err != nil {
			return err
		}
		refreshSaveRows()
		return nil
	})
}
func exportGame(e entry, s *saveSlot) {
	if err := gameClosed(); err != nil {
		showOperationError("Export saves", err.Error())
		return
	}
	folder := pickFolder()
	if folder == "" {
		return
	}
	label := e.Profile.ID
	if s != nil {
		label += "-" + s.Slot
	}
	dest := filepath.Join(folder, "Ocarina-of-Time-"+label+"-"+time.Now().Format("20060102-150405.000")+".zip")
	work("Exporting committed saves…", func() (string, error) {
		err := exportSavedGame(e, s, dest)
		if err == nil {
			managerDiagnostic("Saved Games: export complete")
		}
		return "Saved games exported to " + dest, err
	})
}

// Draw native save screenshots edge-to-edge, center cropped, never stretched.
var saveBitmapCache = map[image.Image][]byte{}

func paintSaveBitmap(dc uintptr, x, y, w, h int, im image.Image, cover bool) {
	if im == nil || w <= 0 || h <= 0 {
		return
	}
	b := im.Bounds()
	iw, ih := b.Dx(), b.Dy()
	if iw < 1 || ih < 1 {
		return
	}
	sx, sy, sw, sh := 0, 0, iw, ih
	if cover {
		if iw*h > ih*w {
			sw = ih * w / h
			sx = (iw - sw) / 2
		} else {
			sh = iw * h / w
			sy = (ih - sh) / 2
		}
	}
	if sw < 1 || sh < 1 {
		return
	}
	pix := saveBitmapCache[im]
	if cover {
		pix = nil
	}
	if pix == nil {
		pix = make([]byte, sw*sh*4)
		for yy := 0; yy < sh; yy++ {
			for xx := 0; xx < sw; xx++ {
				r, g, bl, _ := im.At(b.Min.X+sx+xx, b.Min.Y+sy+yy).RGBA()
				i := (yy*sw + xx) * 4
				pix[i] = byte(bl >> 8)
				pix[i+1] = byte(g >> 8)
				pix[i+2] = byte(r >> 8)
			}
		}
		if !cover {
			if len(saveBitmapCache) > 160 {
				saveBitmapCache = map[image.Image][]byte{}
			}
			saveBitmapCache[im] = pix
		}
	}

	hdr := bmpHeader{Size: 40, Width: int32(sw), Height: -int32(sh), Planes: 1, BitCount: 32}
	call(gdi, "SetStretchBltMode", dc, 4)
	call(gdi, "StretchDIBits", dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, uintptr(sw), uintptr(sh), uintptr(unsafe.Pointer(&pix[0])), uintptr(unsafe.Pointer(&hdr)), 0, 0x00CC0020)
}
func paintSaveThumbnail(dc uintptr, x, y, w, h int, im image.Image) {
	box(dc, x, y, w, h, side, rgb(217, 171, 79))
	if im == nil {
		centeredPlain(dc, x, y, w, h, 13, "No screenshot", muted)
		return
	}
	saved := call(gdi, "SaveDC", dc)
	if saved != 0 {
		region := call(gdi, "CreateRoundRectRgn", uintptr(x+2), uintptr(y+2), uintptr(x+w-2), uintptr(y+h-2), 7, 7)
		if region != 0 {
			call(gdi, "ExtSelectClipRgn", dc, region, 1)
			call(gdi, "DeleteObject", region)
		}
	}
	paintSaveBitmap(dc, x+2, y+2, w-4, h-4, im, true)
	if saved != 0 {
		call(gdi, "RestoreDC", dc, saved)
	}
}
func confirmDeleteGameProfile(e entry) {
	if activeNightly == nil || busy {
		return
	}
	if err := gameClosed(); err != nil {
		showOperationError("Delete game", "Close the game before deleting a profile.")
		return
	}
	showMenu("Delete game?", []menuOption{{"Delete", e.Profile.Name, true, func() {
		dest, err := deleteGameProfile(e)
		// A failed deletion may still have completed a safe switch; refresh the UI.
		if activeNightly != nil {
			setPhysicalNightly(*activeNightly)
		}
		if err != nil {
			profilePreview = map[string][]saveSlot{}
			showOperationError("Delete game", err.Error())
			return
		}
		managerDiagnostic("Game permanently deleted: " + dest)
		// Keep native default in detection/configuration, not in the game selector.
		if e.Profile.ID != "default" {
			remaining := installations[:0]
			for _, v := range installations {
				if v.Profile == nil || v.Profile.ID != e.Profile.ID || key(v.Build.DataRoot) != key(e.Build.DataRoot) {
					remaining = append(remaining, v)
				}
			}
			installations = remaining
		}
		if activeNightly != nil {
			updateSaveInstallationEntries(selectedGame(*activeNightly))
		}
		resetSaveBrowser()
		redraw()
	}}, {"Cancel", "", true, func() {}}})
}

// Gold save panel with clipped corners, actual screenshot, hearts and quest markers.
func savePolygon(dc uintptr, pts []point, fill, border uintptr) {
	brush := call(gdi, "CreateSolidBrush", fill)
	pen := call(gdi, "CreatePen", 0, 1, border)
	ob := call(gdi, "SelectObject", dc, brush)
	op := call(gdi, "SelectObject", dc, pen)
	call(gdi, "Polygon", dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
	call(gdi, "SelectObject", dc, op)
	call(gdi, "SelectObject", dc, ob)
	call(gdi, "DeleteObject", pen)
	call(gdi, "DeleteObject", brush)
}
func saveCardBackground(dc uintptr, x, y, w, h int, hovered bool) {
	kind := themeSave
	if hovered {
		kind = themeSaveHover
	}
	drawTheme(dc, x, y, w, h, kind, false)
}
func saveHeartRow(dc uintptr, x, y, w int, s saveStats) {
	if !s.HasHealth {
		return
	}
	n := int((s.MaxHealth + 3) / 4)
	cols := min(10, max(1, w/saveIconSize))
	for i := 0; i < n; i++ {
		name := "heart"
		remaining := int(s.Health) - i*4
		if remaining <= 0 {
			name = "heart_empty"
		} else if remaining < 4 {
			name = fmt.Sprintf("heart_%d", remaining)
		}
		xx, yy := x+i%cols*saveIconSize, y+i/cols*saveIconSize
		paintSaveSprite(dc, xx, yy, saveIconSize, saveIconSize, saveArt(name))
	}
}
func drawSaveCard(dc uintptr, x, y, w, h int, title string, s saveSlot, hasSave, profile, hovered bool) {
	saveCardBackground(dc, x, y, w, h, hovered)
	iw, tw, qw, heartCols, cols := saveCardColumns(w)
	paintSaveThumbnail(dc, x+10, y+10, iw, h-20, s.Picture)
	tx := x + iw + 20
	right := x + w - 119

	ink := rgb(255, 247, 219)
	soft := rgb(255, 225, 165)
	if !hasSave {
		textAt(dc, tx, y+18, tw, 32, 24, title, ink, true)
		textAt(dc, tx, y+56, tw, 22, 15, "New game", soft, false)
		return
	}
	if art := questArtwork(s.Stats.Quest); qw > 0 && art != nil {
		aw := qw - 4
		ah := aw * art.Bounds().Dy() / art.Bounds().Dx()
		paintSaveSprite(dc, right-qw, y+(h-ah)/2, aw, ah, art)
	}
	stamp := s.Date.Local().Format("01/02/2006  3:04 PM")
	if s.Kind != "" {
		stamp += "  •  " + s.Kind
	}
	textAt(dc, tx, y+10, tw, 20, 13, stamp, soft, false)
	scene := prettySaveScene(s.Scene)
	name := title
	if !profile && strings.HasPrefix(title, "Save ") && scene != "" {
		name = scene
	}
	textAt(dc, tx, y+31, tw, 30, 24, name, ink, true)
	sub := ""
	if profile {
		sub = scene
	} else if name == title {
		sub = scene
	}
	if sub != "" && sub != name {
		textAt(dc, tx, y+60, tw, 18, 12, sub, soft, false)
	}
	saveHeartRow(dc, tx, y+77, tw, s.Stats)
	vals := saveIconValues(s.Stats)
	cell := tw / cols
	start := y + 77 + ((20+heartCols-1)/heartCols)*saveIconSize

	for i, v := range vals {
		xx, yy := tx+(i%cols)*cell, start+(i/cols)*saveIconSize
		paintSaveSprite(dc, xx, yy, saveIconSize, saveIconSize, saveArt(v.Icon))
		textAt(dc, xx+saveIconSize+3, yy, cell-saveIconSize-5, saveIconSize, 12, v.Value, ink, true)
	}
}
func drawSavedGames(dc uintptr, x, y, cw, bottom int) {
	if activeNightly == nil {
		drawPortableSavedGames(dc, x, y, cw, bottom)
		return
	}
	base := *activeNightly
	end := bottom - 8
	if saveEditing {
		end = bottom - 74
	}
	start := y + 48
	if saveBrowse == nil {
		heading(dc, x, y, cw-280, 36, 25, "Saved Games")
		button(dc, x+cw-140, y, 140, 32, "New Game", true, true, func() { beginNewSave(base) })
		es := saveProfileEntries(base)
		rowH := saveCardHeight(cw-20) + 8
		content := len(es) * rowH
		saveScroll.resize(content, end-start)
		saved := call(gdi, "SaveDC", dc)
		call(gdi, "IntersectClipRect", dc, uintptr(x), uintptr(start), uintptr(x+cw-16), uintptr(end))
		for j, q := range es {
			yy := start + j*rowH - saveScroll.Pos
			if yy+rowH <= start || yy >= end {
				continue
			}
			first := len(hits)
			ww := cw - 20
			hitAt(x, yy, ww, rowH-8, func() { openSaveProfile(q) })
			rows, ok := profilePreview[q.Profile.Directory]
			if !ok {
				rows, _ = listSaveSlots(q)
				if len(rows) > 1 {
					rows = []saveSlot{rows[0]}
				}
				profilePreview[q.Profile.Directory] = rows
			}
			var latest saveSlot
			if len(rows) > 0 {
				latest = rows[0]
			}
			drawSaveCard(dc, x, yy, ww, rowH-8, q.Profile.Name, latest, len(rows) > 0, true, saveHoverRow(x, yy, ww, rowH-8, start, end))
			button(dc, x+ww-106, yy+12, 96, 30, "Rename", false, true, func() { renameGameProfile(q) })
			button(dc, x+ww-106, yy+48, 96, 30, "Export all", false, len(rows) > 0, func() { exportGame(q, nil) })
			saveDeleteButton(dc, x+ww-106, yy+84, 96, 32, true, func() { confirmDeleteGameProfile(q) })
			clipRowHits(first, start, end)
		}
		call(gdi, "RestoreDC", dc, saved)
		drawScrollbar(dc, x+cw-12, start, end-start, content, &saveScroll)
	} else {
		e := *saveBrowse
		heading(dc, x, y, cw, 36, 25, e.Profile.Name)
		button(dc, x, y+44, 128, 34, "Back", true, true, func() { resetSaveBrowser(); redraw() })
		start = y + 88
		rowH := saveCardHeight(cw-20) + 8
		content := len(saveRows) * rowH
		saveScroll.resize(content, end-start)
		if saveError != "" {
			textAt(dc, x, start, cw, 44, 14, saveError, red, false)
		} else if len(saveRows) == 0 {
			textAt(dc, x, start, cw, 44, 15, "No saves yet", muted, false)
		}
		saved := call(gdi, "SaveDC", dc)
		call(gdi, "IntersectClipRect", dc, uintptr(x), uintptr(start), uintptr(x+cw-16), uintptr(end))
		for j, s := range saveRows {
			yy := start + j*rowH - saveScroll.Pos
			if yy+rowH <= start || yy >= end {
				continue
			}
			first := len(hits)
			ww := cw - 20
			drawSaveCard(dc, x, yy, ww, rowH-8, s.Name, s, true, false, saveHoverRow(x, yy, ww, rowH-8, start, end))
			button(dc, x+ww-106, yy+18, 96, 34, "Rename", false, true, func() { renameGameSlot(e, s) })
			button(dc, x+ww-106, yy+70, 96, 34, "Export ZIP", false, true, func() { exportGame(e, &s) })
			saveDeleteButton(dc, x+ww-106, yy+122, 96, 34, true, func() { confirmDeleteSave(e, s) })
			clipRowHits(first, start, end)
		}
		call(gdi, "RestoreDC", dc, saved)
		drawScrollbar(dc, x+cw-12, start, end-start, content, &saveScroll)
	}
	if saveEditing && !busy && len(menuOptions) == 0 {
		box(dc, x, bottom-64, cw, 54, panel, gold)
		textAt(dc, x+9, bottom-57, 74, 39, 14, "Name", gold, true)
		setLibraryEdit(x+78, bottom-55, cw-288, 32, saveEditName, "")
		button(dc, x+cw-199, bottom-55, 90, 32, "Save", true, true, finishSaveEdit)
		button(dc, x+cw-101, bottom-55, 90, 32, "Cancel", false, true, func() { saveEditing = false; saveEditAction = nil; hideLibraryEdit(); redraw() })
	} else {
		hideLibraryEdit()
	}
}

func updateSaveInstallationEntries(e entry) {
	found := false
	for i := range installations {
		if sameEntry(installations[i], e) {
			installations[i] = e
			found = true
		}
	}
	if !found {
		installations = append(installations, e)
	}
}

func confirmDeleteSave(e entry, s saveSlot) {
	if err := gameClosed(); err != nil {
		showOperationError("Delete save", err.Error())
		return
	}
	showMenu("Permanently delete this save?", []menuOption{
		{"Delete " + s.Name, "This cannot be undone.", true, func() {
			if err := deleteSavedSlot(e, s); err != nil {
				refreshSaveRows()
				showOperationError("Delete save", err.Error())
				return
			}
			profilePreview = map[string][]saveSlot{}
			refreshSaveRows()
			redraw()
		}}, {"Cancel", "", true, func() {}},
	})
}

func saveDeleteButton(dc uintptr, x, y, w, h int, enabled bool, fn func()) {
	if !enabled || busy {
		button(dc, x, y, w, h, "Delete", false, false, fn)
		return
	}
	c, b := hoverPalette(dc, x, y, w, h, true, rgb(111, 36, 24), rgb(218, 124, 60))
	box(dc, x, y, w, h, c, b)
	centeredButtonText(dc, x, y, w, h, "Delete", white)
	hitAt(x, y, w, h, fn)
}
