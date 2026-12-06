package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func filterLibrary(ms []Mod, query string, display func(Mod) string) []Mod {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return ms
	}
	var out []Mod
	for _, m := range ms {
		if strings.Contains(strings.ToLower(display(m)+" "+m.Name+" "+m.Rel), q) {
			out = append(out, m)
		}
	}
	return out
}
func selectedLibrary(ms []Mod, rel string) (Mod, bool) {
	for _, m := range ms {
		if m.Rel == rel {
			return m, true
		}
	}
	if len(ms) > 0 {
		return ms[0], true
	}
	return Mod{}, false
}
func aliasPath(root string) string { return filepath.Join(root, ".nomercimods-display-names.json") }
func readAliases(root string) (map[string]string, error) {
	a := map[string]string{}
	if root == "" {
		return a, nil
	}
	p := aliasPath(root)
	if !exists(p) {
		return a, nil
	}
	if _, err := safeInfo(p); err != nil {
		return nil, err
	}
	b, err := smallRead(p)
	if err != nil {
		return nil, err
	}
	if json.Unmarshal(b, &a) != nil || a == nil {
		return nil, fmt.Errorf("Invalid display names file")
	}
	return a, nil
}
func saveAlias(root, rel, name string) error {
	if err := safeDir(root); err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 120 || strings.ContainsAny(name, "\r\n\x00") {
		return fmt.Errorf("Enter a display name between 1 and 120 characters")
	}
	a, err := readAliases(root)
	if err != nil {
		return err
	}
	a[rel] = name
	b, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return err
	}
	return atomicWrite(aliasPath(root), b)
}

// Change the profile's ordered list, retaining all unknown fields and entries.
// Unregistered packages can only be added if our file-only importer owns them.
func reorderNightly(e entry, rel string, delta int) error {
	if delta != 1 && delta != -1 {
		return fmt.Errorf("Invalid move")
	}
	if err := gameClosed(); err != nil {
		return err
	}
	if e.Profile == nil || key(e.Profile.ModsDirectory) != key(filepath.Join(e.Profile.Directory, "mods")) {
		return fmt.Errorf("Invalid profile")
	}
	ms, err := managedMods(e)
	if err != nil {
		return err
	}
	i := -1
	for k, m := range ms {
		if m.Rel == rel {
			i = k
			break
		}
	}
	j := i + delta
	if i < 0 || j < 0 || j >= len(ms) {
		return fmt.Errorf("Select a mod with a neighboring row")
	}
	if !ms[i].Managed || !ms[j].Managed {
		return fmt.Errorf("Cannot move an unverified package")
	}
	// Reordering two code packages may change the compiled executable. Use official tooling.
	if ms[i].Kind != "RomFS" && ms[j].Kind != "RomFS" {
		return fmt.Errorf("Use Longshot to reorder code mods and rebuild")
	}
	t := Target{Platform: "Longshot Nightly", Root: e.Profile.Directory, Mods: e.Profile.ModsDirectory}
	l, err := readList(t)
	if err != nil {
		return err
	}
	path := filepath.Join(t.Root, "mods.json")
	fresh := l == nil
	if fresh {
		l = &LoaderList{Path: path, Raw: map[string]json.RawMessage{}}
	} else if key(l.Path) != key(path) {
		return fmt.Errorf("Unexpected mod list location")
	}
	indices := map[string]int{}
	for k, it := range l.Items {
		var id string
		_ = json.Unmarshal(it["id"], &id)
		indices[strings.ToLower(id)] = k
	}
	// Preserve runtime order for every already registered entry. Append only known local RomFS packages in scan order.
	seen := map[string]bool{}
	positions := map[string]int{}
	for _, m := range ms {
		id := strings.ToLower(m.NativeID)
		if id == "" || seen[id] {
			return fmt.Errorf("Unknown or duplicate manifest ID; use Longshot to reorder")
		}
		seen[id] = true
		idx, ok := indices[id]
		if !ok {
			if err := validateLocalRomFS(e, m); err != nil {
				return fmt.Errorf("Unregistered mod %s: use Longshot to set its order first", m.Name)
			}
			a, _ := json.Marshal(m.NativeID)
			b, _ := json.Marshal(m.Enabled)
			idx = len(l.Items)
			l.Items = append(l.Items, map[string]json.RawMessage{"id": a, "enabled": b})
			indices[id] = idx
		}
		positions[m.Rel] = idx
	}
	a, b := positions[ms[i].Rel], positions[ms[j].Rel]
	l.Items[a], l.Items[b] = l.Items[b], l.Items[a]
	if !fresh {
		return l.write(t)
	}
	l.Raw["mods"], err = json.Marshal(l.Items)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(l.Raw, "", "  ")
	if err != nil {
		return err
	}
	if exists(path) {
		return fmt.Errorf("Profile list changed; retry")
	}
	if err := safeDir(t.Root); err != nil {
		return err
	}
	return atomicWrite(path, raw)
}

// Import folders through the same checked ZIP importer, never through an executable.
func folderArchive(p string) (string, func(), error) {
	if err := safeDir(p); err != nil {
		return "", func() {}, err
	}
	dir, err := os.MkdirTemp("", "nmm-folder-")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	name := filepath.Base(p)
	if strings.EqualFold(name, "romfs") {
		name = filepath.Base(filepath.Dir(p))
	}
	dst := filepath.Join(dir, cleanName(name)+".zip")
	if err = zipFolder(p, dst); err != nil {
		cleanup()
		return "", func() {}, err
	}
	return dst, cleanup, nil
}

func zipFolder(root, dst string) error {
	files, size, err := inspectTree(root)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("Empty mod folder")
	}
	if len(files) > maxFiles || size > 4<<30 {
		return fmt.Errorf("Folder exceeds 4 GiB archive staging limit")
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	z := zip.NewWriter(f)
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return safeDir(p)
		}
		i, err := safeInfo(p)
		if err != nil {
			return err
		}
		if !i.Mode().IsRegular() {
			return fmt.Errorf("Unsupported file")
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		if strings.EqualFold(filepath.Base(root), "romfs") {
			rel = filepath.Join("romfs", rel)
		}
		w, err := z.Create(filepath.ToSlash(rel))
		if err != nil {
			return err
		}
		r, err := os.Open(p)
		if err != nil {
			return err
		}
		defer r.Close()
		_, err = io.Copy(w, r)
		return err
	})
	ze := z.Close()
	fe := f.Close()
	if err != nil {
		return err
	}
	if ze != nil {
		return ze
	}
	return fe
}
