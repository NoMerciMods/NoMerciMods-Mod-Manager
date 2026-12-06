package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func managedTarget(e entry) Target {
	if e.Profile == nil {
		return Target{}
	}
	return Target{"Longshot Nightly", e.Build.Directory, e.Profile.ModsDirectory, e.Build.Executable}
}

type managedManifest struct {
	ID, Name, Version string
	LocalFallback     bool `json:"nomercimods_local_romfs"`
}

func parseManifest(b []byte) (managedManifest, error) {
	var v managedManifest
	err := json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &v)
	if err != nil || v.ID == "" {
		return v, fmt.Errorf("Invalid or unrecognized manifest")
	}
	return v, nil
}
func managedMods(e entry) ([]Mod, error) {
	if e.Profile == nil {
		return nil, fmt.Errorf("No profile selected")
	}
	p := e.Profile.Directory
	root := e.Profile.ModsDirectory
	if key(root) != key(filepath.Join(p, "mods")) {
		return nil, fmt.Errorf("Unexpected profile mods path")
	}
	var list struct {
		Mods []struct {
			ID      string `json:"id"`
			Enabled *bool  `json:"enabled"`
		} `json:"mods"`
	}
	b, err := smallRead(filepath.Join(p, "mods.json"))
	if err == nil {
		if err = json.Unmarshal([]byte(strings.TrimPrefix(string(b), "\ufeff")), &list); err != nil {
			return nil, fmt.Errorf("Cannot read profile mods.json: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	ranks := map[string]int{}
	states := map[string]*bool{}
	for i, x := range list.Mods {
		ranks[strings.ToLower(x.ID)] = i
		states[strings.ToLower(x.ID)] = x.Enabled
	}
	var out []Mod
	add := func(m Mod, v managedManifest, valid bool) {
		m.NativeID = v.ID
		m.Version = v.Version
		if v.Name != "" {
			m.Name = v.Name
		}
		m.Managed = valid
		m.LocalFallback = valid && (v.LocalFallback || (m.Kind == runtimeCheatKind && regular(filepath.Join(root, filepath.FromSlash(m.Rel), runtimeCheatMarker)))) && !strings.HasSuffix(strings.ToLower(m.Rel), ".lsmod") && !strings.HasSuffix(strings.ToLower(m.Rel), ".zip")
		state, known := states[strings.ToLower(folderListID(m))]
		if !known {
			state, known = states[strings.ToLower(v.ID)]
		}
		if !known {
			state, known = states[strings.ToLower(filepath.Base(m.Rel))]
		}
		if !known {
			state, known = states[strings.ToLower("local/"+filepath.Base(m.Rel))]
		}
		if !valid {
			m.State = "IMPORT REQUIRED"
		} else if known && state != nil {
			m.Enabled = *state
		} else if m.Kind == "RomFS" || m.Kind == runtimeCheatKind && m.LocalFallback {
			m.Enabled = true
		} else if m.Kind == runtimeCheatKind || m.Kind == "RomFS / runtime cheats" {
			m.State = "CHECK IN GAME"
		} else {
			m.State = "CHECK BUILD"
		}
		for _, s := range strings.Split(m.Rel, "/") {
			if disabledName(s) || strings.HasPrefix(s, ".") {
				m.Enabled = false
				m.State = "DISABLED"
				m.Managed = false
			}
		}
		out = append(out, m)
	}
	if !dirExists(root) {
		return out, nil
	}
	if err := safeDir(root); err != nil {
		return nil, err
	}
	for _, d := range modRoots(root) {
		if d == root {
			continue
		}
		if err := safeDir(d); err != nil {
			return nil, err
		}
		rel, err := filepath.Rel(root, d)
		if err != nil {
			continue
		}
		m := Mod{Name: filepath.Base(d), Rel: filepath.ToSlash(rel), Kind: "RomFS"}
		if dirExists(filepath.Join(d, "exefs")) {
			m.Kind = "ExeFS / rebuild may be required"
		} else if cheatOnly(d) {
			m.Kind = runtimeCheatKind
		} else if dirExists(filepath.Join(d, "cheats")) {
			m.Kind = "RomFS / runtime cheats"
		}
		if dirExists(filepath.Join(d, "romfs")) {
			m.Files, m.Bytes, err = inspectTree(filepath.Join(d, "romfs"))
			if err != nil {
				return nil, err
			}
		}
		b, er := smallRead(filepath.Join(d, "mod.json"))
		v, ve := parseManifest(b)
		add(m, v, er == nil && ve == nil)
	}
	es, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, f := range es {
		if f.IsDir() || f.Type()&os.ModeSymlink != 0 {
			continue
		}
		ext := strings.ToLower(filepath.Ext(f.Name()))
		if ext != ".lsmod" && ext != ".zip" {
			continue
		}
		m := Mod{Name: strings.TrimSuffix(f.Name(), filepath.Ext(f.Name())), Rel: f.Name(), Kind: "RomFS"}
		v, err := readManagedArchive(filepath.Join(root, f.Name()), &m)
		add(m, v, err == nil)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, ok := ranks[strings.ToLower(folderListID(out[i]))]
		if !ok {
			a, ok = ranks[strings.ToLower(out[i].NativeID)]
		}
		if !ok {
			a = len(ranks)
		}
		b, ok := ranks[strings.ToLower(folderListID(out[j]))]
		if !ok {
			b, ok = ranks[strings.ToLower(out[j].NativeID)]
		}
		if !ok {
			b = len(ranks)
		}
		if a == b {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return a < b
	})
	return out, nil
}
func readManagedArchive(path string, m *Mod) (managedManifest, error) {
	if _, err := safeInfo(path); err != nil {
		return managedManifest{}, err
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return managedManifest{}, err
	}
	defer z.Close()
	if len(z.File) > 100000 {
		return managedManifest{}, fmt.Errorf("Archive too large")
	}
	var v managedManifest
	var found, hasCheats, hasExeFS, hasRomFS bool
	for _, f := range z.File {
		n := strings.ToLower(f.Name)
		if n == "mod.json" && f.UncompressedSize64 <= 2<<20 {
			r, e := f.Open()
			if e != nil {
				return v, e
			}
			b, e := io.ReadAll(io.LimitReader(r, 2<<20+1))
			r.Close()
			if e != nil {
				return v, e
			}
			v, e = parseManifest(b)
			found = e == nil
		}
		if f.Mode().IsRegular() && strings.HasPrefix(n, "romfs/") {
			hasRomFS = true
			m.Files = append(m.Files, f.Name[len("romfs/"):])
			if f.UncompressedSize64 <= 4<<30 {
				m.Bytes += int64(f.UncompressedSize64)
			}
		}
		if strings.HasPrefix(n, "exefs/") {
			hasExeFS = true
		} else if strings.HasPrefix(n, "cheats/") {
			hasCheats = true
		}
	}
	if hasExeFS {
		m.Kind = "ExeFS / rebuild may be required"
	} else if hasCheats && hasRomFS {
		m.Kind = "RomFS / runtime cheats"
	} else if hasCheats {
		m.Kind = runtimeCheatKind
	}
	if !found {
		return v, fmt.Errorf("No valid root manifest")
	}
	return v, nil
}
func managedModID(e entry, m Mod) string {
	if e.Profile == nil || !m.Managed {
		return ""
	}
	path := filepath.Join(e.Profile.ModsDirectory, filepath.FromSlash(m.Rel))
	var v managedManifest
	var err error
	if dirExists(path) {
		b, er := smallRead(filepath.Join(path, "mod.json"))
		if er != nil {
			return ""
		}
		v, err = parseManifest(b)
	} else {
		v, err = readManagedArchive(path, &Mod{})
	}
	if err != nil {
		return ""
	}
	return v.ID
}
func changeMarker(e entry) string {
	if e.Profile == nil {
		return ""
	}
	return filepath.Join(e.Profile.Directory, ".nomercimods-code-change")
}
func markCodeChange(e entry) error {
	if e.Profile == nil {
		return fmt.Errorf("No profile selected")
	}
	if err := safeDir(e.Profile.Directory); err != nil {
		return err
	}
	marker := changeMarker(e)
	if exists(marker) {
		if _, err := safeInfo(marker); err != nil {
			return err
		}
	}
	return atomicWrite(marker, []byte("Code mod changed; verify Longshot rebuild before direct launch.\n"))
}
func codeChangePending(e entry) bool {
	m, err := os.Stat(changeMarker(e))
	if err != nil {
		return false
	}
	b, err := os.Stat(filepath.Join(e.Build.Directory, "longshot_build.json"))
	return err != nil || !b.ModTime().After(m.ModTime())
}

// Once this manager changes code in a profile, verify the actual selected
// builder before launching. A newer timestamp alone cannot establish that the
// selected build contains the right profile's code patches.
func needsBuilderVerification(e entry) bool {
	if e.Profile == nil {
		return true
	}
	_, err := os.Lstat(changeMarker(e))
	return !os.IsNotExist(err)
}

func clearCodeChange(e entry) error {
	p := changeMarker(e)
	if _, err := os.Lstat(p); os.IsNotExist(err) {
		return nil
	}
	if err := safeWithin(e.Profile.Directory, p); err != nil {
		return err
	}
	return os.Remove(p)
}
