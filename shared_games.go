package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const sharedLibraryMarker = ".nomercimods-shared-library"

// The marker travels with the sole physical library. No junctions, copies of
// trust grants, or overwrites of an independent library are permitted.
func sharedLibraryOwner(e entry) (*entry, error) {
	var owner *entry
	for _, q := range nativeSaveProfileEntries(e) {
		p := filepath.Join(q.Profile.ModsDirectory, sharedLibraryMarker)
		if _, err := os.Lstat(p); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		if err := safeWithin(q.Profile.Directory, p); err != nil {
			return nil, err
		}
		b, err := smallRead(p)
		if err != nil || string(b) != "NoMerciMods shared library v1\n" {
			return nil, fmt.Errorf("Invalid shared library marker")
		}
		if owner != nil {
			return nil, fmt.Errorf("Multiple shared mod libraries found; no files changed")
		}
		v := q
		owner = &v
	}
	return owner, nil
}
func libraryCount(e entry) (int, error) {
	p, err := saveProfilePath(e)
	if err != nil {
		return 0, err
	}
	root := filepath.Join(p, "mods")
	if key(root) != key(e.Profile.ModsDirectory) {
		return 0, fmt.Errorf("Unexpected mods path")
	}
	if _, err = os.Lstat(root); os.IsNotExist(err) {
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	if err = safeWithin(p, root); err != nil {
		return 0, err
	}
	es, err := os.ReadDir(root)
	return len(es), err
}

// Keep native lists in the profile. Preserve all existing entries and fields.
// A new profile inherits the active enable flags. Never transfer trust.
func seedGameModFlags(e entry, ms []Mod, source bool) error {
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
	changed := false
	for _, m := range ms {
		if !m.Managed {
			if !source && m.State != "DISABLED" {
				return fmt.Errorf("Import or remove unregistered mod %s before sharing the library", m.Name)
			}
			continue
		}
		found := false
		for _, it := range l.Items {
			var id string
			_ = json.Unmarshal(it["id"], &id)
			if strings.EqualFold(id, folderListID(m)) || strings.EqualFold(id, m.NativeID) || strings.EqualFold(id, m.Rel) {
				found = true
				break
			}
		}
		if found {
			continue
		}
		// Preserve the original implicit loader state. For ambiguous executable
		// registrations, require an explicit native setting rather than guessing.
		if source && m.State != "" {
			return fmt.Errorf("Set an explicit enabled/disabled state for %s before sharing", m.Name)
		}
		on := (source || fresh) && m.Enabled
		id := folderListID(m)
		if strings.HasSuffix(strings.ToLower(m.Rel), ".lsmod") || strings.HasSuffix(strings.ToLower(m.Rel), ".zip") {
			id = m.NativeID
		}
		a, _ := json.Marshal(id)
		b, _ := json.Marshal(on)
		l.Items = append(l.Items, map[string]json.RawMessage{"id": a, "enabled": b})
		changed = true
	}
	if !changed {
		return nil
	}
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
		return fmt.Errorf("Mod settings appeared; retry")
	}
	return atomicWrite(path, raw)
}
func switchSharedLibrary(from, to entry) error {
	if err := gameClosed(); err != nil {
		return err
	}
	if key(from.Build.DataRoot) != key(to.Build.DataRoot) {
		return fmt.Errorf("Different Longshot data roots")
	}
	if _, err := saveProfilePath(to); err != nil {
		return err
	}
	owner, err := sharedLibraryOwner(from)
	if err != nil {
		return err
	}
	if owner != nil {
		from = *owner
	} else {
		// Migrate existing v3.1 profiles only when there is one unambiguous library.
		var populated *entry
		for _, q := range nativeSaveProfileEntries(from) {
			n, err := libraryCount(q)
			if err != nil {
				return err
			}
			if n > 0 {
				if populated != nil {
					return fmt.Errorf("Multiple existing mod libraries; export or consolidate them before sharing. No files changed")
				}
				v := q
				populated = &v
			}
		}
		if populated != nil {
			from = *populated
		}
	}
	if key(from.Profile.Directory) == key(to.Profile.Directory) {
		return nil
	}
	n, err := libraryCount(to)
	if err != nil {
		return err
	}
	if n != 0 {
		return fmt.Errorf("Destination already has mods; no library overwritten")
	}
	if _, err = libraryCount(from); err != nil {
		return err
	}
	if err = ensureDir(from.Profile.ModsDirectory); err != nil {
		return err
	}
	ms, err := managedMods(from)
	if err != nil {
		return err
	}
	// Validate destination before changing source. Keep source and target flags
	// independent. A failed later move leaves the original mod files intact.
	if err = seedGameModFlags(to, ms, false); err != nil {
		return err
	}
	if err = seedGameModFlags(from, ms, true); err != nil {
		return err
	}
	if err = markCodeChange(from); err != nil {
		return err
	}
	if err = markCodeChange(to); err != nil {
		return err
	}
	marker := filepath.Join(from.Profile.ModsDirectory, sharedLibraryMarker)
	if owner == nil {
		if err = atomicWrite(marker, []byte("NoMerciMods shared library v1\n")); err != nil {
			return err
		}
	}
	if exists(to.Profile.ModsDirectory) {
		if err = os.Remove(to.Profile.ModsDirectory); err != nil {
			return err
		}
	}
	if err = os.Rename(from.Profile.ModsDirectory, to.Profile.ModsDirectory); err != nil {
		return err
	}
	// The rename itself commits ownership; an empty old directory is optional.
	_ = ensureDir(from.Profile.ModsDirectory)
	return nil
}
