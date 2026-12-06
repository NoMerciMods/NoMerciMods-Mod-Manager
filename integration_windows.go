package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var remembered []Target

func discoverAll() {
	installations = nil
	activeChoices = nil
	home, _ := os.UserHomeDir()
	seen := map[string]bool{}
	add := func(t Target) {
		if t.Root == "" {
			return
		}
		k := targetIdentity(t)
		if !seen[k] {
			seen[k] = true
			activeChoices = append(activeChoices, t)
		}
	}
	emuRoots := []string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA"), filepath.Join(home, "Games"), `C:\Games`}
	shared := emulatorTargets(emuRoots)
	scanRoots := []string{filepath.Join(home, "Games"), `C:\Games`, filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"), filepath.Join(home, "Documents"), filepath.Join(home, "Emulators"), `C:\Emulators`}
	for _, app := range []string{os.Getenv("APPDATA"), os.Getenv("LOCALAPPDATA")} {
		if app != "" {
			for _, d := range childDirs(app) {
				if emulatorFamilyDir(filepath.Base(d)) || nativeName(filepath.Base(d)) {
					scanRoots = append(scanRoots, d)
				}
			}
		}
	}
	if exe, err := os.Executable(); err == nil {
		scanRoots = append(scanRoots, filepath.Dir(exe))
	}
	for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")} {
		if base != "" {
			for _, d := range childDirs(base) {
				if nativeName(filepath.Base(d)) {
					scanRoots = append(scanRoots, d)
				}
			}
		}
	}
	for _, drive := range fixedInstallRoots() {
		scanRoots = append(scanRoots, drive)
	}
	// Explicitly configured executables and remembered portable installs are also scanned.
	for _, l := range emulatorLaunches {
		if l.Exe != "" {
			scanRoots = append(scanRoots, filepath.Dir(l.Exe))
		}
	}
	for _, t := range remembered {
		if t.Exe != "" {
			scanRoots = append(scanRoots, filepath.Dir(t.Exe))
		}
	}
	native, extraManaged := nativeDiscovery(scanRoots, peGame)
	installations = entries(detect(append(roots(), extraManaged...), peGame))
	for _, e := range installations {
		seen[key(e.Build.Executable)] = true
	}
	for _, t := range native {
		add(t)
	}
	for _, t := range lichiiTargets(scanRoots, shared, peGame) {
		add(t)
	}
	for _, t := range shared {
		add(t)
	}
	for _, t := range append(append([]Target(nil), remembered...), target) {
		if supportedLegacy(t.Platform) {
			if v, e := resolveTarget(t.Root, t.Platform); t.Root != "" && e == nil {
				if t.Platform != "Emulator" && (!peGame(v.Exe) || (t.Platform == "Longshot" && managedNativePath(v.Exe))) {
					continue
				}
				if t.Platform == "Emulator" && t.Exe != "" {
					if !peGame(t.Exe) {
						continue
					}
					v.Exe = t.Exe
				}
				add(v)
			}
		}
	}
	activeChoices = suppressCoveredModFolders(activeChoices)
	refreshConfiguredGameNames()
}
func remember(t Target) {
	for _, v := range remembered {
		if sameTarget(v, t) {
			return
		}
	}
	remembered = append(remembered, t)
}

// Select one physical Longshot default build. Game identity is persisted by the save-switch journal.
func physicalGame(e entry) (entry, error) {
	q, err := fixedGame(e, "default")
	if err != nil {
		return q, err
	}
	if filepath.Base(q.Build.Directory) != "default" {
		q.Build.Directory = filepath.Join(filepath.Dir(q.Build.Directory), "default")
		q.Build.Executable = filepath.Join(q.Build.Directory, "longshot.exe")
	}
	_, err = targetFor(q, peGame)
	return q, err
}
func selectedGame(e entry) entry {
	s, err := readGameState(e)
	if err == nil {
		if q, er := fixedGame(e, s.Active); er == nil {
			return q
		}
	}
	return e
}
func selectNightly(e entry) {
	base, err := physicalGame(e)
	if err != nil {
		showOperationError("Game profile", err.Error())
		return
	}
	initialized := exists(filepath.Join(gamesRoot(e), "state.json"))
	if err = initSingleGames(base); err != nil {
		showOperationError("Game profile", err.Error())
		return
	}
	if !initialized && e.Profile.ID != "default" {
		if err = switchSingleGame(base, e.Profile.ID); err != nil {
			showOperationError("Game profile", err.Error())
			return
		}
	}
	resetSaveBrowser()
	gameDropdown = false
	setPhysicalNightly(base)
}
func setPhysicalNightly(e entry) {
	activeNightly = &e
	target = managedTarget(e)
	platform = target.Platform
	selected = ""
	offset = 0
	homeScroll.jump(0)
	libraryScroll.jump(0)
	refresh()
	saveConfig()
	status = "Game: " + selectedGame(e).Profile.Name
	redraw()
}

