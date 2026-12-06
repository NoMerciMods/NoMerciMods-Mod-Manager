package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The official builder owns manifest generation, registration and code trust.
// Never execute a downloaded installer or synthesize a code acceptance.

func safeZipPart(s string) bool {
	if s == "" || s == "." || s == ".." || strings.ContainsAny(s, `<>:"/\|?*`) || strings.IndexFunc(s, func(r rune) bool { return r < 32 }) >= 0 || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") {
		return false
	}
	base := strings.ToUpper(strings.Split(s, ".")[0])
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || (len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
		return false
	}
	return true
}
func unpackZip(src, dst string) error {
	z, err := zip.OpenReader(src)
	if err != nil {
		return err
	}
	defer z.Close()
	if len(z.File) > 100000 {
		return fmt.Errorf("Archive has too many entries")
	}
	paths := newArchivePaths()
	var total uint64
	for _, f := range z.File {
		n := strings.TrimSuffix(f.Name, "/")
		parts := strings.Split(n, "/")
		for _, p := range parts {
			if !safeZipPart(p) || !validPart(p) || !safeArchiveBase(p) {
				return fmt.Errorf("Unsafe archive path: %s", f.Name)
			}
		}
		if err := paths.add(parts, f.FileInfo().IsDir()); err != nil {
			return err
		}
		if f.Flags&1 != 0 || (!f.Mode().IsRegular() && !f.FileInfo().IsDir()) {
			return fmt.Errorf("Unsupported archive entry: %s", n)
		}
		if f.UncompressedSize64 > 4<<30 || total > 4<<30-f.UncompressedSize64 {
			return fmt.Errorf("Archive exceeds 4 GiB limit")
		}
		total += f.UncompressedSize64
		p := filepath.Join(dst, filepath.FromSlash(n))
		if f.FileInfo().IsDir() {
			if err = os.MkdirAll(p, 0700); err != nil {
				return err
			}
			continue
		}
		if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return err
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		out, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			r.Close()
			return e
		}
		count, e := io.Copy(out, io.LimitReader(r, int64(f.UncompressedSize64)+1))
		ce := out.Close()
		r.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if uint64(count) != f.UncompressedSize64 {
			return fmt.Errorf("Invalid archive size: %s", n)
		}
	}
	return nil
}
func modRoots(dir string) []string {
	var out []string
	var walk func(string, int)
	walk = func(p string, depth int) {
		if depth > 8 {
			return
		}
		if regular(filepath.Join(p, "mod.json")) || dirExists(filepath.Join(p, "romfs")) || dirExists(filepath.Join(p, "exefs")) || dirExists(filepath.Join(p, "cheats")) {
			out = append(out, p)
			return
		}
		for _, d := range childDirs(p) {
			walk(d, depth+1)
		}
	}
	walk(dir, 0)
	return out
}
func importArgs(profile, source string, native bool) []string {
	op := "import"
	if native {
		op = "add"
	}
	return []string{"mod", op, source, "--profile", profile}
}
func builderFor(t directTarget, valid func(string) bool) (string, error) {
	root := filepath.Dir(filepath.Dir(t.Dir))
	p := filepath.Join(root, "Longshot.exe")
	if !regular(p) || !valid(p) || key(p) == key(t.Exe) {
		return "", fmt.Errorf("Installation-specific Longshot builder was not found: %s", p)
	}
	return p, nil
}

type installedMod struct {
	Name, ID, Path, State string
	Code                  bool
}

func installedMods(p string) []installedMod {
	var state struct {
		Mods []struct {
			ID      string `json:"id"`
			Enabled *bool  `json:"enabled"`
		} `json:"mods"`
	}
	b, _ := smallRead(filepath.Join(p, "mods.json"))
	_ = json.Unmarshal(b, &state)
	statuses := map[string]string{}
	for _, m := range state.Mods {
		if m.Enabled != nil {
			if *m.Enabled {
				statuses[m.ID] = "Enabled in list"
			} else {
				statuses[m.ID] = "Disabled"
			}
		}
	}
	var out []installedMod
	for _, d := range modRoots(filepath.Join(p, "mods")) {
		var m struct{ ID, Name string }
		b, e := smallRead(filepath.Join(d, "mod.json"))
		if e != nil || json.Unmarshal(b, &m) != nil || m.ID == "" {
			continue
		}
		if m.Name == "" {
			m.Name = filepath.Base(d)
		}
		s := statuses[m.ID]
		if s == "" {
			s = "Installed; state not verified"
		}
		out = append(out, installedMod{m.Name, m.ID, d, s, dirExists(filepath.Join(d, "exefs"))})
	}
	return out
}

// Require a read-only builder response to identify the selected profile before changes.
func verifyProfileInfo(data []byte, profile string) error {
	for _, line := range strings.Split(strings.TrimPrefix(string(data), "\ufeff"), "\n") {
		var x struct {
			Type    string
			Profile struct {
				Dir    string
				Exists bool
			}
		}
		if json.Unmarshal([]byte(line), &x) == nil && x.Type == "info" && x.Profile.Exists && filepath.IsAbs(x.Profile.Dir) && key(x.Profile.Dir) == key(profile) {
			return nil
		}
	}
	return fmt.Errorf("The builder did not confirm the selected profile. Nothing was installed. Use the official launcher to import this mod, or send the builder output for compatibility testing.")
}

// Static Longshot builds cannot consume emulator subsdk modules. Reject the
// whole package instead of installing a partial mod and reporting success.
func checkNightlyCodeModules(root string) error {
	if !dirExists(filepath.Join(root, "exefs")) {
		return nil
	}
	files, _, err := inspectTree(filepath.Join(root, "exefs"))
	if err != nil {
		return err
	}
	for _, f := range files {
		if strings.HasPrefix(strings.ToLower(filepath.Base(f)), "subsdk") {
			return fmt.Errorf("%w: this emulator package contains a subsdk code module, which Longshot Nightly cannot load. Choose the author's Longshot-specific download and follow its build instructions. No files changed.", errPackageUnavailable)
		}
	}
	return nil
}
