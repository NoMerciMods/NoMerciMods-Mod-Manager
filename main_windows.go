package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var gdi = syscall.NewLazyDLL("gdi32.dll")
var shell = syscall.NewLazyDLL("shell32.dll")
var ole = syscall.NewLazyDLL("ole32.dll")
var dlg = syscall.NewLazyDLL("comdlg32.dll")

//go:uintptrescapes
func call(d *syscall.LazyDLL, n string, a ...uintptr) uintptr {
	r, _, _ := d.NewProc(n).Call(a...)
	return r
}
func u(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}
func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

var bg = rgb(17, 26, 18)
var side = rgb(22, 36, 25)
var panel = rgb(27, 43, 29)
var edge = rgb(113, 99, 51)
var white = rgb(238, 240, 245)
var muted = rgb(179, 199, 173)
var gold = rgb(218, 184, 116)
var updateBlue = rgb(134, 188, 235)
var green = rgb(104, 207, 153)
var red = rgb(239, 143, 129)
var dark = rgb(25, 22, 17)

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }
type paintStruct struct {
	DC                 uintptr
	Erase              int32
	Rect               rect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type msg struct {
	H       uintptr
	Message uint32
	W, L    uintptr
	Time    uint32
	Pt      point
	Private uint32
}
type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Class                        *uint16
	IconSm                             uintptr
}
type openName struct {
	Size                  uint32
	Owner, Instance       uintptr
	Filter, Custom        *uint16
	MaxCustom, Index      uint32
	File                  *uint16
	MaxFile               uint32
	FileTitle             *uint16
	MaxTitle              uint32
	Initial, Title        *uint16
	Flags                 uint32
	FileOffset, ExtOffset uint16
	DefExt                *uint16
	Cust, Hook            uintptr
	Template              *uint16
	Reserved              uintptr
	Reserved2, FlagsEx    uint32
}
type browseInfo struct {
	Owner, Root     uintptr
	Display, Title  *uint16
	Flags           uint32
	Callback, Param uintptr
	Image           int32
}
type hit struct {
	r  rect
	fn func()
}

var win uintptr
var hits []hit
var fontCache = map[string]uintptr{}
var target Target
var mods []Mod
var backups []Backup
var collisions map[string][]string
var scanErr string
var platform = "Longshot"
var page = "Home"
var activeNightly *entry
var installations []entry
var activeChoices []Target
var selected = ""
var offset = 0
var status = "Select a game folder to get started."
var busy = false
var busySince time.Time
var result = make(chan string, 1)

