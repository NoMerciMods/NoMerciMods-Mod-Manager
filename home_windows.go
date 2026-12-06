package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"
)

func heading(dc uintptr, x, y, w, h, size int, s string) {
	if w < 1 || h < 1 {
		return
	}
	k := fmt.Sprintf("Georgia/%d", size)
	f := fontCache[k]
	if f == 0 {
		f = call(gdi, "CreateFontW", uintptr(-size), 0, 0, 0, 700, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u("Georgia"))))
		fontCache[k] = f
	}
	r := rc(x, y, w, h)
	old := call(gdi, "SelectObject", dc, f)
	call(gdi, "SetBkMode", dc, 1)
	call(gdi, "SetTextColor", dc, gold)
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x20|0x4|0x8000|0x800)
	call(gdi, "SelectObject", dc, old)
}
func activeLabel() string {
	if activeNightly != nil {
		return selectedGame(*activeNightly).title()
	}
	if n := portableName(); n != "" {
		return targetLabel(target) + " | " + n
	}
	return targetLabel(target)
}
func activeInstallationLabel() string {
	if activeNightly != nil {
		for _, e := range installationEntries(installations) {
			if key(e.Build.DataRoot) == key(activeNightly.Build.DataRoot) && strings.EqualFold(e.Build.InstallationID, activeNightly.Build.InstallationID) {
				return e.Build.Label
			}
		}
		return "Longshot " + activeNightly.Build.Version
	}
	return targetLabel(target)
}
func toggleRow(v Mod) {
	if busy || target.Mods == "" || scanErr != "" || !v.Managed {
		return
	}
	selected = v.Rel
	if activeNightly != nil {
		e := *activeNightly
		op := "enable"
		if v.Enabled {
			op = "disable"
		}
		work("", func() (string, error) {
			return "Longshot mod state updated. Code mods may need rebuild.", managedAction(e, v, op)
		})
		return
	}
	t := target
	work("", func() (string, error) { return "Mod state changed.", t.toggle(v) })
}
func drawHome(dc uintptr, x, y, cw, bottom int, valid bool) {
	bh := homeBannerHeight(cw, bottom-y)
	portable := ""
	if activeNightly == nil {
		portable = portableName()
	}
	if (activeNightly != nil && activeNightly.Profile != nil || portable != "") && bh < 255 {
		bh = 255
	}
	box(dc, x, y, cw, bh, panel, edge)
	drawBanner(dc, x+1, y+1, cw-2, bh-2)
	drawTheme(dc, x, y, cw, bh, themeOutline, false)
	textAt(dc, x+30, y+bh/7, cw/2, 22, 14, "THE LEGEND OF ZELDA", gold, true)
	heading(dc, x+30, y+bh/7+24, cw*2/3, 43, 36, "Ocarina of Time")
	textAt(dc, x+30, y+bh/7+68, cw*2/3, 22, 14, activeLabel(), white, false)
	by := y + bh/7 + 116
	extra := 0
	if activeNightly != nil && activeNightly.Profile != nil || portable != "" {
		extra = 34
	}
	if by+50+extra > y+bh-8 {
		by = y + bh - 58 - extra
	}
	if target.Exe != "" || (platform == "Emulator" && valid) {
		drawPlayButton(dc, x+30, by, 248, 50, valid)
		if extra > 0 && activeNightly != nil {
			defer drawGameDropdown(dc, x+30, by+83, 248, bottom)
			button(dc, x+30, by+54, 248, 29, selectedGame(*activeNightly).Profile.Name+"  ▾", false, true, chooseGameProfile)
		} else if portable != "" {
			button(dc, x+30, by+54, 248, 29, portable+"  ▾", false, true, portableChooseGame)
		}
	} else {
		label := "Select installation"
		if platform == "Emulator" && valid {
			label = "Open Mods"
		}
		button(dc, x+30, by, 230, 44, label, true, true, func() {
			if platform == "Emulator" && valid {
				openPath(target.Mods)
			} else {
				changePage("Settings")
				selectInstallation()
			}
		})
	}
	y += bh + 14
	enabled := 0
	conf := map[string]bool{}
	for _, m := range mods {
		if m.Enabled {
			enabled++
		}
	}
	for _, names := range collisions {
		for _, n := range names {
			conf[n] = true
		}
	}
	vals := []int{len(mods), enabled, len(conf)}
	labels := []string{"Installed Mods", "Enabled", "Mods with Conflicts"}
	bw := (cw - 20) / 3
	for i, n := range vals {
		xx := x + i*(bw+10)
		drawTheme(dc, xx, y, bw, 82, themeStat, false)
		heading(dc, xx+16, y+7, bw-32, 32, 25, fmt.Sprint(n))
		textAt(dc, xx+16, y+40, bw-32, 24, 14, labels[i], white, false)
	}
	y += 96
	lh := bottom - y - 14
	if lh < 64 {
		return
	}
	heading(dc, x+8, y, cw-16, 34, 24, "Your Mods")
	decorativeRule(dc, x+155, y+20, cw-155)
	drawTheme(dc, x, y+38, cw, lh-38, themeStat, false)
	start := y + 47
	end := start + homeModViewport(bottom-24-start, len(mods))
	content := homeModContentHeight(len(mods))
	homeScroll.resize(content, end-start)
	listW := cw - 24
	if len(mods) == 0 {
		if scanErr != "" {
			textAt(dc, x+20, start, cw-40, 40, 14, scanErr, red, false)
			return
		}
		textAt(dc, x+20, start, cw-40, 40, 15, "No mods found. Open My Mods to install a compatible archive.", muted, false)
		return
	}
	saved := call(gdi, "SaveDC", dc)
	call(gdi, "IntersectClipRect", dc, uintptr(x+12), uintptr(start), uintptr(x+listW-12), uintptr(end))
	for i := 0; i < len(mods); i++ {
		v := mods[i]
		yy := start + i*homeModRowPitch - homeScroll.Pos
		if yy+homeModRowHeight <= start || yy >= end {
			continue
		}
		hover := libraryCard(dc, v, x+15, yy, listW-30, homeModRowHeight, start, end)
		c := panel
		b := edge
		col := red
		state := "DISABLED"
		if v.Enabled {
			c = rgb(31, 57, 39)
			b = rgb(151, 133, 75)
			col = green
			state = "ENABLED"
		}

		if hover {
			c = rgb(49, 68, 38)
			b = gold
		}
		box(dc, x+15, yy, listW-30, homeModRowHeight, c, b)
		firstHit := len(hits)
		if !busy && !gbBusy {
			hitAt(x+15, yy, listW-30, homeModRowHeight, func() { openInstalledGB(v, false) })
		}
		_, update := libraryUpdate(v)
		versionX := x + listW - 230
		if update {
			versionX -= 122
		}
		textAt(dc, x+27, yy+3, versionX-x-37, 25, 16, libraryDisplay(v), white, true)
		version := v.Version
		if rec := currentGBReceipts[v.Rel]; rec.Version != "" {
			version = rec.Version
		}
		if version != "" {
			textAt(dc, versionX, yy+3, 116, 25, 12, "Version "+version, muted, false)
		}
		if v.State != "" {
			state = v.State
			if state != "DISABLED" {
				col = gold
			}
		}
		badgeW := 94
		if len(state) > 10 {
			badgeW = 150
		}
		drawStatusBadge(dc, x+27, yy+29, badgeW, 22, state, col)
		if update {
			textAt(dc, x+listW-225, yy+12, 116, 32, 12, "Update available", gold, true)
		}
		if v.Managed && valid {
			lbl := "Enable"
			if v.Enabled {
				lbl = "Disable"
			}
			button(dc, x+listW-109, yy+12, 84, 32, lbl, false, true, func() { toggleRow(v) })
		}
		clipRowHits(firstHit, start, end)
	}
	call(gdi, "RestoreDC", dc, saved)
	drawScrollbar(dc, x+cw-24, start, end-start, content, &homeScroll)
}
func drawSettings(dc uintptr, x, y, cw, bottom int, valid bool) {
	heading(dc, x, y, cw, 34, 25, "Detected Installations")
	y += 45
	box(dc, x, y, cw, 384, panel, edge)
	textAt(dc, x+20, y+12, cw-230, 30, 15, "Active: "+activeInstallationLabel(), white, true)
	button(dc, x+cw-205, y+12, 185, 34, "Scan for Installations", false, true, func() {
		discoverAll()
		resetPortableView()
		refreshPortableView()
		status = "Installations refreshed."
		redraw()
	})
	textAt(dc, x+20, y+56, cw-40, 20, 12, "ACTIVE INSTALLATION", gold, true)
	button(dc, x+20, y+80, cw-40, 39, activeInstallationLabel()+"   ▾", false, true, selectInstallation)
	label := func(yy int, title, value string) {
		textAt(dc, x+20, yy, cw-40, 18, 12, title, gold, true)
		if value == "" {
			value = "Not selected"
		}
		textAt(dc, x+20, yy+19, cw-40, 25, 14, value, white, false)
	}
	label(y+133, "GAME LOCATION", target.Root)
	launcher := target.Exe
	if platform == "Emulator" {
		launcher = launchSetting().Exe
	}
	if activeNightly != nil {
		launcher = activeNightly.Build.Executable
	}
	label(y+183, "LAUNCHER / EXECUTABLE", launcher)
	label(y+233, "MODS FOLDER", target.Mods)
	textAt(dc, x+20, y+278, cw-40, 18, 12, "SAVE LOCATION", gold, true)
	if activeNightly != nil {
		location, err := liveGame(*activeNightly)
		if err != nil {
			location = "Managed by Longshot Nightly"
		}
		textAt(dc, x+20, y+298, cw-40, 33, 13, location, white, false)
	} else {
		refreshPortableView()
		location := "Choose save location"
		if l, ok := boundPortable(); ok {
			location = l.Live
		}
		button(dc, x+20, y+298, cw-40, 34, location+"   ▾", false, target.Root != "" && supportedLegacy(target.Platform), selectPortableAccount)
	}
	button(dc, x+20, y+344, 140, 30, "Choose Folder", false, true, chooseLegacy)
	button(dc, x+168, y+344, 130, 30, "Open Mods", false, valid && exists(target.Mods), func() { openPath(target.Mods) })
	button(dc, x+306, y+344, 120, 30, "Game Logs", false, valid, func() {
		p := filepath.Join(target.Root, "logs")
		if !exists(p) {
			p = target.Root
		}
		openPath(p)
	})
	y += 398
	box(dc, x, y, cw, 100, panel, edge)
	heading(dc, x+20, y+8, cw-40, 28, 20, "Setup")
	button(dc, x+20, y+48, 190, 34, "Create desktop shortcut", false, true, makeShortcut)
	if platform == "Emulator" && valid {
		button(dc, x+220, y+48, 190, 34, "Configure game launch", false, true, configureEmulator)
		button(dc, x+420, y+48, 145, 34, "Reset launch", false, launchSetting().Game != "", resetEmulatorLaunch)
	}

}
