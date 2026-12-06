package main

import (
	"path/filepath"
	"strings"
)

const ootTitleID = "0400486024dec000"

// Only select a known game's mod directory, never an emulator's whole install.
func emulatorTargets(roots []string) []Target {
	var out []Target
	seen := map[string]bool{}
	for _, r := range roots {
		if r == "" {
			continue
		}
		for _, base := range childDirs(r) {
			if safeDir(base) != nil || emulatorDataFamily(filepath.Base(base)) == "" {
				continue
			}
			for _, parent := range []string{"load", filepath.Join("mods", "contents"), "mods"} {
				for _, d := range childDirs(filepath.Join(base, parent)) {
					if !strings.EqualFold(filepath.Base(d), ootTitleID) || seen[key(d)] || safeWithin(base, d) != nil {
						continue
					}
					if t, err := resolveTarget(d, "Emulator"); err == nil {
						seen[key(d)] = true
						out = append(out, t)
					}
				}
			}
		}
	}
	return out
}

// Folder-only entries are a fallback, not an additional installation when a
// known emulator executable already uses that exact mod directory.
func suppressCoveredModFolders(choices []Target) []Target {
	covered := map[string]bool{}
	for _, t := range choices {
		if t.Platform == "Emulator" && t.Exe != "" && t.Mods != "" {
			covered[key(t.Mods)] = true
		}
	}
	out := make([]Target, 0, len(choices))
	for _, t := range choices {
		if t.Platform == "Emulator" && t.Exe == "" && t.Mods != "" && covered[key(t.Mods)] {
			continue
		}
		out = append(out, t)
	}
	return out
}

func targetLabel(t Target) string {
	if t.Root == "" {
		return "Select installation"
	}
	if t.Platform == "Emulator" {
		if t.Exe != "" {
			if lichiiExecutable(filepath.Base(t.Exe)) {
				return lichiiBuildLabel(t)
			}
			family := emulatorExecutableFamily(filepath.Base(t.Exe))
			if family == "" {
				family = strings.TrimSuffix(filepath.Base(t.Exe), filepath.Ext(t.Exe))
			}
			return family + " | " + filepath.Base(filepath.Dir(t.Exe))
		}
		for p := t.Root; ; p = filepath.Dir(p) {
			if family := emulatorDataFamily(filepath.Base(p)); family != "" {
				return family
			}
			if filepath.Dir(p) == p {
				break
			}
		}
		return "Emulator"
	}
	return nativeBuildLabel(t)
}
func sameTarget(a, b Target) bool {
	return a.Platform == b.Platform && a.Root != "" && b.Root != "" && key(a.Root) == key(b.Root) && (a.Exe == "" && b.Exe == "" || a.Exe != "" && b.Exe != "" && key(a.Exe) == key(b.Exe))
}

// All popup scrolling and cancellation use a bounded list, never a native modal popup.
func menuBounds(total, visible, offset int) (int, int) {
	if visible < 1 {
		visible = 1
	}
	if offset < 0 {
		offset = 0
	}
	if max := total - visible; offset > max {
		offset = max
	}
	if offset < 0 {
		offset = 0
	}
	end := offset + visible
	if end > total {
		end = total
	}
	return offset, end
}
func homeBannerHeight(width, height int) int {
	n := width * 720 / 2560
	if max := height - 395; n > max {
		n = max
	}
	if n < 130 {
		n = 130
	}
	return n
}

// Preserve complete cards in the initial Home viewport, with remainder as padding.
const homeModRowHeight = 56
const homeModRowPitch = 64
const homeStartupWidth = 1280
const homeStartupHeight = 915

func homeModContentHeight(count int) int {
	if count <= 0 {
		return 0
	}
	return (count-1)*homeModRowPitch + homeModRowHeight
}

func homeModViewport(available, count int) int {
	available = max(0, available)
	if available >= homeModContentHeight(count) || available < homeModRowHeight {
		return available
	}
	rows := 1 + (available-homeModRowHeight)/homeModRowPitch
	return homeModContentHeight(rows)
}
