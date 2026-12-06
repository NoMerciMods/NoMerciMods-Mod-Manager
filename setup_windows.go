package main

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var emulatorLaunches = map[string]emulatorLaunch{}
var setupSeen bool

func refreshConfiguredGameNames() {
	names := map[string]bool{}
	for _, e := range emulatorLaunches {
		if e.Exe != "" {
			names[strings.ToLower(filepath.Base(e.Exe))] = true
		}
	}
	for _, t := range append(append([]Target(nil), activeChoices...), target) {
		if t.Exe != "" {
			names[strings.ToLower(filepath.Base(t.Exe))] = true
		}
	}
	configuredGameNames.Store(names)
}
func launchSetting() emulatorLaunch {
	e := emulatorLaunches[launchKey(target)]
	if target.Exe != "" && target.Platform == "Emulator" {
		if e.Exe == "" {
			old := emulatorLaunches[key(target.Root)]
			if old.Exe != "" && key(old.Exe) == key(target.Exe) {
				e = old
			}
		}
		e.Exe = target.Exe
	}
	return e
}
func resetEmulatorLaunch() {
	delete(emulatorLaunches, launchKey(target))
	if target.Exe != "" {
		old := emulatorLaunches[key(target.Root)]
		if old.Exe != "" && key(old.Exe) == key(target.Exe) {
			delete(emulatorLaunches, key(target.Root))
		}
	}
	saveConfig()
	redraw()
}
func launchKey(t Target) string {
	if t.Platform == "Emulator" && t.Exe != "" {
		return targetIdentity(t)
	}
	return key(t.Root)
}

func chooseFile(title string, filters []string) string {
	var f [32768]uint16
	var filter []uint16
	for _, s := range append(filters, "") {
		v, _ := syscall.UTF16FromString(s)
		filter = append(filter, v...)
	}
	n := openName{Owner: win, Filter: &filter[0], Index: 1, File: &f[0], MaxFile: uint32(len(f)), Title: u(title), Flags: 0x800 | 0x1000 | 0x4 | 0x8}
	n.Size = uint32(unsafe.Sizeof(n))
	if call(dlg, "GetOpenFileNameW", uintptr(unsafe.Pointer(&n))) == 0 {
		return ""
	}
	return syscall.UTF16ToString(f[:])
}
func configureEmulator() {
	e := launchSetting()
	p := target.Exe
	if p == "" {
		p = chooseFile("Choose emulator executable", []string{"Windows application (*.exe)", "*.exe"})
	}
	if p == "" {
		return
	}
	g := chooseFile("Choose your Ocarina of Time game", []string{"Game files", "*.xci;*.nsp;*.nup;*.nca;*.nro"})
	if g == "" {
		return
	}
	e.Exe = p
	e.Game = g
	opts := []menuOption{}
	for _, mode := range []string{"file", "-g"} {
		m := mode
		desc := "emulator.exe <game file>"
		if m == "-g" {
			desc = "emulator.exe -g <game file>"
		}
		opts = append(opts, menuOption{desc, "Choose the launch syntax supported by your emulator", true, func() {
			e.Mode = m
			if _, err := e.args(); err != nil {
				showOperationError("Launch setup", err.Error())
				return
			}
			emulatorLaunches[launchKey(target)] = e
			saveConfig()
			redraw()
		}})
	}
	showMenu("Emulator launch format", opts)
}
func makeShortcut() {
	exe, err := os.Executable()
	if err == nil {
		err = createNativeShortcut(exe)
	}
	if err != nil {
		showOperationError("Shortcut", err.Error())
		return
	}
	status = "Desktop shortcut created"
	redraw()
}
func showWelcome() {
	showMenu("Welcome to Ocarina of Time Mod Loader", []menuOption{{"Create shortcut", "", true, makeShortcut}, {"No thanks", "", true, func() {}}})
	welcomeMenu = true
	redraw()
}

// Only the first-run prompt uses the compact layout. All other selectors
// retain the existing full-size menu and its variant-selection behavior.
func drawWelcome(dc uintptr, w, h int) {
	const mw, mh = 486, 136
	x, y := (w-mw)/2, (h-mh)/2
	box(dc, x+4, y+5, mw, mh, bg, bg)
	box(dc, x, y, mw, mh, panel, gold)
	heading(dc, x+18, y+12, mw-36, 28, 19, "Welcome to Ocarina of Time Mod Loader")
	textAt(dc, x+18, y+43, mw-36, 24, 15, "Create a desktop shortcut?", white, false)
	button(dc, x+18, y+84, 220, 34, "Create shortcut", true, true, func() {
		closeMenu()
		makeShortcut()
	})
	button(dc, x+248, y+84, 220, 34, "No thanks", false, true, closeMenu)
}
