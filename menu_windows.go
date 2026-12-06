package main

// A painted selector shares the existing UI message loop. No TrackPopupMenu,
// nested popup callback, native menu IDs, or mutable index into detection results.
type menuOption struct {
	label, detail string
	enabled       bool
	action        func()
}

var menuOptions []menuOption
var menuTitle string
var menuMessage string
var menuOffset int
var welcomeMenu bool

func showMenu(title string, opts []menuOption) {
	hits = nil
	welcomeMenu = false
	menuTitle = title
	menuMessage = ""
	scrollEnd()
	menuOptions = append([]menuOption(nil), opts...)
	menuOffset = 0
	redraw()
}
func closeMenu() {
	if welcomeMenu {
		welcomeMenu = false
		setupSeen = true
		saveConfig()
	}
	a := variantAnswer
	variantAnswer = nil
	menuOptions = nil
	menuMessage = ""
	menuOffset = 0
	hits = nil
	redraw()
	if a != nil {
		a <- -1
	}
}
func drawMenu(dc uintptr, w, h int) {
	if len(menuOptions) == 0 {
		return
	}
	hoverOverlay = true
	defer func() { hoverOverlay = false }()
	hits = nil // the overlay is modal; no background clicks leak through
	activeScroll = nil
	scrollBar.state = nil
	if welcomeMenu {
		drawWelcome(dc, w, h)
		return
	}
	if menuTitle == "Remove mod?" && len(menuOptions) == 2 {
		mw, mh := min(520, w-60), 190
		x, y := (w-mw)/2, (h-mh)/2
		box(dc, x, y, mw, mh, panel, gold)
		heading(dc, x+22, y+17, mw-44, 38, 26, "Remove Mod")
		textAt(dc, x+22, y+61, mw-44, 26, 15, "Are you sure you want to remove this mod?", white, false)
		textAt(dc, x+22, y+91, mw-44, 26, 16, menuOptions[0].detail, white, true)
		a := menuOptions[0].action
		button(dc, x+22, y+137, (mw-56)/2, 35, "Cancel", false, true, closeMenu)
		coloredAction(dc, x+34+(mw-56)/2, y+137, (mw-56)/2, 35, "Remove", rgb(92, 43, 38), rgb(164, 90, 76), white, true, func() {
			closeMenu()
			if a != nil {
				a()
			}
		})
		return
	}
	if (menuTitle == "Permanently delete this save?" || menuTitle == "Delete game?") && len(menuOptions) == 2 {
		mw, mh := min(480, w-60), 190
		x, y := (w-mw)/2, (h-mh)/2
		box(dc, x, y, mw, mh, panel, gold)
		if menuTitle == "Delete game?" {
			heading(dc, x+22, y+17, mw-44, 38, 26, "Delete game?")
			textAt(dc, x+22, y+62, mw-44, 26, 15, menuOptions[0].detail, white, true)
			textAt(dc, x+22, y+86, mw-44, 22, 15, "This will permanently delete the game and its saves.", white, false)
			textAt(dc, x+22, y+109, mw-44, 20, 15, "This cannot be undone.", muted, false)
		} else {
			heading(dc, x+22, y+17, mw-44, 38, 26, "Delete save?")
			textAt(dc, x+22, y+62, mw-44, 26, 15, "This permanently deletes the save.", white, false)
			textAt(dc, x+22, y+86, mw-44, 26, 15, "This cannot be undone.", muted, false)
		}
		a := menuOptions[0].action
		saveDeleteButton(dc, x+22, y+137, (mw-56)/2, 35, true, func() {
			closeMenu()
			if a != nil {
				a()
			}
		})
		button(dc, x+34+(mw-56)/2, y+137, (mw-56)/2, 35, "Cancel", false, true, closeMenu)
		return
	}
	if menuMessage != "" {
		drawErrorPanel(dc, w, h)
		return
	}
	hitAt(0, 0, w, h, closeMenu)
	mw := w - 270
	if mw > 830 {
		mw = 830
	}
	if mw < 400 {
		mw = 400
	}
	x := (w-mw)/2 + 45
	rows := (h - 180) / 58
	if rows > 8 {
		rows = 8
	}
	if rows < 1 {
		rows = 1
	}
	if rows > len(menuOptions) {
		rows = len(menuOptions)
	}
	start, end := menuBounds(len(menuOptions), rows, menuOffset)
	menuOffset = start
	mh := 110 + rows*58
	y := (h - mh) / 2
	box(dc, x, y, mw, mh, panel, gold)
	hitAt(x, y, mw, mh, func() {})
	heading(dc, x+18, y+12, mw-95, 34, 23, menuTitle)
	button(dc, x+mw-75, y+14, 58, 30, "Close", false, true, closeMenu)
	for i := start; i < end; i++ {
		o := menuOptions[i]
		yy := y + 56 + (i-start)*58
		bgc := side
		fg := white
		if !o.enabled {
			fg = muted
		}
		bgc, border := hoverPalette(dc, x+14, yy, mw-28, 52, o.enabled && (!busy || variantAnswer != nil), bgc, edge)
		box(dc, x+14, yy, mw-28, 52, bgc, border)
		textAt(dc, x+26, yy+3, mw-52, 23, 16, o.label, fg, true)
		textAt(dc, x+26, yy+25, mw-52, 20, 12, o.detail, muted, false)
		if o.enabled {
			hitAt(x+14, yy, mw-28, 52, func() {
				fn := o.action
				if variantAnswer != nil {
					if fn != nil {
						fn()
					}
					return
				}
				closeMenu()
				if fn != nil {
					fn()
				}
			})
		}
	}
	if len(menuOptions) > rows {
		button(dc, x+14, y+mh-42, 86, 28, "Previous", false, start > 0, func() { menuOffset -= rows; redraw() })
		button(dc, x+108, y+mh-42, 86, 28, "Next", false, end < len(menuOptions), func() { menuOffset += rows; redraw() })
	}
	// Keep the dialog background from closing when a blank portion is clicked.
	// The background catch-all is first; specific options above take priority.
}

func drawErrorPanel(dc uintptr, w, h int) {
	mw := min(650, w-90)
	x := (w - mw) / 2
	textW := mw - 64
	full := wrappedGB(dc, 0, 0, textW, menuMessage, false)
	view := min(max(52, full), h-210)
	mh := view + 146
	y := (h - mh) / 2
	box(dc, x+4, y+6, mw, mh, bg, bg)
	box(dc, x, y, mw, mh, panel, gold)
	heading(dc, x+24, y+14, mw-48, 38, 25, menuTitle)
	rectFill(dc, rc(x+24, y+60, mw-48, 1), edge)
	menuOffset = bound(menuOffset, 0, max(0, full-view))
	saved := call(gdi, "SaveDC", dc)
	call(gdi, "IntersectClipRect", dc, uintptr(x+24), uintptr(y+74), uintptr(x+mw-24), uintptr(y+74+view))
	wrappedGB(dc, x+24, y+74-menuOffset, textW, menuMessage, true)
	call(gdi, "RestoreDC", dc, saved)
	if full > view {
		thumb, top := thumbMetrics(view, full, menuOffset)
		box(dc, x+mw-26, y+74, 8, view, side, edge)
		box(dc, x+mw-26, y+74+top, 8, thumb, gold, gold)
	}
	button(dc, x+mw-128, y+mh-50, 104, 34, "Close", true, true, closeMenu)
}
