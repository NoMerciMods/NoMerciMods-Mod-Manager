package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var libraryAliases map[string]string
var libraryEdit uintptr
var libraryEditRect rect
var libraryEditVisible bool
var libraryQuery, renameRel, renameText string
var libraryEditSync bool

func libraryDisplay(m Mod) string {
	if a := libraryAliases[m.Rel]; a != "" {
		return a
	}
	if remote, ok := libraryRemote(m); ok && remote.Name != "" && currentGBReceipts[m.Rel].ID > 0 && remote.Name != m.Name {
		return remote.Name
	}
	return m.Name
}
func libraryVersion(m Mod) string {
	if r := currentGBReceipts[m.Rel]; r.Version != "" {
		return r.Version
	}
	return m.Version
}
func hideLibraryEdit() {
	if libraryEditVisible {
		call(user, "ShowWindow", libraryEdit, 0)
		libraryEditVisible = false
	}
}
func setLibraryEdit(x, y, w, h int, value, hint string) {
	if libraryEdit == 0 {
		libraryEditSync = true
		libraryEdit = call(user, "CreateWindowExW", 0, uintptr(unsafe.Pointer(u("EDIT"))), 0, 0x40010080|1, 0, 0, 0, 0, win, 506, 0, 0)
		call(user, "SendMessageW", libraryEdit, 0x30, font(15, false), 1)
		libraryEditSync = false
	}
	if libraryEdit == 0 {
		return
	}
	r := rc(x, y, w, h)
	if r != libraryEditRect {
		call(user, "MoveWindow", libraryEdit, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 1)
		libraryEditRect = r
	}
	libraryEditSync = true
	var b [512]uint16
	call(user, "GetWindowTextW", libraryEdit, uintptr(unsafe.Pointer(&b[0])), 512)
	if syscall.UTF16ToString(b[:]) != value {
		call(user, "SetWindowTextW", libraryEdit, uintptr(unsafe.Pointer(u(value))))
	}
	call(user, "SendMessageW", libraryEdit, 0x1501, 1, uintptr(unsafe.Pointer(u(hint))))
	libraryEditSync = false
	if !libraryEditVisible {
		call(user, "ShowWindow", libraryEdit, 5)
		libraryEditVisible = true
	}
	if busy {
		call(user, "EnableWindow", libraryEdit, 0)
	} else {
		call(user, "EnableWindow", libraryEdit, 1)
	}
}
func libraryEditChanged() {
	if page == "Saved Games" && saveEditing && !libraryEditSync {
		var b [512]uint16
		call(user, "GetWindowTextW", libraryEdit, uintptr(unsafe.Pointer(&b[0])), 512)
		saveEditName = syscall.UTF16ToString(b[:])
		return
	}
	if libraryEditSync || page != "My Mods" && page != "Load Order" {
		return
	}
	var b [512]uint16
	call(user, "GetWindowTextW", libraryEdit, uintptr(unsafe.Pointer(&b[0])), 512)
	s := syscall.UTF16ToString(b[:])
	if renameRel != "" {
		renameText = s
	} else {
		libraryQuery = s
		libraryScroll.jump(0)
	}
	redraw()
}
func cancelLibraryRename() { renameRel = ""; renameText = "" }
func coloredAction(dc uintptr, x, y, w, h int, label string, c, b, fg uintptr, on bool, fn func()) {
	if !on || busy {
		if c == gold {
			fg = rgb(87, 71, 39)
		} else {
			fg = muted
		}
	} else {
		hitAt(x, y, w, h, fn)
	}
	c, b = hoverPalette(dc, x, y, w, h, on && !busy, c, b)
	actionSurface(dc, x, y, w, h, c, b)
	centeredButtonText(dc, x, y, w, h, label, fg)
}
func libraryToggle(m Mod, on bool) {
	if m.Enabled == on {
		return
	}
	toggleRow(m)
}
func bulkToggle(on bool) {
	t := target
	ms := append([]Mod(nil), mods...)
	n := activeNightly
	work("", func() (string, error) {
		count := 0
		for _, m := range ms {
			if !m.Managed || m.Enabled == on {
				continue
			}
			var err error
			if n != nil {
				err = managedAction(*n, m, map[bool]string{true: "enable", false: "disable"}[on])
			} else {
				err = t.toggle(m)
			}
			if err != nil {
				return "", fmt.Errorf("Changed %d mods; %s: %w", count, m.Name, err)
			}
			count++
		}
		return fmt.Sprintf("Changed %d mods.", count), nil
	})
}
func moveLibrary(m Mod, delta int) {
	t := target
	n := activeNightly
	ms := append([]Mod(nil), mods...)
	_, i, ok := current()
	if !ok {
		return
	}
	work("", func() (string, error) {
		if n != nil {
			return "Load order saved.", reorderNightly(*n, m.Rel, delta)
		}
		return "Load order saved.", t.reorder(ms, i, delta)
	})
}
func removeLibrary(m Mod) {
	if busy || !m.Managed {
		return
	}
	t := target
	n := activeNightly
	showMenu("Remove mod?", []menuOption{{"Remove", libraryDisplay(m), true, func() {
		work("Removing mod...", func() (string, error) {
			if n != nil {
				return "Longshot mod removed.", managedAction(*n, m, "remove")
			}
			_, err := t.archive(m)
			return "Removed to backup: " + m.Name, err
		})
	}}, {"Cancel", "", true, func() {}}})
}
func openLibraryPage(m Mod) {
	if remote, ok := libraryRemote(m); ok && remote.ID > 0 {
		openPath(fmt.Sprintf("https://gamebanana.com/mods/%d", remote.ID))
		return
	}
	openInstalledGB(m, false)
}
func drawMyMods(dc uintptr, x, y, cw, bottom int, valid bool) {
	heading(dc, x, y, cw-420, 34, 25, "Installed Mods")
	button(dc, x+cw-405, y, 116, 36, "Add Mods", true, valid, func() { installPath(pickZip(), nil) })
	button(dc, x+cw-280, y, 120, 36, "Import Folder", false, valid, func() { installPath(pickFolder(), nil) })
	button(dc, x+cw-151, y, 151, 36, "Refresh", false, true, func() { refresh(); redraw() })
	y += 48
	searchW := cw - 240
	box(dc, x, y, searchW, 34, panel, edge)
	if renameRel == "" && len(menuOptions) == 0 {
		setLibraryEdit(x+8, y+6, searchW-16, 23, libraryQuery, "Search installed mods")
	} else {
		centeredButtonText(dc, x, y, searchW, 34, "Search installed mods", muted)
	}
	canToggle := valid
	enable, disable := false, false
	for _, m := range mods {
		if m.Managed {
			if m.Enabled {
				disable = true
			} else {
				enable = true
			}
		}
	}
	button(dc, x+cw-230, y, 110, 34, "Enable All", false, canToggle && enable, func() { bulkToggle(true) })
	button(dc, x+cw-111, y, 111, 34, "Disable All", false, canToggle && disable, func() { bulkToggle(false) })
	y += 49
	lh := bottom - y - 20
	lw := (cw - 14) * 57 / 100
	rx := x + lw + 14
	rw := cw - lw - 14
	drawTheme(dc, x, y, lw, lh, themePanel, false)
	drawTheme(dc, rx, y, rw, lh, themePanel, false)
	filtered := filterLibrary(mods, libraryQuery, libraryDisplay)
	m, has := selectedLibrary(filtered, selected)
	if has {
		selected = m.Rel
	} else {
		selected = ""
	}
	if renameRel != "" && renameRel != selected {
		cancelLibraryRename()
	}
	top, end := y+12, y+lh-12
	content := max(0, len(filtered)*68-8)
	libraryScroll.resize(content, end-top)
	rowW := lw - 24
	if libraryScroll.Max > 0 {
		rowW -= 15
	}
	saved := call(gdi, "SaveDC", dc)
	call(gdi, "IntersectClipRect", dc, uintptr(x+12), uintptr(top), uintptr(x+12+rowW), uintptr(end))
	first := len(hits)
	if len(filtered) == 0 {
		textAt(dc, x+20, top+12, lw-40, 40, 15, "No installed mods found.", muted, false)
	}
	for i, v := range filtered {
		yy := top + i*68 - libraryScroll.Pos
		if yy+60 <= top || yy >= end {
			continue
		}
		isSel := v.Rel == selected
		hover := libraryCard(dc, v, x+12, yy, rowW, 60, top, end)
		c, b, fg := panel, edge, white
		state, sc := "DISABLED", red
		if v.Enabled {
			c, b = rgb(31, 57, 39), rgb(151, 133, 75)
			state, sc = "ENABLED", green
		}
		if v.State != "" {
			state, sc = v.State, gold
		}

		if hover {
			c, b = rgb(49, 68, 38), gold
		}
		if isSel {
			c, b, fg = gold, gold, dark
		}
		if isSel {
			drawTheme(dc, x+12, yy, rowW, 60, themeSelection, hover)
		} else {
			box(dc, x+12, yy, rowW, 60, c, b)
		}
		textAt(dc, x+25, yy+3, rowW-26, 27, 16, libraryDisplay(v), fg, true)
		badgeW := 92
		if len(state) > 10 {
			badgeW = 145
		}
		drawStatusBadge(dc, x+25, yy+31, badgeW, 22, state, sc)
		ver := libraryVersion(v)
		versionW := rowW - badgeW - 40
		if _, update := libraryUpdate(v); update && versionW >= 175 {
			versionW -= 122
			updateColor := gold
			if isSel {
				updateColor = dark
			}
			textAt(dc, x+35+badgeW+versionW, yy+28, 122, 26, 12, "Update available", updateColor, true)
		}
		if ver != "" {
			textAt(dc, x+35+badgeW, yy+28, versionW, 26, 13, "v"+strings.TrimLeft(ver, "vV"), fg, false)
		}
		if !busy {
			rel := v.Rel
			hitAt(x+12, yy, rowW, 60, func() { cancelLibraryRename(); selected = rel; redraw() })
		}
	}
	clipRowHits(first, top, end)
	call(gdi, "RestoreDC", dc, saved)
	drawScrollbar(dc, x+lw-20, top, end-top, content, &libraryScroll)
	px, pw := rx+16, rw-32
	dy := y + 15
	textAt(dc, px, dy, pw, 22, 12, "MOD DETAILS", gold, true)
	dy += 30
	if !has {
		textAt(dc, px, dy, pw, 36, 16, "Select a mod to manage it.", muted, false)
		return
	}
	if renameRel == m.Rel && len(menuOptions) == 0 {
		box(dc, px, dy, pw, 34, side, gold)
		setLibraryEdit(px+7, dy+5, pw-14, 24, renameText, "Display name")
		dy += 42
		button(dc, px, dy, (pw-8)/2, 32, "Save name", true, true, func() {
			if err := saveAlias(target.Mods, m.Rel, renameText); err != nil {
				message(err.Error())
				return
			}
			libraryAliases, _ = readAliases(target.Mods)
			cancelLibraryRename()
			redraw()
		})
		button(dc, px+(pw+8)/2, dy, (pw-8)/2, 32, "Cancel", false, true, func() { cancelLibraryRename(); redraw() })
		return
	}
	heading(dc, px, dy, pw, 34, 24, libraryDisplay(m))
	dy += 39
	state, sc := "DISABLED", red
	if m.Enabled {
		state, sc = "ENABLED", green
	}
	if m.State != "" {
		state, sc = m.State, gold
	}

	bw := 112
	if len(state) > 10 {
		bw = 160
	}
	drawStatusBadge(dc, px, dy, bw, 25, state, sc)
	dy += 26
	if ver := libraryVersion(m); ver != "" {
		textAt(dc, px, dy, pw, 23, 13, "Version: "+ver, white, false)
		dy += 25
	}
	_, update := libraryUpdate(m)
	if update {
		textAt(dc, px, dy, pw, 22, 14, "Update available", gold, true)
		dy += 24
	} else if remote, ok := libraryRemote(m); ok && remote.Version != "" && currentGBReceipts[m.Rel].ID > 0 && libraryVersion(m) != "" && !newerGB(remote.Version, libraryVersion(m)) {
		textAt(dc, px, dy, pw, 22, 14, "Newest version (last check)", gold, true)
		dy += 24
	}
	var overlaps []string
	for p, names := range collisions {
		for _, name := range names {
			if name == m.Rel {
				overlaps = append(overlaps, p)
				break
			}
		}
	}
	if m.Kind == runtimeCheatKind {
		textAt(dc, px, dy, pw, 22, 13, "Runtime cheats • switch individual cheats in game", muted, false)
	} else {
		textAt(dc, px, dy, pw, 22, 13, fmt.Sprintf("%d RomFS files  •  %d overlapping paths", len(m.Files), len(overlaps)), muted, false)
	}
	dy += 31
	a := (pw - 12) / 3
	coloredAction(dc, px, dy, a, 36, "Enable", rgb(47, 88, 59), rgb(88, 143, 102), white, canToggle && m.Managed && !m.Enabled, func() { libraryToggle(m, true) })
	coloredAction(dc, px+a+6, dy, a, 36, "Disable", rgb(82, 43, 40), rgb(145, 79, 72), white, canToggle && m.Managed && m.Enabled, func() { libraryToggle(m, false) })
	coloredAction(dc, px+2*(a+6), dy, pw-2*(a+6), 36, "Rename", rgb(51, 69, 50), rgb(116, 132, 109), white, valid, func() { renameRel = m.Rel; renameText = libraryDisplay(m); redraw() })
	dy += 48
	_, idx, _ := current()
	half := (pw - 6) / 2
	order := valid && m.Managed && platform != "Emulator"
	coloredAction(dc, px, dy, half, 34, "Move Up", gold, gold, dark, order && idx > 0, func() { moveLibrary(m, -1) })
	coloredAction(dc, px+half+6, dy, pw-half-6, 34, "Move Down", gold, gold, dark, order && idx < len(mods)-1, func() { moveLibrary(m, 1) })
	dy += 46
	coloredAction(dc, px, dy, pw, 34, "Download Page ↗", rgb(77, 57, 111), rgb(142, 113, 182), white, !gbBusy, func() { openLibraryPage(m) })
	dy += 44
	textAt(dc, px, dy, pw, 20, 12, "FILE CONFLICTS", gold, true)
	dy += 22
	label := "None"
	if len(overlaps) > 0 {
		label = fmt.Sprintf("%d overlapping paths — click to review", len(overlaps))
		if !busy {
			hitAt(px, dy, pw, 24, func() { changePage("Conflicts") })
		}
	}
	textAt(dc, px, dy, pw, 24, 13, label, muted, false)
	dy += 30
	coloredAction(dc, px, dy, half, 34, "Open Folder", rgb(40, 62, 71), rgb(99, 132, 143), white, true, func() {
		p := target.modPath(m)
		if !dirExists(p) {
			p = filepath.Dir(p)
		}
		openPath(p)
	})
	coloredAction(dc, px+half+6, dy, pw-half-6, 34, "Remove", rgb(92, 43, 38), rgb(164, 90, 76), white, valid && m.Managed, func() { removeLibrary(m) })
}