func rc(x, y, w, h int) rect { return rect{int32(x), int32(y), int32(x + w), int32(y + h)} }
func rectFill(dc uintptr, r rect, c uintptr) {
	b := call(gdi, "CreateSolidBrush", c)
	call(user, "FillRect", dc, uintptr(unsafe.Pointer(&r)), b)
	call(gdi, "DeleteObject", b)
}
func box(dc uintptr, x, y, w, h int, c, b uintptr) {
	if w < 2 || h < 2 {
		return
	}
	brush := call(gdi, "CreateSolidBrush", c)
	pen := call(gdi, "CreatePen", 0, 1, b)
	ob := call(gdi, "SelectObject", dc, brush)
	op := call(gdi, "SelectObject", dc, pen)
	call(gdi, "RoundRect", dc, uintptr(x), uintptr(y), uintptr(x+w), uintptr(y+h), 9, 9)
	call(gdi, "SelectObject", dc, op)
	call(gdi, "SelectObject", dc, ob)
	call(gdi, "DeleteObject", pen)
	call(gdi, "DeleteObject", brush)
}
func font(size int, bold bool) uintptr {
	k := fmt.Sprintf("%d/%t", size, bold)
	if f := fontCache[k]; f != 0 {
		return f
	}
	weight := 400
	if bold {
		weight = 650
	}
	f := call(gdi, "CreateFontW", uintptr(-size), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(u("Segoe UI"))))
	fontCache[k] = f
	return f
}
func textAt(dc uintptr, x, y, w, h, size int, s string, c uintptr, bold bool) {
	if w < 1 {
		return
	}
	r := rc(x, y, w, h)
	f := font(size, bold)
	old := call(gdi, "SelectObject", dc, f)
	call(gdi, "SetBkMode", dc, 1)
	call(gdi, "SetTextColor", dc, c)
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x20|0x4|0x8000|0x800)
	call(gdi, "SelectObject", dc, old)
}
func hitAt(x, y, w, h int, fn func()) { hits = append(hits, hit{rc(x, y, w, h), fn}) }
func button(dc uintptr, x, y, w, h int, s string, primary, enabled bool, fn func()) {
	c := panel
	fg := white
	b := edge
	if primary {
		c = gold
		fg = dark
		b = gold
	}
	if s == "Update" && primary {
		c = updateBlue
		fg = dark
		b = updateBlue
	}
	if !enabled || (busy && variantAnswer == nil) {
		c = side
		fg = muted
		b = edge
	} else {
		hitAt(x, y, w, h, fn)
	}
	c, b = hoverPalette(dc, x, y, w, h, enabled && (!busy || variantAnswer != nil), c, b)
	box(dc, x, y, w, h, c, b)
	centeredButtonText(dc, x, y, w, h, s, fg)
}
func centeredButtonText(dc uintptr, x, y, w, h int, s string, fg uintptr) {
	r := rc(x+4, y, w-8, h)
	size := 15
	for size > 11 {
		f := font(size, true)
		prev := call(gdi, "SelectObject", dc, f)
		var sz point
		call(gdi, "GetTextExtentPoint32W", dc, uintptr(unsafe.Pointer(u(s))), uintptr(len(syscall.StringToUTF16(s))-1), uintptr(unsafe.Pointer(&sz)))
		call(gdi, "SelectObject", dc, prev)
		if int(sz.X) <= w-10 {
			break
		}
		size--
	}
	old := call(gdi, "SelectObject", dc, font(size, true))
	call(gdi, "SetBkMode", dc, 1)
	call(gdi, "SetTextColor", dc, fg)
	call(user, "DrawTextW", dc, uintptr(unsafe.Pointer(u(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), 0x1|0x4|0x20|0x8000|0x800)
	call(gdi, "SelectObject", dc, old)
}
func redraw() {
	if win != 0 {
		call(user, "InvalidateRect", win, 0, 0)
	}
}
func message(s string) {
	call(user, "MessageBoxW", win, uintptr(unsafe.Pointer(u(s))), uintptr(unsafe.Pointer(u("NoMerciMods Mod Manager"))), 0x40)
}
func confirm(s string) bool {
	return call(user, "MessageBoxW", win, uintptr(unsafe.Pointer(u(s))), uintptr(unsafe.Pointer(u("NoMerciMods Mod Manager"))), 0x24|0x100) == 6
}
func configPath() string {
	d, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(d, "NoMerciMods", "ModManager", "integrated-settings.json")
}
func saveConfig() {
	refreshConfiguredGameNames()
	p := configPath()
	if p == "" {
		return
	}
	if os.MkdirAll(filepath.Dir(p), 0755) != nil {
		return
	}
	b, _ := json.Marshal(struct {
		Root, Platform, Profile, ActiveExe string
		Remembered                         []Target
		EmulatorLaunches                   map[string]emulatorLaunch
		SetupSeen                          bool
		PortableBindings                   map[string]portableLocation
	}{target.Root, platform, func() string {
		if activeNightly != nil && activeNightly.Profile != nil {
			return activeNightly.Profile.Directory
		}
		return ""
	}(), target.Exe, remembered, emulatorLaunches, setupSeen, portableBindings})
	_ = atomicWrite(p, b)
}

var currentGBReceipts gbReceipts

func refresh() {
	currentGBReceipts, _ = readGBReceipts(target.Mods)
	libraryAliases, _ = readAliases(target.Mods)
	mods = nil
	backups = nil
	collisions = nil
	scanErr = ""
	if target.Mods == "" {
		return
	}
	var e error
	if activeNightly != nil {
		mods, e = managedMods(*activeNightly)
		if e != nil {
			scanErr = e.Error()
		}
		collisions = conflicts(mods)
		return
	}
	mods, e = scan(target)
	if e != nil {
		scanErr = e.Error()
		return
	}
	backups, e = target.backups()
	if e != nil {
		scanErr = e.Error()
		return
	}
	collisions = conflicts(mods)
	if offset < 0 {
		offset = 0
	}
	if offset >= len(mods) && page != "Backups" && page != "Conflicts" {
		offset = 0
	}
}
func pickFolder() string {
	var out [260]uint16
	bi := browseInfo{Owner: win, Display: &out[0], Title: u("Select a folder"), Flags: 0x1 | 0x40}
	p := call(shell, "SHBrowseForFolderW", uintptr(unsafe.Pointer(&bi)))
	if p == 0 {
		return ""
	}
	defer call(ole, "CoTaskMemFree", p)
	if call(shell, "SHGetPathFromIDListW", p, uintptr(unsafe.Pointer(&out[0]))) == 0 {
		return ""
	}
	return syscall.UTF16ToString(out[:])
}
func pickZip() string { var f [32768]uint16; return chooseZip(&f) }
func chooseZip(f *[32768]uint16) string {
	filter := []uint16{}
	for _, s := range []string{"Mod archives (*.zip;*.rar;*.7z;*.lsmod)", "*.zip;*.rar;*.7z;*.lsmod", ""} {
		v, _ := syscall.UTF16FromString(s)
		filter = append(filter, v...)
	}
	n := openName{Owner: win, Filter: &filter[0], Index: 1, File: &f[0], MaxFile: uint32(len(f)), Title: u("Select mod archive"), Flags: 0x800 | 0x1000 | 0x4 | 0x8}
	n.Size = uint32(unsafe.Sizeof(n))
	if call(dlg, "GetOpenFileNameW", uintptr(unsafe.Pointer(&n))) == 0 {
		return ""
	}
	return syscall.UTF16ToString(f[:])
}
func openPath(s string) {
	if s == "" {
		return
	}
	r := call(shell, "ShellExecuteW", win, uintptr(unsafe.Pointer(u("open"))), uintptr(unsafe.Pointer(u(s))), 0, 0, 1)
	if r <= 32 {
		message("Could not open: " + s)
	}
}
func work(label string, fn func() (string, error)) {
	if busy {
		return
	}
	busy = true
	busySince = time.Now()
	call(user, "SetTimer", win, 508, 1000, 0)
	status = label
	redraw()
	go func() {
		s, e := fn()
		if e != nil {
			if e == errVariantCancelled {
				s = ""
			} else {
				s = "ERROR: " + e.Error()
			}
		}
		result <- s
		call(user, "PostMessageW", win, 0x8001, 0, 0)
	}()
}
func current() (Mod, int, bool) {
	for i, m := range mods {
		if m.Rel == selected {
			return m, i, true
		}
	}
	return Mod{}, -1, false
}
func installPath(p string, replace *Mod) {
	if p == "" {
		return
	}
	if target.Mods == "" || scanErr != "" {
		message("Select a valid game folder first.")
		return
	}
	if activeNightly != nil {
		if replace != nil {
			message("Use Longshot to replace an existing managed mod.")
			return
		}
		e := *activeNightly
		gbOperation = true
		work("Inspecting and installing mod...", func() (string, error) {
			a, cleanup, _, err := prepareVariantFor(p, chooseVariant, "Longshot Nightly")
			if err != nil {
				return "", err
			}
			defer cleanup()
			return "Installed in selected Nightly profile; verify in game.", importArchive(e, a)
		})
		return
	}
	t := target
	gbOperation = true
	work("Inspecting and staging mod files...", func() (string, error) {
		a, cleanup, _, e := prepareVariantFor(p, chooseVariant, t.Platform)
		if e != nil {
			return "", e
		}
		defer cleanup()
		n, e := t.install(a, replace)
		return "Installed: " + n, e
	})
}
func changePage(p string) {
	gameDropdown = false
	if page == "Saved Games" && p != page {
		resetSaveBrowser()
	}
	if p != page && (p == "Saved Games" || p == "Settings" || p == "Home") {
		resetPortableView()
		if p == "Saved Games" {
			resetSaveBrowser()
		}
	}
	if page == "Controller" && p != page {
		if mapper.cfg.dirty() && !confirm("Discard unsaved controller changes?") {
			return
		}
		controllerStop()
	}
	if p == "Controller" && page != p {
		managerDiagnostic("Controller: opening page")
		controllerStart()
	}
	if p != "My Mods" && p != "Load Order" {
		cancelLibraryRename()
	}
	gbReturnPage = ""
	if p == "GameBanana" {
		gbDetailRow = nil
	}
	closeMenu()
	scrollEnd()
	homeScroll.jump(0)
	libraryScroll.jump(0)
	page = p
	offset = 0
	selected = ""
	refresh()
	redraw()
	if p == "GameBanana" && len(gbRows) == 0 {
		loadGB()
	}
}

var launchAfterRebuild bool
var backupAfterPlay *entry

func launch() { launchGame(false) }
func launchGame(rebuildVerified bool) {
	if busy {
		return
	}
	if activeNightly == nil && !portableLaunchReady() {
		return
	}
	if target.Platform == "Emulator" && target.Mods != "" {
		if scanErr != "" {
			showOperationError("Launch", scanErr)
			return
		}
		if e := gameClosed(); e != nil {
			showOperationError("Launch", e.Error())
			return
		}
		e := launchSetting()
		args, err := e.args()
		if err != nil {
			configureEmulator()
			return
		}
		if len(collisions) > 0 && !confirm("Enabled mods share file paths. Launch anyway?") {
			return
		}
		cmd := exec.Command(e.Exe, args...)
		cmd.Dir = filepath.Dir(e.Exe)
		if err = cmd.Start(); err != nil {
			showOperationError("Launch", err.Error())
			return
		}
		_ = cmd.Process.Release()
		portableGameStarted()
		return
	}
	if target.Exe == "" {
		message("Select an installation first.")
		return
	}
	if e := gameClosed(); e != nil {
		message(e.Error())
		return
	}
	if scanErr != "" {
		message("Resolve the scan error before launching.")
		return
	}
	if len(collisions) > 0 && !confirm("Enabled mods share file paths. Launch anyway?") {
		return
	}
	cmd := exec.Command(target.Exe)
	cmd.Dir = filepath.Dir(target.Exe)
	if activeNightly != nil {
		if err := initSingleGames(*activeNightly); err != nil {
			showOperationError("Saved Games", err.Error())
			return
		}
		logical := selectedGame(*activeNightly)
		if err := backupLatestGame(*activeNightly, logical.Profile.ID); err != nil {
			showOperationError("Save backup", err.Error())
			return
		}

		verify, err := needsVerifiedGameBuild(*activeNightly)
		if err != nil {
			showOperationError("Build verification", err.Error())
			return
		}
		if !rebuildVerified && verify {
			e := *activeNightly
			launchAfterRebuild = true
			work("Checking build for "+selectedGame(e).Profile.Name+"...", func() (string, error) { return "Rebuild complete.", rebuildNightly(e) })
			return
		}
		t, e := targetFor(*activeNightly, peGame)
		if e != nil {
			message(e.Error())
			return
		}
		cmd = exec.Command(t.Exe)
		cmd.Dir = t.Dir
		cmd.Env = gameEnv(os.Environ(), t)
	}
	if filepath.Base(filepath.Dir(target.Exe)) == "bin" {
		cmd.Dir = filepath.Dir(target.Exe)
	}
	if e := cmd.Start(); e != nil {
		message(e.Error())
		return
	}
	_ = cmd.Process.Release()
	status = "Game process started."
	if activeNightly == nil {
		portableGameStarted()
	}
	if activeNightly != nil {
		logical := selectedGame(*activeNightly)
		status = "Playing " + logical.Profile.Name
		backupAfterPlay = &logical
		managerDiagnostic("Launch game: " + logical.Profile.ID + "; native profile: default")
	}
	redraw()
}
func draw(dc uintptr, w, h int) {
	hits = nil
	animationVisible = false
	if len(gallery) > 0 {
		drawGallery(dc, w, h)
		return
	}
	libraryHoverRects = nil
	saveHoverRects = nil
	saveHover = 0
	libraryHover = ""
	activeScroll = nil
	scrollBar.state = nil
	defer drawMenu(dc, w, h)
	if (page != "My Mods" && page != "Load Order" && !(page == "Saved Games" && saveEditing)) || len(menuOptions) > 0 {
		hideLibraryEdit()
	}
	if gbEdit != 0 && (page != "GameBanana" || len(menuOptions) > 0) {
		hideGBEdit()
	}
	rectFill(dc, rc(0, 0, w, h), bg)
	rectFill(dc, rc(0, 0, 210, h), side)
	rectFill(dc, rc(209, 0, 1, h), edge)
	drawLogo(dc, 17, 24)
	textAt(dc, 52, 204, 150, 27, 13, "MOD MANAGER", gold, false)
	for i, s := range []string{"Home", "My Mods", "GameBanana", "Controller", "Saved Games", "Settings"} {
		yy := 247 + i*53
		active := page == s || (s == "My Mods" && (page == "Load Order" || page == "Conflicts"))
		kind := themeNav
		if active {
			kind = themeNavActive
		}
		hover := hoverControl(dc, 12, yy, 185, 44, !busy)
		drawTheme(dc, 12, yy, 185, 44, kind, hover)
		navLabel(dc, 12, yy, 185, 44, s, active)
		if !busy {
			p := s
			hitAt(12, yy, 185, 44, func() { changePage(p) })
		}
	}
	decorativeRule(dc, 22, h-85, 166)
	decorativeRule(dc, 22, 236, 166)
	centeredPlain(dc, 12, h-76, 186, 20, 11, "THE LEGEND OF ZELDA", gold)
	centeredPlain(dc, 12, h-55, 186, 20, 11, "OCARINA OF TIME", gold)
	centeredPlain(dc, 12, h-31, 186, 20, 11, platform, muted)
	x := 235
	cw := w - x - 20
	heading(dc, x, 13, cw, 45, 28, page)
	decorativeRule(dc, 210, 63, w-210)
	bottom := h
	y := 86
	if st := headerStatus(); st != "" {
		sc := muted
		if busy {
			sc = gold
		} else if scanErr != "" || strings.HasPrefix(st, "ERROR:") {
			sc = red
		}
		textAt(dc, x+230, 18, cw-230, 34, 12, st, sc, false)
	}

	valid := target.Mods != "" && scanErr == ""
	switch page {
	case "Saved Games":
		drawSavedGames(dc, x, y, cw, bottom)
	case "Home":
		drawHome(dc, x, y, cw, bottom, valid)
	case "My Mods", "Load Order":
		drawMyMods(dc, x, y, cw, bottom, valid)
	case "Install Mod":
		box(dc, x, y, cw, 225, panel, edge)
		textAt(dc, x+22, y+17, cw-44, 33, 22, "Import a mod", white, true)
		textAt(dc, x+22, y+60, cw-44, 26, 15, "Drag and drop an archive or a folder here, or choose a source below.", muted, false)
		button(dc, x+22, y+104, 154, 42, "Choose Archive", true, valid, func() { installPath(pickZip(), nil) })
		button(dc, x+188, y+104, 154, 42, "Choose Folder", false, valid, func() { installPath(pickFolder(), nil) })
		textAt(dc, x+22, y+168, cw-44, 25, 14, "Accepted: one non-empty romfs directory. Archives are inspected before deployment.", muted, false)
		textAt(dc, x+22, y+194, cw-44, 23, 13, "No executable installers, DLLs, ExeFS patches or cheats are run or imported.", gold, false)
	case "GameBanana":
		drawGameBanana(dc, x, y, cw, bottom, valid)
	case "Browse Mods":
		box(dc, x, y, cw, 200, panel, edge)
		textAt(dc, x+22, y+17, cw-44, 34, 22, "Discover mods on GameBanana", white, true)
		textAt(dc, x+22, y+63, cw-44, 26, 15, "Browse community releases in your default browser.", muted, false)
		textAt(dc, x+22, y+90, cw-44, 26, 14, "Download a compatible ZIP, then import it into this manager.", muted, false)
		button(dc, x+22, y+137, 182, 38, "Open GameBanana", true, true, func() { openPath("https://gamebanana.com/mods/games/26242") })
	case "Conflicts":
		button(dc, x+cw-120, y, 120, 30, "Back to Mods", false, true, func() { changePage("My Mods") })
		textAt(dc, x, y, cw, 30, 20, fmt.Sprintf("%d shared RomFS paths", len(collisions)), white, true)
		textAt(dc, x, y+32, cw, 23, 13, "Potential overlaps only; identical files, merged tables and archive members are not analyzed.", muted, false)
		y += 65
		keys := []string{}
		for k := range collisions {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		rows := (bottom - y - 45) / 52
		if rows < 1 {
			rows = 1
		}
		if offset > len(keys)-rows {
			offset = len(keys) - rows
		}
		if offset < 0 {
			offset = 0
		}
		if len(keys) == 0 {
			textAt(dc, x+12, y, cw-24, 42, 17, "No duplicate paths found among detected enabled mods.", green, true)
		}
		for i := offset; i < len(keys) && i < offset+rows; i++ {
			k := keys[i]
			yy := y + (i-offset)*52
			box(dc, x, yy, cw, 48, panel, edge)
			textAt(dc, x+12, yy+3, cw-24, 24, 15, k, gold, true)
			textAt(dc, x+12, yy+25, cw-24, 19, 13, strings.Join(collisions[k], "  /  "), muted, false)
		}
		button(dc, x, bottom-40, 90, 31, "Previous", false, offset > 0, func() { offset -= rows; redraw() })
		button(dc, x+98, bottom-40, 80, 31, "Next", false, offset+rows < len(keys), func() { offset += rows; redraw() })
		button(dc, x+186, bottom-40, 120, 31, "Export Report", false, valid, func() {
			if e := exportConflicts(); e != nil {
				message(e.Error())
			}
		})
	case "Backups":
		textAt(dc, x, y, cw, 30, 20, fmt.Sprintf("%d recoverable mod backups", len(backups)), white, true)
		textAt(dc, x, y+33, cw, 22, 13, "Removed or replaced mods are stored outside the active mod folder.", muted, false)
		y += 65
		rows := (bottom - y - 45) / 53
		if rows < 1 {
			rows = 1
		}
		if offset > len(backups)-rows {
			offset = len(backups) - rows
		}
		if offset < 0 {
			offset = 0
		}
		for i := offset; i < len(backups) && i < offset+rows; i++ {
			b := backups[i]
			yy := y + (i-offset)*53
			box(dc, x, yy, cw, 48, panel, edge)
			textAt(dc, x+12, yy+2, cw-132, 24, 17, b.Name, white, true)
			textAt(dc, x+12, yy+26, cw-132, 18, 12, b.Date, muted, false)
			button(dc, w-127, yy+8, 89, 31, "Restore", false, valid, func() {
				if confirm("Restore " + b.Name + "?") {
					t := target
					work("Restoring backup...", func() (string, error) { return "Restored: " + b.Name, t.restore(b) })
				}
			})
		}
		if len(backups) == 0 {
			textAt(dc, x+12, y, cw, 30, 16, "No backups yet.", muted, false)
		}
		button(dc, x, bottom-40, 90, 31, "Previous", false, offset > 0, func() { offset -= rows; redraw() })
		button(dc, x+98, bottom-40, 80, 31, "Next", false, offset+rows < len(backups), func() { offset += rows; redraw() })
		button(dc, x+186, bottom-40, 140, 31, "Open Backups", false, valid && exists(target.backupRoot()), func() { openPath(target.backupRoot()) })
	case "Controller":
		drawController(dc, x, y, cw, bottom)
	case "Settings":
		drawSettings(dc, x, y, cw, bottom, valid)
	}
}
func exportConflicts() error {
	p := filepath.Join(target.backupRoot(), "conflicts.txt")
	if e := ensureDir(target.backupRoot()); e != nil {
		return e
	}
	var b strings.Builder
	b.WriteString("NoMerciMods shared RomFS paths (potential conflicts)\r\n\r\n")
	keys := []string{}
	for k := range collisions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(&b, "%s\r\n  %s\r\n", k, strings.Join(collisions[k], " / "))
	}
	if e := atomicWrite(p, []byte(b.String())); e != nil {
		return e
	}
	openPath(p)
	return nil
}
func wnd(h uintptr, m uint32, w, l uintptr) (ret uintptr) {
	// Capture recoverable Go event-handler errors for diagnosis rather than silently exiting.
	// A Windows access violation cannot in general be safely recovered.
	if m == 0x0202 || m == 0x020A || m == 0x0100 || (page == "Controller" && m == 0x000F) || (m == 0x0113 && w == 507) {
		defer func() {
			if v := recover(); v != nil {
				managerDiagnostic(fmt.Sprintf("UI panic: message %#x, page %s: %v\n%s", m, page, v, debug.Stack()))
				p := filepath.Join(filepath.Dir(configPath()), "ui-error.log")
				_ = os.MkdirAll(filepath.Dir(p), 0755)
				_ = os.WriteFile(p, []byte(fmt.Sprintf("%v\n%s", v, debug.Stack())), 0600)
				if variantAnswer != nil {
					finishVariant(-1)
				}
				menuOptions = nil
				hits = nil
				if page == "Controller" || w == 507 && m == 0x0113 {
					controllerStop()
					page = "Home"
				}
				status = "Interface error; see crash.log in settings folder."
				redraw()
				ret = 0
			}
		}()
	}

	switch m {
	case 0x0133, 0x0138: // WM_CTLCOLOREDIT / disabled or read-only edit
		if l == gbEdit || l == libraryEdit {
			call(gdi, "SetTextColor", w, white)
			call(gdi, "SetBkColor", w, panel)
			if gbBrush == 0 {
				gbBrush = call(gdi, "CreateSolidBrush", panel)
			}
			return gbBrush
		}
	case 0x0111: // EN_CHANGE, debounce live search
		if l == libraryEdit && libraryEdit != 0 && w>>16 == 0x300 {
			libraryEditChanged()
			return 0
		}
		if l == gbEdit && gbEdit != 0 && w>>16 == 0x300 {
			call(user, "SetTimer", h, 501, 350, 0)
			return 0
		}
	case 0x0113:
		if w == 508 {
			if busy {
				redraw()
			} else {
				call(user, "KillTimer", h, 508)
			}
			return 0
		}
		if w == 507 {
			pollController()
			return 0
		}
		if w == 506 {
			if animationVisible && call(user, "IsIconic", h) == 0 {
				redraw()
			}
			return 0
		}
		if w == 505 {
			scheduleLibraryMetadata()
			return 0
		}
		if w == 504 {
			animateScroll(h)
			return 0
		}
		if w == 503 {
			if !busy {
				portableRefreshAfterPlay()
			}
			if !busy && backupAfterPlay != nil && gameClosed() == nil {
				q := *backupAfterPlay
				backupAfterPlay = nil
				if err := backupLatestGame(q, q.Profile.ID); err != nil {
					managerDiagnostic("Latest save backup failed: " + err.Error())
					showOperationError("Save backup", err.Error())
				}
				profilePreview = map[string][]saveSlot{}
				if page == "Saved Games" && saveBrowse != nil {
					refreshSaveRows()
				}
				redraw()
			}
			if !busy && target.Mods != "" && len(menuOptions) == 0 {
				old := mods
				oldErr := scanErr
				refresh()
				if !reflect.DeepEqual(old, mods) || oldErr != scanErr {
					redraw()
				}
			}
			return 0
		}
		if w == 501 {
			call(user, "KillTimer", h, 501)
			if page == "GameBanana" && gbDetailRow == nil {
				searchGB()
			}
			return 0
		}
		if w == 502 {
			if page == "GameBanana" && gbDetailRow == nil && gbSearch == "" && len(featured) > 1 && len(menuOptions) == 0 && gbFeatureY > 0 {
				var p point
				call(user, "GetCursorPos", uintptr(unsafe.Pointer(&p)))
				call(user, "ScreenToClient", h, uintptr(unsafe.Pointer(&p)))
				if int(p.X) < gbFeatureX || int(p.X) > gbFeatureX+gbFeatureW || int(p.Y) < gbFeatureY || int(p.Y) > gbFeatureY+54 {
					featureIndex++
					redraw()
				}
			}
			return 0
		}
	case 0x8009:
		receiveGBAvailability()
		return 0
	case 0x8008:
		receiveVariantPrompt()
		return 0
	case 0x8007:
		receiveLibraryMetadata()
		return 0
	case 0x8004:
		receivePreview()
		return 0
	case 0x8005:
		featured = <-featureDone
		scheduleGBAvailability(featured)
		saveGBMetadata()
		redraw()
		return 0
	case 0x000F:
		var ps paintStruct
		dc := call(user, "BeginPaint", h, uintptr(unsafe.Pointer(&ps)))
		defer func() { call(user, "EndPaint", h, uintptr(unsafe.Pointer(&ps))) }()
		if dc == 0 {
			return 0
		}
		var r rect
		call(user, "GetClientRect", h, uintptr(unsafe.Pointer(&r)))
		if r.R > 0 && r.B > 0 {
			mem := call(gdi, "CreateCompatibleDC", dc)
			bmp := call(gdi, "CreateCompatibleBitmap", dc, uintptr(r.R), uintptr(r.B))
			if mem != 0 {
				defer call(gdi, "DeleteDC", mem)
			}
			if bmp != 0 {
				defer call(gdi, "DeleteObject", bmp)
			}
			if mem != 0 && bmp != 0 {
				old := call(gdi, "SelectObject", mem, bmp)
				defer call(gdi, "SelectObject", mem, old)
				draw(mem, int(r.R), int(r.B))
				call(gdi, "BitBlt", dc, 0, 0, uintptr(r.R), uintptr(r.B), mem, 0, 0, 0x00CC0020)
			} else {
				draw(dc, int(r.R), int(r.B))
			}
		}
		return 0
	case 0x0014:
		return 1
	case 0x0005:
		redraw()
		return 0
	case 0x0024: // MINMAXINFO: 5 POINTs
		a := (*[5]point)(unsafe.Pointer(l))
		a[3] = point{1040, 700}
		return 0
	case 0x02A3: // WM_MOUSELEAVE
		pointerLeave()
		return 0
	case 0x0200: // WM_MOUSEMOVE
		p := point{int32(int16(l & 0xffff)), int32(int16(l >> 16))}
		pointerMove(h, p)
		saveMouseMove(p)
		if scrollDragging {
			scrollMove(int(int16(l >> 16)))
			return 0
		}
		id := 0
		if page == "GameBanana" && gbDetailRow == nil && len(menuOptions) == 0 && !busy {
			x, y := int32(int16(l&0xffff)), int32(int16(l>>16))
			for _, c := range gbHoverRects {
				if x >= c.r.L && x < c.r.R && y >= c.r.T && y < c.r.B {
					id = c.id
					break
				}
			}
		}
		if id != gbHover {
			gbHover = id
			redraw()
		}
		rel := ""
		if (page == "Home" || page == "My Mods") && len(menuOptions) == 0 && !busy {
			x, y := int32(int16(l&0xffff)), int32(int16(l>>16))
			for _, c := range libraryHoverRects {
				if x >= c.r.L && x < c.r.R && y >= c.r.T && y < c.r.B {
					rel = c.rel
					break
				}
			}
		}
		if rel != libraryHover {
			libraryHover = rel
			redraw()
		}
	case 0x8006:
		select {
		case p := <-gbTransferUpdates:
			if busy {
				gbTransfer = p
				redraw()
			}
		default:
		}
		return 0
	case 0x0201:
		if !controllerClickOnControl(int32(int16(l&0xffff)), int32(int16(l>>16))) && controllerMouse(1) {
			return 0
		}
		if !busy && len(menuOptions) == 0 && scrollStart(h, int(int16(l&0xffff)), int(int16(l>>16))) {
			return 0
		}
	case 0x0204:
		if controllerMouse(2) {
			return 0
		}
	case 0x0207:
		if controllerMouse(4) {
			return 0
		}
	case 0x020B:
		if controllerMouse(uintptr(4 + (w>>16)&0xffff)) {
			return 1
		}
	case 0x0215: // capture changed
		scrollDragging = false
	case 0x0202:
		if suppressControllerMouseUp {
			suppressControllerMouseUp = false
			return 0
		}
		if scrollDragging {
			scrollEnd()
			return 0
		}
		if busy && variantAnswer == nil {
			return 0
		}
		x := int32(int16(l & 0xffff))
		y := int32(int16(l >> 16))
		for i := len(hits) - 1; i >= 0; i-- {
			r := hits[i].r
			if x >= r.L && x < r.R && y >= r.T && y < r.B {
				fn := hits[i].fn
				if fn != nil {
					fn()
				}
				break
			}
		}
		return 0
	case 0x0100:
		if w == 27 && gameDropdown {
			gameDropdown = false
			redraw()
			return 0
		}
		if controllerKey(w) {
			return 0
		}
		if len(gallery) > 0 {
			switch w {
			case 27:
				closeGallery()
			case 37:
				moveGallery(-1)
			case 39:
				moveGallery(1)
			}
			return 0
		}
		if w == 27 && len(menuOptions) > 0 {
			closeMenu()
			return 0
		}
	case 0x020A:
		if page == "Home" && gameDropdown {
			if int16(w>>16) > 0 {
				gameDropdownOffset--
			} else {
				gameDropdownOffset++
			}
			redraw()
			return 0
		}
		if !busy || variantAnswer != nil {
			if len(menuOptions) > 0 {
				if int16(w>>16) > 0 {
					if menuMessage != "" {
						menuOffset -= 48
					} else {
						menuOffset--
					}
				} else {
					if menuMessage != "" {
						menuOffset += 48
					} else {
						menuOffset++
					}
				}
				redraw()
				return 0
			}
			if activeScroll != nil {
				activeScroll.wheel(int(int16(w>>16)), 110)
				if activeScroll.Pos != activeScroll.Goal {
					call(user, "SetTimer", h, 504, 16, 0)
				}
				return 0
			}

			delta := int16(w >> 16)
			if delta > 0 {
				offset--
			} else {
				offset++
			}
			if offset < 0 {
				offset = 0
			}
			redraw()
		}
		return 0
	case 0x0233:
		count := call(shell, "DragQueryFileW", w, 0xffffffff, 0, 0)
		var p string
		if count == 1 {
			n := call(shell, "DragQueryFileW", w, 0, 0, 0)
			b := make([]uint16, n+1)
			call(shell, "DragQueryFileW", w, 0, uintptr(unsafe.Pointer(&b[0])), n+1)
			p = syscall.UTF16ToString(b)
		}
		call(shell, "DragFinish", w)
		if !busy && len(menuOptions) == 0 {
			if count != 1 {
				message("Drop one mod archive or folder at a time.")
			} else {
				installPath(p, nil)
			}
		}
		return 0
	case 0x8003:
		gbBusy = false
		r := <-gbDetailDone
		install := gbInstallAfterDetail
		gbInstallAfterDetail = false
		gbErr = r.err
		if gbSearchPending {
			gbSearchPending = false
			loadGB()
			return 0
		}
		if len(r.rows) > 0 {
			rememberGBDetails(r.rows[0])
			saveGBMetadata()
			if page == "GameBanana" {
				if install {
					if target == gbRequestedTarget {
						if gbReturnPage != "" {
							gbDetailRow = &r.rows[0]
							gbInfoScroll.jump(0)
						}
						chooseGB(r.rows[0])
					} else {
						message("Installation changed. Select Install again.")
					}
				} else {
					gbDetailRow = &r.rows[0]
					gbDetailImage = 0
					gbDetailOffset = 0
					gbInfoScroll.jump(0)
				}
			}
		} else if r.err != "" {
			if gbReturnPage != "" {
				backFromGBDetail()
			}
			gbErr = ""
			showOperationError("GameBanana", r.err)
		}
		redraw()
		return 0
	case 0x8002:
		gbBusy = false
		rr := <-gbDone
		gbRows = rr.rows
		gbErr = rr.err
		if rr.err == "" {
			startGBFeatured()
			scheduleGBAvailability(gbRows)
			saveGBMetadata()
		}
		gbOffset = 0
		gbListScroll.jump(0)
		if gbSearchPending {
			gbSearchPending = false
			loadGB()
		}
		redraw()
		return 0
	case 0x8001:
		s := <-result
		busy = false
		call(user, "KillTimer", h, 508)
		startAfter := launchAfterRebuild
		launchAfterRebuild = false
		gbTransfer = gbProgress{}
		select {
		case <-gbTransferUpdates:
		default:
		}
		status = ""
		if strings.HasPrefix(s, "Saved games exported to ") {
			message(s)
		}
		refresh()
		scheduleLibraryMetadata()
		redraw()
		if strings.HasPrefix(s, "ERROR:") {
			title := "Mod operation failed"
			if gbOperation {
				title = "Installation failed"
			} else if startAfter {
				title = "Rebuild failed"
			}
			showOperationError(title, s)
		} else if strings.HasPrefix(s, "Installed, but") {
			showOperationError("Installation warning", s)
		}
		gbOperation = false
		if startAfter && !strings.HasPrefix(s, "ERROR:") {
			launchGame(true)
		}
		return 0
	case 0x0010:
		if page == "Controller" && mapper.cfg.dirty() && !confirm("Discard unsaved controller changes?") {
			return 0
		}
		if busy {
			message("An operation is in progress. Do not close the manager while it is writing files.")
			return 0
		}
		call(user, "DestroyWindow", h)
		return 0
	case 0x0002:
		controllerStop()
		if gbBrush != 0 {
			call(gdi, "DeleteObject", gbBrush)
		}
		call(user, "PostQuitMessage", 0)
		return 0
	}
	return call(user, "DefWindowProcW", h, uintptr(m), w, l)
}
func main() {
	initManagerCrashLog()
	gbNetworkLog = managerDiagnostic
	managerDiagnostic("Startup: v4.0.0-rc.1")
	runtime.LockOSThread()
	call(ole, "CoInitializeEx", 0, 2)
	defer call(ole, "CoUninitialize")
	mutex, _, me := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(u("Local\\NoMerciMods_ModManager_v1"))))
	if mutex == 0 || me == syscall.Errno(183) {
		call(user, "MessageBoxW", 0, uintptr(unsafe.Pointer(u("Mod Manager is already running, or its session lock could not be created."))), uintptr(unsafe.Pointer(u("NoMerciMods"))), 0x40)
		return
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))
	if b, e := os.ReadFile(configPath()); e == nil {
		var c struct {
			Root, Platform, ActiveExe string
			Remembered                []Target
			EmulatorLaunches          map[string]emulatorLaunch
			SetupSeen                 bool
			PortableBindings          map[string]portableLocation
		}
		if json.Unmarshal(b, &c) == nil {
			remembered = c.Remembered
			setupSeen = c.SetupSeen
			if c.PortableBindings != nil {
				portableBindings = c.PortableBindings
			}
			if c.EmulatorLaunches != nil {
				emulatorLaunches = c.EmulatorLaunches
			}
			if supportedLegacy(c.Platform) {
				platform = c.Platform
			}
			if c.Root != "" && (supportedLegacy(c.Platform)) {
				if t, e := resolveTarget(c.Root, platform); e == nil && (c.Platform != "Longshot" || !managedNativePath(t.Exe)) {
					if c.Platform == "Emulator" && c.ActiveExe != "" && peGame(c.ActiveExe) {
						t.Exe = c.ActiveExe
					}
					target = t
					refresh()
					status = "Saved installation loaded."
				}
			}
		}
	}
	managerDiagnostic("Startup: loading metadata and scanning installations")
	refreshConfiguredGameNames()
	loadGBMetadata()
	loadLibraryMetadata()
	discoverAll()
	if b, e := os.ReadFile(configPath()); e == nil {
		var c struct{ Root, Platform, Profile string }
		if json.Unmarshal(b, &c) == nil {
			for _, q := range installations {
				if q.Profile != nil && strings.EqualFold(q.Profile.Directory, c.Profile) && strings.EqualFold(q.Build.Directory, c.Root) {
					selectNightly(q)
					break
				}
			}
		}
	}
	physicalInstallations := installationEntries(installations)
	if target.Mods == "" && len(physicalInstallations) == 1 && physicalInstallations[0].Profile != nil {
		selectNightly(physicalInstallations[0])
	} else if target.Mods == "" && len(installations) == 0 && len(activeChoices) == 1 {
		target = activeChoices[0]
		platform = target.Platform
		refresh()
		saveConfig()
	}
	refreshPortableView()
	managerDiagnostic("Startup: creating window")
	inst := call(kernel, "GetModuleHandleW", 0)
	class := u("NoMerciModsManagerWindow")
	// Load the original embedded NoMerciMods icon (RT_GROUP_ICON ID 1).
	// Use system metrics so Windows picks the best image for each icon size.
	largeIcon := call(user, "LoadImageW", inst, 1, 1, call(user, "GetSystemMetrics", 11), call(user, "GetSystemMetrics", 12), 0x8000)
	smallIcon := call(user, "LoadImageW", inst, 1, 1, call(user, "GetSystemMetrics", 49), call(user, "GetSystemMetrics", 50), 0x8000)
	if largeIcon == 0 {
		largeIcon = call(user, "LoadIconW", 0, 32512)
	}
	if smallIcon == 0 {
		smallIcon = largeIcon
	}
	wc := wndClass{Size: uint32(unsafe.Sizeof(wndClass{})), Style: 3, Proc: syscall.NewCallback(wnd), Instance: inst, Icon: largeIcon, IconSm: smallIcon, Cursor: call(user, "LoadCursorW", 0, 32512), Class: class}
	if call(user, "RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return
	}
	wx, wy, ww, wh := startupWindowBounds()
	win = call(user, "CreateWindowExW", 0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(u("NoMerciMods - Mod Manager v4.0.0-rc.1"))), 0x00CF0000, uintptr(wx), uintptr(wy), uintptr(ww), uintptr(wh), 0, 0, inst, 0)
	if win == 0 {
		return
	}
	call(user, "SendMessageW", win, 0x0080, 1, largeIcon) // WM_SETICON, ICON_BIG
	call(user, "SendMessageW", win, 0x0080, 0, smallIcon) // WM_SETICON, ICON_SMALL
	call(shell, "DragAcceptFiles", win, 1)
	call(user, "SetTimer", win, 502, 15000, 0)
	call(user, "SetTimer", win, 503, 5000, 0)
	libraryStartup.begin(mods, currentGBReceipts)
	call(user, "SetTimer", win, 505, 2000, 0)
	call(user, "SetTimer", win, 506, 50, 0)
	scheduleLibraryMetadata()
	managerDiagnostic("Startup: showing window")
	call(user, "ShowWindow", win, 5)
	if !setupSeen {
		showWelcome()
	}
	call(user, "UpdateWindow", win)
	managerDiagnostic("Startup: message loop ready")
	var m msg
	for {
		r := int32(call(user, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0))
		if r <= 0 {
			break
		}
		call(user, "TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call(user, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
	managerDiagnostic("Normal message loop exit")
	for _, f := range fontCache {
		call(gdi, "DeleteObject", f)
	}
}
