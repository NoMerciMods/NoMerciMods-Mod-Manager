package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// A versioned directory name is accepted only at a word boundary.
func lichiiName(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "lichii" {
		return true
	}
	if !strings.HasPrefix(s, "lichii") {
		return false
	}
	return strings.ContainsRune(" -_.0123456789", rune(s[len("lichii")]))
}

// Do not mistake a setup, uninstaller or updater program for the emulator.
var lichiiExePattern = regexp.MustCompile(`(?i)^lichii(?:[-_ .]?(?:qt|gui|v?[0-9][a-z0-9._ -]*))?$`)

func lichiiExecutable(name string) bool {
	if !strings.EqualFold(filepath.Ext(name), ".exe") {
		return false
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	for _, bad := range []string{"setup", "install", "update", "crash", "helper", "launcher"} {
		if strings.Contains(strings.ToLower(stem), bad) {
			return false
		}
	}
	return lichiiExePattern.MatchString(stem)
}

func emulatorExecutableFamily(name string) string {
	if lichiiExecutable(name) {
		return "Lichii"
	}
	if !strings.EqualFold(filepath.Ext(name), ".exe") {
		return ""
	}
	stem := strings.TrimSuffix(strings.ToLower(name), ".exe")
	for _, f := range emulatorFamilies {
		n := strings.ToLower(f)
		if stem == n || stem == n+"-qt" || stem == n+"_qt" || stem == n+"-gui" || versionedEmulatorName(stem, n) {
			return f
		}
	}
	return ""
}

func gameModFolders(base string) []string {
	var out []string
	for _, parent := range []string{"load", filepath.Join("mods", "contents"), "mods"} {
		p := filepath.Join(base, parent)
		if safeDir(p) != nil {
			continue
		}
		if filepath.Dir(p) != base && safeDir(filepath.Dir(p)) != nil {
			continue
		}
		for _, d := range childDirs(p) {
			if strings.EqualFold(filepath.Base(d), ootTitleID) && safeDir(d) == nil {
				out = append(out, d)
			}
		}
	}
	return out
}

// Discover only named, valid Lichii executables under bounded user install roots.
// Never create directories or treat a ROM or arbitrary executable as an emulator.
// Portable data wins over shared data; if a portable layout exists without a
// recognized game directory, leave it for manual selection instead of guessing.
func lichiiTargets(roots []string, shared []Target, validPE func(string) bool) []Target {
	type node struct {
		path  string
		depth int
	}
	var queue []node
	for _, root := range roots {
		if root != "" {
			queue = append(queue, node{root, 0})
		}
	}
	seenDirs, seenTargets := map[string]bool{}, map[string]bool{}
	var out []Target
	for len(queue) > 0 && len(seenDirs) < 3500 {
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
		es, _ := os.ReadDir(n.path)
		for _, e := range es {
			p := filepath.Join(n.path, e.Name())
			if e.IsDir() {
				name := strings.ToLower(e.Name())
				if n.depth < 4 && !strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "nomercimods_backups") {
					switch name {
					case "romfs", "exefs", "load", "mods", "gamesaves", "saves", "nand", "sdmc", "shader", "cache", "logs", "user", "node_modules", "windows", "system32", "programdata", "appdata", "$recycle.bin", "system volume information":
						continue
					}
					queue = append(queue, node{p, n.depth + 1})
				}
				continue
			}
			family := emulatorExecutableFamily(e.Name())
			if family == "" {
				continue
			}
			if i, err := safeInfo(p); err != nil || !i.Mode().IsRegular() || !validPE(p) {
				continue
			}
			exe := canon(p)
			base := n.path
			bases := []string{base}
			if strings.EqualFold(filepath.Base(base), "bin") {
				bases = append(bases, filepath.Dir(base))
			}
			var paths []string
			portable := false
			for _, b := range bases {
				for _, d := range []string{filepath.Join(b, "user"), filepath.Join(b, "portable"), filepath.Join(b, "data")} {
					// An explicit user/portable directory or a data folder with a known mod layout.
					if safeDir(d) == nil && (filepath.Base(d) != "data" || dirExists(filepath.Join(d, "load")) || dirExists(filepath.Join(d, "mods"))) {
						portable = true
						paths = append(paths, gameModFolders(d)...)
					}
				}
				if dirExists(filepath.Join(b, "load")) || dirExists(filepath.Join(b, "mods")) {
					portable = true
					paths = append(paths, gameModFolders(b)...)
				}
			}
			if !portable {
				for _, t := range shared {
					if t.Platform == "Emulator" && strings.EqualFold(targetLabel(t), family) {
						paths = append(paths, t.Root)
					}
				}
			}
			for _, d := range paths {
				t, err := resolveTarget(d, "Emulator")
				if err != nil {
					continue
				}
				t.Exe = exe
				id := targetIdentity(t)
				if !seenTargets[id] {
					seenTargets[id] = true
					out = append(out, t)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(targetLabel(out[i])) < strings.ToLower(targetLabel(out[j]))
	})
	return out
}

func targetIdentity(t Target) string {
	if t.Platform == "Emulator" {
		id := "mod:" + key(t.Mods)
		if t.Exe != "" {
			id += "|exe:" + key(t.Exe)
		}
		return id
	}
	if t.Exe != "" {
		return key(t.Exe)
	}
	return "mod:" + key(t.Mods)
}

func lichiiBuildLabel(t Target) string {
	folder := filepath.Dir(t.Exe)
	if strings.EqualFold(filepath.Base(folder), "bin") {
		folder = filepath.Dir(folder)
	}
	name := filepath.Base(folder)
	stem := strings.TrimSuffix(filepath.Base(t.Exe), filepath.Ext(t.Exe))
	if !strings.EqualFold(stem, "lichii") {
		name = stem + " | " + name
	}
	if strings.EqualFold(name, "lichii") {
		name = filepath.Base(filepath.Dir(folder)) + " / " + name
	}
	if !lichiiName(name) {
		name = "Lichii | " + name
	}
	// A shared mod root isn't a second independent mod library.
	rel, err := filepath.Rel(folder, t.Root)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		name += " (shared mods)"
	}
	return name
}

var emulatorVersionSuffix = regexp.MustCompile(`^[-_ .]v?[0-9]+(?:[._-][0-9]+)*(?:[-_](?:rc|beta)[0-9]*)?(?:[-_](?:qt|gui))?$`)

func versionedEmulatorName(stem, family string) bool {
	return strings.HasPrefix(stem, family) && emulatorVersionSuffix.MatchString(strings.TrimPrefix(stem, family))
}

func emulatorDataFamily(name string) string {
	n := strings.ToLower(name)
	for _, f := range emulatorFamilies {
		family := strings.ToLower(f)
		if n == family || versionedEmulatorName(n, family) {
			return f
		}
	}
	return ""
}
