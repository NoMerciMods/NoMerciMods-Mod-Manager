package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const maxBytes int64 = 12 << 30
const maxFiles = 100000
const backupDir = "NoMerciMods_Backups"

type Target struct{ Platform, Root, Mods, Exe string }
type Mod struct {
	Name, Rel, Kind          string
	Version, State, NativeID string
	Enabled, Managed         bool
	LocalFallback            bool
	Files                    []string
	Bytes                    int64
}
type Backup struct{ ID, Name, Date string }
type Config struct{ Root, Platform string }
type LoaderList struct {
	Path     string
	Raw      map[string]json.RawMessage
	Items    []map[string]json.RawMessage
	original []byte
}

func exists(p string) bool { _, e := os.Lstat(p); return e == nil }
func safeInfo(p string) (fs.FileInfo, error) {
	i, e := os.Lstat(p)
	if e != nil {
		return nil, e
	}
	if i.Mode()&os.ModeSymlink != 0 || reparse(i) {
		return nil, fmt.Errorf("Linked or reparse path is not supported: %s", p)
	}
	return i, nil
}
func safeDir(p string) error {
	i, e := safeInfo(p)
	if e != nil {
		return e
	}
	if !i.IsDir() {
		return fmt.Errorf("Not a directory: %s", p)
	}
	return nil
}
func ensureDir(p string) error {
	if e := os.Mkdir(p, 0755); e != nil && !errors.Is(e, os.ErrExist) {
		return e
	}
	return safeDir(p)
}
func validPart(s string) bool {
	if s == "" || s == "." || s == ".." || strings.TrimRight(s, " .") != s || strings.ContainsAny(s, `<>:"/\|?*`) {
		return false
	}
	for _, r := range s {
		if r < 32 {
			return false
		}
	}
	base := strings.ToUpper(strings.Split(s, ".")[0])
	if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || base == "CONIN$" || base == "CONOUT$" {
		return false
	}
	for _, pre := range []string{"COM", "LPT"} {
		if strings.HasPrefix(base, pre) && len([]rune(base)) == 4 && strings.ContainsRune("123456789¹²³", []rune(base)[3]) {
			return false
		}
	}
	return true
}
func resolveTarget(root, platform string) (Target, error) {
	a, e := filepath.Abs(root)
	if e != nil {
		return Target{}, e
	}
	if e = safeDir(a); e != nil {
		return Target{}, e
	}
	real, e := filepath.EvalSymlinks(a)
	if e != nil {
		return Target{}, e
	}
	a = real
	if platform == "Emulator" {
		if strings.EqualFold(filepath.Base(a), "romfs") || strings.EqualFold(filepath.Base(a), "exefs") {
			return Target{}, errors.New("Select the game's mod directory, not romfs/exefs.")
		}
		return Target{platform, a, a, ""}, nil
	}
	names := []string{"longshot.exe"}
	if platform == "Hookshot" {
		names = []string{"hookshot.exe", "ocarina_reborn.exe"}
	} else if platform == "HeyListen" {
		names = []string{"heylisten.exe"}
	} else if platform == "ReLink" {
		names = []string{"relink-game.exe"}
	} else if platform == "Triforce" {
		names = []string{"triforce.exe"}
	} else if platform == "NX2navi" {
		names = []string{"nx2navi.exe", "ocarina.exe"}
	} else if platform != "Longshot" {
		return Target{}, errors.New("Unknown platform")
	}
	exe := ""
	for _, d := range []string{a, filepath.Join(a, "bin"), filepath.Join(a, "rc")} {
		for _, n := range names {
			p := filepath.Join(d, n)
			if i, err := safeInfo(p); err == nil && i.Mode().IsRegular() {
				exe = p
				break
			}
		}
		if exe != "" {
			break
		}
	}
	if exe == "" {
		return Target{}, fmt.Errorf("No %s game executable found in this folder or bin.", platform)
	}
	if filepath.Base(a) == "bin" {
		a = filepath.Dir(a)
	}
	customMods, err := configuredLocalMods(a, exe, platform)
	if err != nil {
		return Target{}, err
	}
	if platform == "NX2navi" || platform == "Triforce" {
		for _, d := range []string{a, filepath.Dir(exe)} {
			for _, n := range []string{"nx2navi.ini", "triforce_options.ini", "triforce.ini"} {
				if b, err := smallRead(filepath.Join(d, n)); err == nil {
					for _, line := range strings.Split(string(b), "\n") {
						k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
						if ok && strings.EqualFold(strings.TrimSpace(k), "mods_dir") && strings.TrimSpace(v) != "" && strings.TrimSpace(v) != "mods" {
							return Target{}, fmt.Errorf("Custom mods directory detected; use the native launcher")
						}
					}
				}
			}
		}
	}
	mods := filepath.Join(a, "mods")
	if customMods != "" {
		mods = customMods
	}
	if exists(mods) {
		if e = safeDir(mods); e != nil {
			return Target{}, e
		}
	}
	return Target{platform, a, mods, exe}, nil
}
func (t Target) backupRoot() string {
	if t.Platform == "Emulator" {
		return filepath.Join(filepath.Dir(t.Mods), "NoMerciMods_Backups_"+filepath.Base(t.Mods))
	}
	if t.Mods != "" && key(t.Mods) != key(filepath.Join(t.Root, "mods")) {
		return filepath.Join(t.Root, backupDir+"_"+filepath.Base(t.Mods))
	}
	return filepath.Join(t.Root, backupDir)
}
func (t Target) guard() error {
	if t.Mods == "" {
		return errors.New("Select a game folder first.")
	}
	r, e := resolveTarget(t.Root, t.Platform)
	if e != nil {
		return e
	}
	if !strings.EqualFold(r.Mods, t.Mods) || (t.Platform != "Emulator" && t.Exe != "" && key(t.Exe) != key(r.Exe)) {
		return errors.New("Game or mod path changed; select the target again.")
	}
	if e = gameClosed(); e != nil {
		return e
	}
	if t.Platform != "Emulator" {
		if t.Platform == "NX2navi" {
			if _, e = readNXMods(t); e != nil {
				return e
			}
			return ensureDir(t.Mods)
		}
		if _, e = readList(t); e != nil {
			return e
		}
		return ensureDir(t.Mods)
	}
	return safeDir(t.Mods)
}
func disabledName(s string) bool { return strings.HasPrefix(s, "_") || strings.HasPrefix(s, "-") }
func cleanName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "_-. ")
	var b strings.Builder
	for _, r := range s {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	s = strings.TrimRight(b.String(), " .")
	rr := []rune(s)
	if len(rr) > 90 {
		s = string(rr[:90])
		s = strings.TrimRight(s, " .")
	}
	if !validPart(s) {
		return "Imported Mod"
	}
	return s
}
func forbidden(name string) bool {
	n := strings.ToLower(name)
	switch filepath.Ext(n) {
	case ".dll", ".exe", ".bat", ".cmd", ".ps1", ".vbs", ".js", ".jse", ".wsf", ".msi", ".scr", ".com", ".lnk", ".url", ".pchtxt", ".ips", ".nro", ".nso", ".sys", ".asi", ".py", ".sh", ".reg", ".ts":
		return true
	}
	return strings.HasPrefix(filepath.Base(n), "subsdk")
}
func inspectTree(dir string) (files []string, size int64, err error) {
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		i, e := safeInfo(p)
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if !i.Mode().IsRegular() {
			return fmt.Errorf("Non-regular file: %s", p)
		}
		r, e := filepath.Rel(dir, p)
		if e != nil {
			return e
		}
		files = append(files, filepath.ToSlash(r))
		size += i.Size()
		return nil
	})
	return
}
func scan(t Target) ([]Mod, error) {
	out, err := scanActive(t)
	if err != nil || t.Platform != "Emulator" || !exists(t.disabledRoot()) {
		return out, err
	}
	if err = safeDir(t.backupRoot()); err != nil {
		return nil, err
	}
	off := t
	off.Mods = t.disabledRoot()
	disabled, err := scanActive(off)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, m := range out {
		seen[strings.ToLower(m.Rel)] = true
	}
	for _, m := range disabled {
		if seen[strings.ToLower(m.Rel)] {
			return nil, fmt.Errorf("Duplicate active and disabled package: %s", m.Rel)
		}
		m.Enabled = false
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Rel) < strings.ToLower(out[j].Rel) })
	return out, nil
}
func scanActive(t Target) ([]Mod, error) {
	if t.Mods == "" {
		return nil, nil
	}
	if !exists(t.Mods) {
		if t.Platform == "NX2navi" {
			_, e := readNXMods(t)
			return nil, e
		}
		_, e := readList(t)
		return nil, e
	}
	if e := safeDir(t.Mods); e != nil {
		return nil, e
	}
	var out []Mod
	e := filepath.WalkDir(t.Mods, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if p == t.Mods {
			return nil
		}
		i, e := safeInfo(p)
		if e != nil {
			return e
		}
		if !i.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(t.Mods, p)
		rel = filepath.ToSlash(rel)
		parts := strings.Split(rel, "/")
		if len(parts) > 12 {
			return filepath.SkipDir
		}
		if strings.HasPrefix(d.Name(), ".nmm-stage-") || (t.Platform == "HeyListen" && strings.HasPrefix(d.Name(), ".")) {
			return filepath.SkipDir
		}
		rf := filepath.Join(p, "romfs")
		ef := filepath.Join(p, "exefs")
		ch := filepath.Join(p, "cheats")
		if !exists(rf) && !exists(ef) && !exists(ch) {
			return nil
		}
		m := Mod{Name: d.Name(), Rel: rel, Kind: "RomFS", Enabled: true, Managed: len(parts) == 1}
		for _, s := range parts {
			if disabledName(s) {
				m.Enabled = false
			}
		}
		if exists(ef) || exists(ch) {
			m.Kind = "Code / cheats"
			m.Managed = false
		}
		if exists(rf) {
			if e := safeDir(rf); e != nil {
				return e
			}
			m.Files, m.Bytes, e = inspectTree(rf)
			if e != nil {
				return e
			}
		}
		if m.Managed {
			_, _, e = inspectTree(p)
			if e != nil {
				return e
			}
			e = filepath.WalkDir(p, func(q string, d fs.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if !d.IsDir() && forbidden(d.Name()) {
					m.Managed = false
					m.Kind = "Mixed / code"
				}
				return nil
			})
			if e != nil {
				return e
			}
		}
		if t.Platform == "Emulator" {
			m.Managed = len(parts) == 1 && !disabledName(d.Name()) && validateEmulatorPackage(p) == nil
			// Prefixes are not a portable emulator disable mechanism.
			m.Enabled = true
			if !m.Managed {
				m.State = "UNVERIFIED"
			}
			if m.Managed && exists(ef) {
				m.Kind = "ExeFS / RomFS"
			} else if m.Managed && exists(ch) {
				m.Kind = "Runtime cheats"
				if exists(rf) {
					m.Kind = "RomFS / cheats"
				}
			}
		}
		out = append(out, m)
		return filepath.SkipDir
	})
	if e != nil {
		return nil, e
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Rel) < strings.ToLower(out[j].Rel) })
	if t.Platform == "NX2navi" {
		n, e := readNXMods(t)
		if e != nil {
			return nil, e
		}
		n.apply(out)
		return out, nil
	}
	l, e := readList(t)
	if e != nil {
		return nil, e
	}
	if l != nil {
		rank := map[string]int{}
		for i, it := range l.Items {
			var id string
			var on bool
			json.Unmarshal(it["id"], &id)
			json.Unmarshal(it["enabled"], &on)
			rank[strings.ToLower(id)] = i
			for j := range out {
				if strings.EqualFold("local/"+out[j].Rel, id) && !on {
					out[j].Enabled = false
				}
			}
		}
		sort.SliceStable(out, func(i, j int) bool {
			a, ok := rank[strings.ToLower("local/"+out[i].Rel)]
			b, bok := rank[strings.ToLower("local/"+out[j].Rel)]
			if !ok {
				a = len(rank)
			}
			if !bok {
				b = len(rank)
			}
			return a < b
		})
	}
	return out, nil
}
func readList(t Target) (*LoaderList, error) {
	if t.Platform == "Emulator" {
		return nil, nil
	}
	var candidates []string
	for _, d := range []string{t.Root, filepath.Join(t.Root, "user"), filepath.Join(t.Root, "bin"), filepath.Join(t.Root, "bin", "user")} {
		p := filepath.Join(d, "mods.json")
		if exists(p) {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		for _, d := range []string{t.Root, filepath.Join(t.Root, "user"), filepath.Join(t.Root, "bin"), filepath.Join(t.Root, "bin", "user")} {
			for _, n := range []string{"longshot_mods.txt", "hookshot_mods.txt"} {
				if exists(filepath.Join(d, n)) {
					return nil, errors.New("Legacy loader mod settings detected. Use the loader itself to manage this installation.")
				}
			}
		}
		return nil, nil
	}
	if len(candidates) > 1 {
		return nil, errors.New("Multiple loader mods.json files; cannot determine active settings.")
	}
	p := candidates[0]
	if e := safeWithin(t.Root, p); e != nil {
		return nil, e
	}
	if _, e := safeInfo(p); e != nil {
		return nil, e
	}
	if e := safeDir(filepath.Dir(p)); e != nil {
		return nil, e
	}
	b, e := smallRead(p)
	if e != nil {
		return nil, e
	}
	l := &LoaderList{Path: p, original: b}
	if e = json.Unmarshal(b, &l.Raw); e != nil || l.Raw == nil {
		return nil, errors.New("Unrecognized mods.json; no changes made.")
	}
	if e = json.Unmarshal(l.Raw["mods"], &l.Items); e != nil {
		return nil, errors.New("Unrecognized mods.json mod list; no changes made.")
	}
	seen := map[string]bool{}
	for _, it := range l.Items {
		var id string
		var on bool
		if json.Unmarshal(it["id"], &id) != nil || id == "" || json.Unmarshal(it["enabled"], &on) != nil || string(it["enabled"]) == "null" || seen[strings.ToLower(id)] {
			return nil, errors.New("Invalid loader mod entry; no changes made.")
		}
		seen[strings.ToLower(id)] = true
	}
	return l, nil
}
func (l *LoaderList) set(rel string, on bool) {
	id := "local/" + rel
	for _, it := range l.Items {
		var s string
		json.Unmarshal(it["id"], &s)
		if strings.EqualFold(s, id) {
			it["enabled"], _ = json.Marshal(on)
			return
		}
	}
	a, _ := json.Marshal(id)
	b, _ := json.Marshal(on)
	l.Items = append(l.Items, map[string]json.RawMessage{"id": a, "enabled": b})
}
func (l *LoaderList) write(t Target) error {
	if e := safeWithin(t.Root, l.Path); e != nil {
		return e
	}
	if _, e := safeInfo(l.Path); e != nil {
		return e
	}
	if e := safeDir(filepath.Dir(l.Path)); e != nil {
		return e
	}
	b, e := smallRead(l.Path)
	if e != nil {
		return e
	}
	if !bytes.Equal(b, l.original) {
		return errors.New("Loader settings changed externally; refresh and retry. No settings were overwritten.")
	}
	if e := ensureDir(t.backupRoot()); e != nil {
		return e
	}
	p := filepath.Join(t.backupRoot(), fmt.Sprintf("loader-settings-%d.json", time.Now().UnixNano()))
	if e = os.WriteFile(p, b, 0600); e != nil {
		return e
	}
	l.Raw["mods"], e = json.Marshal(l.Items)
	if e != nil {
		return e
	}
	b, e = json.MarshalIndent(l.Raw, "", "  ")
	if e != nil {
		return e
	}
	if current, err := smallRead(l.Path); err != nil || !bytes.Equal(current, l.original) {
		return errors.New("Loader settings changed during operation; refresh and retry.")
	}
	if err := atomicWrite(l.Path, b); err != nil {
		return err
	}
	l.original = b
	return nil
}
func atomicWrite(p string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(p), ".nmm-write-")
	if e != nil {
		return e
	}
	n := f.Name()
	defer os.Remove(n)
	if _, e = f.Write(b); e != nil {
		f.Close()
		return e
	}
	if e = f.Sync(); e != nil {
		f.Close()
		return e
	}
	if e = f.Close(); e != nil {
		return e
	}
	return replaceFile(n, p)
}
func (t Target) toggle(m Mod) error {
	if e := t.guard(); e != nil {
		return e
	}
	if !m.Managed || !validPart(m.Rel) {
		return errors.New("This mod must be managed by its own loader.")
	}
	src := t.modPath(m)
	if t.Platform == "Emulator" && src != filepath.Join(t.Mods, m.Rel) {
		if e := safeDir(t.backupRoot()); e != nil {
			return e
		}
		if e := safeDir(t.disabledRoot()); e != nil {
			return e
		}
	}
	if e := safeDir(src); e != nil {
		return e
	}
	latest, e := scan(t)
	if e != nil {
		return e
	}
	found := false
	for _, v := range latest {
		if v.Rel == m.Rel && v.Managed && v.Enabled == m.Enabled {
			found = true
		}
	}
	if !found {
		return errors.New("Mod changed on disk; refresh before toggling.")
	}
	if t.Platform == "Emulator" {
		return t.emulatorToggle(m)
	}
	if t.Platform == "NX2navi" {
		return nxToggle(t, m)
	}
	l, e := readList(t)
	if e != nil {
		return e
	}
	if l != nil && !disabledName(m.Rel) {
		l.set(m.Rel, !m.Enabled)
		return l.write(t)
	}
	name := "_" + m.Rel
	if !m.Enabled {
		name = strings.TrimLeft(m.Rel, "_-")
	}
	if !validPart(name) {
		return errors.New("Invalid destination name")
	}
	dst := filepath.Join(t.Mods, name)
	if exists(dst) {
		return errors.New("Destination already exists; no changes made.")
	}
	if e = os.Rename(src, dst); e != nil {
		return e
	}
	if l != nil {
		l.set(name, true)
		if e = l.write(t); e != nil {
			if rb := os.Rename(dst, src); rb != nil {
				return fmt.Errorf("%v; rollback failed: %v", e, rb)
			}
			return e
		}
	}
	return nil
}
func (t Target) reorder(mods []Mod, idx, delta int) error {
	if e := t.guard(); e != nil {
		return e
	}
	if t.Platform == "NX2navi" {
		return nxReorder(t, mods, idx, delta)
	}
	l, e := readList(t)
	if e != nil {
		return e
	}
	if l == nil {
		return errors.New("This loader uses folder order. Change order in its own menu or use numbered folder names manually.")
	}
	if delta != -1 && delta != 1 {
		return errors.New("Invalid move")
	}
	j := idx + delta
	if idx < 0 || j < 0 || idx >= len(mods) || j >= len(mods) {
		return errors.New("Select a mod with a neighboring row.")
	}
	latest, e := scan(t)
	if e != nil {
		return e
	}
	if len(latest) != len(mods) {
		return errors.New("Mod list changed; refresh before moving.")
	}
	for i, m := range mods {
		if latest[i].Rel != m.Rel || latest[i].Enabled != m.Enabled || latest[i].Managed != m.Managed {
			return errors.New("Mod list changed; refresh before moving.")
		}
	}
	for _, m := range mods {
		if !m.Managed || disabledName(m.Rel) {
			return errors.New("Move order in the loader itself when nested, code or prefix-disabled mods exist.")
		}
		l.set(m.Rel, m.Enabled)
	}
	find := func(rel string) int {
		for i, it := range l.Items {
			var s string
			json.Unmarshal(it["id"], &s)
			if strings.EqualFold(s, "local/"+rel) {
				return i
			}
		}
		return -1
	}
	a, b := find(mods[idx].Rel), find(mods[j].Rel)
	if a < 0 || b < 0 || a == b {
		return errors.New("Cannot resolve loader order; refresh and retry.")
	}
	l.Items[a], l.Items[b] = l.Items[b], l.Items[a]
	return l.write(t)
}
func conflicts(mods []Mod) map[string][]string {
	r := map[string][]string{}
	for _, m := range mods {
		if !m.Enabled {
			continue
		}
		for _, f := range m.Files {
			k := strings.ToLower(f)
			r[k] = append(r[k], m.Rel)
		}
	}
	for k, v := range r {
		if len(v) < 2 {
			delete(r, k)
		}
	}
	return r
}
func copyOne(src, dst string) error {
	f, e := os.Open(src)
	if e != nil {
		return e
	}
	defer f.Close()
	o, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if e != nil {
		return e
	}
	n, e := io.Copy(o, io.LimitReader(f, maxBytes+1))
	ce := o.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if n > maxBytes {
		return errors.New("File exceeds import limit")
	}
	return nil
}
func copyTree(src, dst string) error {
	var count int
	var total int64
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		i, e := safeInfo(p)
		if e != nil {
			return e
		}
		r, _ := filepath.Rel(src, p)
		q := filepath.Join(dst, r)
		if r != "." && (!validPart(d.Name()) || !safeArchiveBase(d.Name())) {
			return fmt.Errorf("Unsafe name: %s", d.Name())
		}
		if i.IsDir() {
			return os.Mkdir(q, 0755)
		}
		if !i.Mode().IsRegular() {
			return errors.New("Non-regular file")
		}
		count++
		if count > maxFiles || i.Size() > maxBytes-total {
			return errors.New("Package exceeds copy limit")
		}
		total += i.Size()
		return copyOne(p, q)
	})
}
func extractZip(src, dst string) error {
	z, e := zip.OpenReader(src)
	if e != nil {
		return e
	}
	defer z.Close()
	if len(z.File) > maxFiles {
		return errors.New("Archive has too many entries")
	}
	paths := newArchivePaths()
	var total uint64
	for _, f := range z.File {
		n := strings.TrimSuffix(strings.ReplaceAll(f.Name, "\\", "/"), "/")
		parts := strings.Split(n, "/")
		for _, p := range parts {
			if !validPart(p) || !safeArchiveBase(p) {
				return fmt.Errorf("Unsafe archive path: %s", f.Name)
			}
		}
		if err := paths.add(parts, f.FileInfo().IsDir()); err != nil {
			return err
		}
		if f.Mode()&os.ModeSymlink != 0 || (!f.FileInfo().IsDir() && !f.Mode().IsRegular()) {
			return fmt.Errorf("Unsupported archive entry: %s", n)
		}
		if f.UncompressedSize64 > uint64(maxBytes)-total {
			return errors.New("Archive exceeds 12 GiB extraction limit")
		}
		total += f.UncompressedSize64
		p := filepath.Join(dst, filepath.FromSlash(n))
		if f.FileInfo().IsDir() {
			if e = os.MkdirAll(p, 0755); e != nil {
				return e
			}
			continue
		}
		if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			return e
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		o, e := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if e != nil {
			r.Close()
			return e
		}
		count, ce := io.Copy(o, io.LimitReader(r, int64(f.UncompressedSize64)+1))
		rc := r.Close()
		oc := o.Close()
		if ce != nil {
			return ce
		}
		if rc != nil {
			return rc
		}
		if oc != nil {
			return oc
		}
		if uint64(count) != f.UncompressedSize64 {
			return errors.New("Archive entry size mismatch")
		}
	}
	return nil
}
func payload(root string) (string, error) {
	var found []string
	var bytes int64
	var count int
	e := filepath.WalkDir(root, func(p string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		i, e := safeInfo(p)
		if e != nil {
			return e
		}
		if !validPart(d.Name()) && p != root {
			return fmt.Errorf("Unsafe name: %s", d.Name())
		}
		if i.IsDir() {
			switch strings.ToLower(d.Name()) {
			case "romfs":
				found = append(found, p)
			case "exefs", "cheats":
				return errors.New("Code or cheat package requires its own loader; not imported.")
			}
			return nil
		}
		if !i.Mode().IsRegular() {
			return errors.New("Non-regular source file")
		}
		if forbidden(d.Name()) {
			return fmt.Errorf("Package contains code or installer (%s); use its own installation instructions.", d.Name())
		}
		count++
		if count > maxFiles || i.Size() > maxBytes-bytes {
			return errors.New("Package exceeds import limit")
		}
		bytes += i.Size()
		return nil
	})
	if e != nil {
		return "", e
	}
	if len(found) != 1 {
		return "", fmt.Errorf("Expected exactly one romfs folder; found %d. Extract and select one mod variant.", len(found))
	}
	f, _, e := inspectTree(found[0])
	if e != nil {
		return "", e
	}
	if len(f) == 0 {
		return "", errors.New("RomFS folder is empty")
	}
	return found[0], nil
}
func (t Target) install(src string, replace *Mod) (string, error) {
	if e := t.guard(); e != nil {
		return "", e
	}
	i, e := safeInfo(src)
	if e != nil {
		return "", e
	}
	root := src
	name := cleanName(filepath.Base(src))
	if !i.IsDir() {
		if !supportedArchive(src) {
			return "", errors.New("Only ZIP, RAR, 7z, LSMOD archives or folders are supported")
		}
		name = cleanName(strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
		tmp, e := os.MkdirTemp("", "nmm-import-")
		if e != nil {
			return "", e
		}
		defer os.RemoveAll(tmp)
		if strings.EqualFold(filepath.Ext(src), ".zip") {
			e = extractZip(src, tmp)
		} else {
			e = unpackArchive(src, tmp)
		}
		if e != nil {
			return "", e
		}
		root = tmp
	}
	var rf string
	if t.Platform == "Emulator" {
		rf, e = emulatorPayload(root)
	} else {
		rf, e = payload(root)
	}
	if e != nil {
		return "", e
	}
	if i.IsDir() && strings.EqualFold(filepath.Base(src), "romfs") {
		name = cleanName(filepath.Base(filepath.Dir(src)))
	}
	if t.Platform == "Emulator" {
		if rf != root {
			name = cleanName(filepath.Base(rf))
		}
	} else if !i.IsDir() && filepath.Dir(rf) != root {
		name = cleanName(filepath.Base(filepath.Dir(rf)))
	}
	if replace != nil {
		if !replace.Managed || !validPart(replace.Rel) {
			return "", errors.New("Cannot replace this mod")
		}
		name = replace.Rel
	}
	dst := filepath.Join(t.Mods, name)
	if t.Platform == "Emulator" {
		if exists(t.disabledRoot()) {
			if e = safeDir(t.backupRoot()); e != nil {
				return "", e
			}
			if e = safeDir(t.disabledRoot()); e != nil {
				return "", e
			}
		}
		if replace != nil {
			dst = t.modPath(*replace)
		} else if exists(filepath.Join(t.disabledRoot(), name)) {
			return "", errors.New("A disabled mod with that name exists. Select it and use Update instead.")
		}
	}
	if replace == nil && exists(dst) {
		return "", errors.New("A mod with that folder name exists. Select it and use Update instead.")
	}
	if e = ensureDir(t.backupRoot()); e != nil {
		return "", e
	}
	// Staging and backups live on the same installation volume.
	_, bytesNeeded, e := inspectTree(rf)
	if e != nil {
		return "", e
	}
	if e = checkFreeSpace(t.backupRoot(), bytesNeeded); e != nil {
		return "", e
	}
	stage, e := os.MkdirTemp(t.backupRoot(), ".nmm-stage-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(stage)
	if t.Platform == "Emulator" {
		for _, part := range []string{"romfs", "exefs", "cheats"} {
			if dirExists(filepath.Join(rf, part)) {
				if e = copyTree(filepath.Join(rf, part), filepath.Join(stage, part)); e != nil {
					return "", e
				}
			}
		}
	} else if e = copyTree(rf, filepath.Join(stage, "romfs")); e != nil {
		return "", e
	}
	if e = t.guard(); e != nil {
		return "", e
	}
	var b Backup
	if replace != nil {
		b, e = t.archive(*replace)
		if e != nil {
			return "", e
		}
	}
	if exists(dst) {
		return "", errors.New("Destination appeared during install; no overwrite performed.")
	}
	if e = os.Rename(stage, dst); e != nil {
		if replace != nil {
			if rb := t.restoreTo(b, dst); rb != nil {
				return "", fmt.Errorf("%v; original retained in backup: %v", e, rb)
			}
		}
		return "", e
	}
	return name, nil
}
func (t Target) archive(m Mod) (Backup, error) {
	if e := t.guard(); e != nil {
		return Backup{}, e
	}
	if !m.Managed || !validPart(m.Rel) {
		return Backup{}, errors.New("This mod must be managed by its own loader")
	}
	src := t.modPath(m)
	if t.Platform == "Emulator" && src != filepath.Join(t.Mods, m.Rel) {
		if e := safeDir(t.backupRoot()); e != nil {
			return Backup{}, e
		}
		if e := safeDir(t.disabledRoot()); e != nil {
			return Backup{}, e
		}
	}
	if e := safeDir(src); e != nil {
		return Backup{}, e
	}
	if _, _, e := inspectTree(src); e != nil {
		return Backup{}, e
	}
	latest, e := scan(t)
	if e != nil {
		return Backup{}, e
	}
	found := false
	for _, v := range latest {
		if v.Rel == m.Rel && v.Managed && v.Enabled == m.Enabled {
			found = true
		}
	}
	if !found {
		return Backup{}, errors.New("Mod changed on disk; refresh before removing or updating.")
	}
	if e := ensureDir(t.backupRoot()); e != nil {
		return Backup{}, e
	}
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	d := filepath.Join(t.backupRoot(), id)
	if e := os.Mkdir(d, 0755); e != nil {
		return Backup{}, e
	}
	b := Backup{id, m.Rel, time.Now().Format("2006-01-02 15:04:05")}
	data, _ := json.Marshal(struct {
		Backup
		Disabled bool `json:"disabled,omitempty"`
	}{b, t.Platform == "Emulator" && !m.Enabled})
	if e := os.WriteFile(filepath.Join(d, "backup.json"), data, 0600); e != nil {
		os.RemoveAll(d)
		return Backup{}, e
	}
	if e := os.Rename(src, filepath.Join(d, "mod")); e != nil {
		os.RemoveAll(d)
		return Backup{}, e
	}
	return b, nil
}
func (t Target) backups() ([]Backup, error) {
	var out []Backup
	p := t.backupRoot()
	if !exists(p) {
		return out, nil
	}
	if e := safeDir(p); e != nil {
		return nil, e
	}
	ds, e := os.ReadDir(p)
	if e != nil {
		return nil, e
	}
	for _, d := range ds {
		if !d.IsDir() {
			continue
		}
		q := filepath.Join(p, d.Name())
		if safeDir(q) != nil || safeDir(filepath.Join(q, "mod")) != nil {
			continue
		}
		data, e := os.ReadFile(filepath.Join(q, "backup.json"))
		if e != nil {
			continue
		}
		var b Backup
		if json.Unmarshal(data, &b) == nil && b.ID == d.Name() && validPart(b.ID) && validPart(b.Name) {
			out = append(out, b)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}
func (t Target) restore(b Backup) error {
	dst := filepath.Join(t.Mods, b.Name)
	if t.Platform == "Emulator" && validPart(b.ID) && validPart(b.Name) {
		if safeDir(t.backupRoot()) != nil {
			return fmt.Errorf("Invalid backup root")
		}
		d := filepath.Join(t.backupRoot(), b.ID)
		if e := safeDir(d); e != nil {
			return e
		}
		p := filepath.Join(d, "backup.json")
		if _, e := safeInfo(p); e != nil {
			return e
		}
		data, e := smallRead(p)
		if e != nil {
			return e
		}
		var meta struct {
			Backup
			Disabled bool
		}
		if json.Unmarshal(data, &meta) != nil || meta.Backup != b {
			return fmt.Errorf("Backup metadata mismatch")
		}
		if meta.Disabled {
			if e = ensureDir(t.disabledRoot()); e != nil {
				return e
			}
			dst = filepath.Join(t.disabledRoot(), b.Name)
		}
	}
	return t.restoreTo(b, dst)
}
func (t Target) restoreTo(b Backup, dst string) error {
	if e := t.guard(); e != nil {
		return e
	}
	if !validPart(b.ID) || !validPart(b.Name) {
		return errors.New("Invalid backup")
	}
	if e := safeDir(t.backupRoot()); e != nil {
		return e
	}
	d := filepath.Join(t.backupRoot(), b.ID)
	if e := safeDir(d); e != nil {
		return e
	}
	src := filepath.Join(d, "mod")
	if e := safeDir(src); e != nil {
		return e
	}
	if _, _, e := inspectTree(src); e != nil {
		return e
	}
	if exists(dst) || (t.Platform == "Emulator" && (exists(filepath.Join(t.Mods, b.Name)) || exists(filepath.Join(t.disabledRoot(), b.Name)))) {
		return errors.New("A mod with that name exists. Remove it to backups before restoring.")
	}
	if e := os.Rename(src, dst); e != nil {
		return e
	}
	_ = os.Remove(filepath.Join(d, "backup.json"))
	_ = os.Remove(d)
	return nil
}
