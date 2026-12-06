package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func nativeName(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "longshot") || strings.Contains(s, "hookshot") || strings.Contains(s, "ocarina_reborn") || strings.Contains(s, "triforce") || strings.Contains(s, "nx2navi") || strings.Contains(s, "heylisten") || strings.Contains(s, "relink") || strings.Contains(s, "mako")
}

// A managed build must not fall through to the standalone mod directory logic,
// even if its metadata or profile is incomplete.
func managedNativePath(exe string) bool {
	d := filepath.Dir(exe)
	for p := d; ; p = filepath.Dir(p) {
		if strings.EqualFold(filepath.Base(p), "builds") && strings.EqualFold(filepath.Base(filepath.Dir(filepath.Dir(p))), "versions") {
			return true
		}
		if filepath.Dir(p) == p {
			break
		}
	}
	for _, p := range []string{d, filepath.Dir(d)} {
		if nightly.MatchString(versionFields(filepath.Join(p, "longshot_version.txt"))["version"]) {
			return true
		}
		if b, err := smallRead(filepath.Join(p, "longshot_build.json")); err == nil {
			var r record
			if json.Unmarshal(b, &r) == nil {
				for _, f := range r.Features {
					if f == "managed_profile_id" || f == "profile" {
						return true
					}
				}
			}
		}
	}
	return false
}

func nativeTargetForExe(exe, platform string, validPE func(string) bool) (Target, bool) {
	if i, e := safeInfo(exe); e != nil || !i.Mode().IsRegular() || !regular(exe) || !validPE(exe) || (platform == "Longshot" && managedNativePath(exe)) {
		return Target{}, false
	}
	d := filepath.Dir(exe)
	root := d
	if strings.EqualFold(filepath.Base(d), "bin") {
		root = filepath.Dir(d)
	}
	// Some older releases use root/rc/longshot.exe, with mods at root.
	// Prefer explicit local mods; do not silently share another build's mod root.
	if strings.EqualFold(filepath.Base(d), "rc") && !dirExists(filepath.Join(d, "mods")) && dirExists(filepath.Join(filepath.Dir(d), "mods")) {
		root = filepath.Dir(d)
	}
	t, e := resolveTarget(root, platform)
	if e != nil || key(t.Exe) != key(exe) {
		return Target{}, false
	}
	return t, true
}

// Search bounded, ordinary installation directories, not full drives or game assets.
// Separate executable paths stay separate even when their version strings match.
func nativeTargets(roots []string, validPE func(string) bool) []Target {
	out, _ := nativeDiscovery(roots, validPE)
	return out
}

func nativeDiscovery(roots []string, validPE func(string) bool) ([]Target, []string) {
	type node struct {
		path  string
		depth int
	}
	var queue []node
	for _, r := range roots {
		if r != "" {
			queue = append(queue, node{r, 0})
		}
	}
	seenDirs, seenExe := map[string]bool{}, map[string]bool{}
	var out []Target
	var managedRoots []string
	for len(queue) > 0 && len(seenDirs) < 4500 {
		n := queue[0]
		queue = queue[1:]
		if safeDir(n.path) != nil {
			continue
		}
		k := key(n.path)
		if seenDirs[k] {
			continue
		}
		seenDirs[k] = true
		for _, d := range []string{n.path, filepath.Join(n.path, "data")} {
			if safeDir(d) == nil && safeDir(filepath.Join(d, "versions")) == nil && safeDir(filepath.Join(d, "profiles")) == nil {
				managedRoots = append(managedRoots, d)
			}
		}
		es, _ := os.ReadDir(n.path)
		var priority []node
		for _, e := range es {
			p := filepath.Join(n.path, e.Name())
			name := strings.ToLower(e.Name())
			if e.IsDir() {
				if n.depth >= 6 || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "nomercimods_backups") {
					continue
				}
				switch name {
				case "romfs", "exefs", "mods", "saves", "gamesaves", "cache", "shader", "shaders", "logs", "data", "user", "profiles", "versions", "node_modules", "windows", "system32", "programdata", "appdata", "$recycle.bin", "system volume information":
					continue
				}
				child := node{p, n.depth + 1}
				if nativeName(name) || name == "bin" || name == "rc" {
					priority = append(priority, child)
				} else {
					queue = append(queue, child)
				}
				continue
			}
			platform := ""
			switch name {
			case "longshot.exe":
				platform = "Longshot"
			case "hookshot.exe", "ocarina_reborn.exe":
				platform = "Hookshot"
			case "heylisten.exe":
				platform = "HeyListen"
			case "relink-game.exe":
				platform = "ReLink"
			case "triforce.exe":
				platform = "Triforce"
			case "nx2navi.exe":
				platform = "NX2navi"
			case "ocarina.exe":
				if !regular(filepath.Join(n.path, "nx2navi.ini")) && !dirExists(filepath.Join(n.path, "profile", "save")) {
					continue
				}
				platform = "NX2navi"
			default:
				continue
			}
			if seenExe[key(p)] {
				continue
			}
			if t, ok := nativeTargetForExe(p, platform, validPE); ok {
				seenExe[key(p)] = true
				out = append(out, t)
			}
		}
		queue = append(priority, queue...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := strings.ToLower(targetLabel(out[i])), strings.ToLower(targetLabel(out[j]))
		if a == b {
			return out[i].Exe < out[j].Exe
		}
		return a < b
	})
	return out, managedRoots
}

func nativeBuildLabel(t Target) string {
	for _, d := range []string{filepath.Dir(t.Exe), t.Root} {
		for _, file := range []string{"longshot_version.txt", "hookshot_version.txt", "ocarina_reborn_version.txt"} {
			if ver := versionFields(filepath.Join(d, file))["version"]; stable.MatchString(ver) || nightly.MatchString(ver) {
				return t.Platform + " " + ver
			}
		}
	}
	folder := t.Root
	if strings.EqualFold(filepath.Base(folder), "rc") || strings.EqualFold(filepath.Base(folder), "bin") {
		folder = filepath.Dir(folder)
	}
	name := filepath.Base(folder)
	if strings.EqualFold(name, t.Platform) {
		return t.Platform
	}
	if nativeName(name) {
		return name
	}
	return t.Platform + " | " + name
}