func selectInstallation() {
	// Snapshot the choices; background refresh or repaint cannot change their indices.
	var opts []menuOption
	for _, e := range installationEntries(installations) {
		q := e
		detail := q.Build.Directory
		if q.Profile == nil {
			detail += " | Default build/profile unavailable"
		}
		opts = append(opts, menuOption{q.Build.Label, detail, q.Profile != nil, func() {
			// Selecting a build must not select or switch a logical save profile,
			// even when another version shares this data root.
			selectNightly(q)
		}})
	}
	for _, t := range activeChoices {
		q := t
		detail := t.Root
		if t.Exe != "" {
			detail = t.Exe
		}
		label := targetLabel(t)
		if t.Platform == "Emulator" && t.Exe == "" && label == "Lichii" {
			label += " (mod folder only)"
		}
		opts = append(opts, menuOption{label, detail, true, func() { selectLegacyTarget(q) }})
	}
	opts = append(opts, menuOption{"Choose installation manually…", "Native game or emulator mod folder", true, chooseLegacy})
	showMenu("Active installation", opts)
}
func chooseLegacy() {
	var opts []menuOption
	for _, p := range []string{"Longshot", "Hookshot", "Triforce", "NX2navi", "HeyListen", "ReLink", "Emulator"} {
		q := p
		label := p
		if p == "Emulator" {
			label = "Emulator mod folder"
		}
		opts = append(opts, menuOption{label, "", true, func() {
			path := pickFolder()
			if path == "" {
				return
			}
			setTargetFor(path, q, true)
		}})
	}
	for _, p := range []string{"Longshot", "Hookshot", "Triforce", "NX2navi", "HeyListen", "ReLink"} {
		q := p
		opts = append(opts, menuOption{q + " executable", "Select the exact older game executable", true, func() {
			exe := chooseFile("Choose your "+q+" executable", []string{"Windows application (*.exe)", "*.exe"})
			if exe == "" {
				return
			}
			t, ok := nativeTargetForExe(exe, q, peGame)
			if !ok {
				showOperationError("Installation", "The selected executable is not a supported standalone "+q+" layout. For managed builds, use the detected profile instead.")
				return
			}
			selectLegacyTarget(t)
			discoverAll()
		}})
	}
	opts = append(opts, menuOption{"Emulator executable", "Choose an emulator and its Ocarina of Time mod folder", true, func() {
		exe := chooseFile("Choose your emulator executable", []string{"Windows application (*.exe)", "*.exe"})
		if exe == "" {
			return
		}
		if !peGame(exe) {
			showOperationError("Installation", "Select a valid 64-bit Windows emulator executable.")
			return
		}
		path := pickFolder()
		if path == "" {
			return
		}
		if !confirm("Confirm this is the Ocarina of Time mod folder used by this emulator executable.\n\n" + path) {
			return
		}
		t, err := resolveTarget(path, "Emulator")
		if err != nil {
			showOperationError("Installation", err.Error())
			return
		}
		t.Exe = canon(exe)
		selectLegacyTarget(t)
		discoverAll()
	}})
	showMenu("Choose installation type", opts)
}
func setTargetFor(root, p string, manual bool) {
	if manual && p == "Emulator" && !confirm("Confirm this is the emulator’s mod directory for Ocarina of Time, not the game files or emulator installation.\n\n"+root) {
		return
	}
	t, e := resolveTarget(root, p)
	if e != nil {
		message(fmt.Sprint(e))
		return
	}
	selectLegacyTarget(t)
}
func selectLegacyTarget(t Target) {
	p := t.Platform
	if p == "Emulator" && t.Exe != "" && !peGame(t.Exe) {
		message("Emulator executable is no longer available. Scan for installations again.")
		return
	}
	// Never treat a managed Nightly executable as a legacy build.
	if p == "Longshot" {
		if managedNativePath(t.Exe) {
			message("Select the managed Longshot profile in Active Installation instead.")
			return
		}
		for _, q := range installations {
			if strings.EqualFold(key(q.Build.Executable), key(t.Exe)) {
				message("Select the detected Nightly profile in Active Installation instead.")
				return
			}
		}
	}
	resetSaveBrowser()
	resetPortableView()
	gameDropdown = false
	activeNightly = nil
	target = t
	platform = t.Platform
	selected = ""
	offset = 0
	homeScroll.jump(0)
	libraryScroll.jump(0)
	remember(t)
	refresh()
	refreshPortableView()
	saveConfig()
	status = "Installation selected."
	redraw()
}
