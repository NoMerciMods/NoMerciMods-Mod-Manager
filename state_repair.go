package main

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
)

// Legacy Nightly derives the code patch ID from its installed folder, not the manifest slug.
func folderListID(m Mod) string { return "local/" + filepath.ToSlash(m.Rel) }
func patchStateFallback(e entry, m Mod, op string) error {
	if op != "enable" && op != "disable" {
		return fmt.Errorf("Only switching installed patches is supported by this fallback")
	}
	if e.Profile == nil || !m.Managed || !validPart(m.Rel) || key(e.Profile.ModsDirectory) != key(filepath.Join(e.Profile.Directory, "mods")) {
		return fmt.Errorf("Invalid managed patch location")
	}
	if err := safeDir(e.Profile.Directory); err != nil {
		return err
	}
	if err := safeDir(e.Profile.ModsDirectory); err != nil {
		return err
	}
	root := filepath.Join(e.Profile.ModsDirectory, m.Rel)
	if err := safeDir(root); err != nil {
		return err
	}
	id := managedModID(e, m)
	if !strings.HasPrefix(strings.ToLower(id), "local/") {
		return fmt.Errorf("Not an installed local patch package")
	}
	files, _, err := inspectTree(filepath.Join(root, "exefs"))
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("No ExeFS patches found")
	}
	for _, f := range files {
		ext := strings.ToLower(filepath.Ext(f))
		if ext != ".ips" && ext != ".pchtxt" {
			return fmt.Errorf("Unsupported ExeFS file: %s", f)
		}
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
	// Match runtime folder ID and preserve a previously registered manifest alias if present.
	on := op == "enable"
	for _, it := range l.Items {
		var s string
		_ = json.Unmarshal(it["id"], &s)
		if strings.EqualFold(s, id) || strings.EqualFold(s, m.Rel) {
			it["enabled"], _ = json.Marshal(on)
		}
	}
	l.set(m.Rel, on)
	// Mark before writing: a failed write can require a harmless extra rebuild, never a stale launch.
	if err = markCodeChange(e); err != nil {
		return err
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
		return fmt.Errorf("Profile list appeared; retry")
	}
	return atomicWrite(path, raw)
}

// Use only the verified profile and the installed builder's documented protocol.
func rebuildInfo(raw []byte, profile string) (int, bool, error) {
	if err := verifyProfileInfo(raw, profile); err != nil {
		return 0, false, err
	}
	for _, line := range strings.Split(strings.TrimPrefix(string(raw), "\ufeff"), "\n") {
		var v struct {
			Type     string
			Protocol int
			Profile  struct {
				Dir    string
				Exists bool
			}
			Build struct {
				UpToDate *bool `json:"up_to_date"`
			}
		}
		if json.Unmarshal([]byte(line), &v) != nil || v.Type != "info" || !v.Profile.Exists || key(v.Profile.Dir) != key(profile) {
			continue
		}
		if v.Protocol == 0 {
			v.Protocol = 1
		}
		if v.Protocol != 1 && v.Protocol != 2 {
			return 0, false, fmt.Errorf("Unsupported builder protocol %d", v.Protocol)
		}
		return v.Protocol, v.Build.UpToDate != nil && *v.Build.UpToDate, nil
	}
	return 0, false, fmt.Errorf("No matching builder info")
}
func rebuildArgs(protocol int, profile string) []string {
	op := "update"
	if protocol == 2 {
		op = "build"
	}
	return []string{op, "--profile", profile, "--output", "json"}
}
