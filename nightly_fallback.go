package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Only the known missing-tooling failure warrants the compatibility path.
func missingModTooling(exit int, out []byte) bool {
	return exit == 125 && strings.Contains(strings.ToLower(string(out)), "mod tooling not built in to this builder")
}

var localSlug = regexp.MustCompile(`[^a-z0-9_-]+`)

// This is a content-only package, never a code approval or a trust grant.
// The legacy runtime indexes folders with romfs under HOS_MODS. The manifest
// makes it recognizable as a managed local package as well. No profile list,
// build files or other installed mods are changed by this fallback.
func installLocalRomFS(e entry, source, archiveName string) (string, error) {
	return installLocalRomFSVersion(e, source, archiveName, "")
}
func installLocalRomFSVersion(e entry, source, archiveName, version string) (string, error) {
	if e.Profile == nil {
		return "", fmt.Errorf("No profile selected")
	}
	p := e.Profile.Directory
	root := e.Profile.ModsDirectory
	if key(root) != key(filepath.Join(p, "mods")) {
		return "", fmt.Errorf("Unexpected profile mods folder")
	}
	if err := safeDir(p); err != nil {
		return "", err
	}
	if err := safeDir(source); err != nil {
		return "", err
	}
	for _, n := range []string{"mod.json", "exefs", "cheats", "patches", "textures", "dist", "src"} {
		if exists(filepath.Join(source, n)) {
			return "", fmt.Errorf("%w: this package requires the official Longshot importer (%s)", errPackageUnavailable, n)
		}
	}
	rf := filepath.Join(source, "romfs")
	if err := safeDir(rf); err != nil {
		return "", fmt.Errorf("No standalone RomFS payload: %w", err)
	}
	files, _, err := inspectTree(rf)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("Empty RomFS payload")
	}
	for _, f := range files {
		if forbidden(f) {
			return "", fmt.Errorf("%w: unsupported code-like file in RomFS: %s", errPackageUnavailable, f)
		}
	}
	name := strings.TrimSuffix(filepath.Base(archiveName), filepath.Ext(archiveName))
	slug := strings.Trim(localSlug.ReplaceAllString(strings.ToLower(name), "-"), "-_")
	if len(slug) > 64 {
		slug = strings.TrimRight(slug[:64], "-_")
	}
	if !validPart(slug) {
		return "", fmt.Errorf("Invalid local package name")
	}
	if err = ensureDir(root); err != nil {
		return "", err
	}
	dest := filepath.Join(root, slug)
	id := "local/" + slug
	// Never overwrite an existing folder or a package with the same manifest ID.
	if exists(dest) {
		return "", fmt.Errorf("A mod named %s is already installed; remove it first", slug)
	}
	mods, err := managedMods(e)
	if err != nil {
		return "", err
	}
	for _, m := range mods {
		if strings.EqualFold(m.NativeID, id) || strings.EqualFold(m.Rel, "local~"+slug) || strings.EqualFold(m.Rel, slug) {
			return "", fmt.Errorf("A mod with this ID is already installed: %s", id)
		}
	}
	backup := Target{Platform: "Longshot Nightly", Root: p, Mods: root}.backupRoot()
	if err = ensureDir(backup); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(backup, ".nmm-stage-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err = copyTree(rf, filepath.Join(stage, "romfs")); err != nil {
		return "", err
	}
	if _, ok := versionParts(version); !ok {
		version = "1.0.0"
	} else {
		version = strings.TrimPrefix(strings.TrimPrefix(version, "v"), "V")
	}
	manifest := map[string]any{"id": id, "name": name, "version": version, "permissions": []string{"romfs.provide"}, "nomercimods_local_romfs": true}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(stage, "mod.json"), raw, 0600); err != nil {
		return "", err
	}
	if err = gameClosed(); err != nil {
		return "", err
	}
	if err = safeDir(root); err != nil {
		return "", err
	}
	if exists(dest) {
		return "", fmt.Errorf("Destination appeared during import; nothing overwritten")
	}
	if err = os.Rename(stage, dest); err != nil {
		return "", err
	}
	return name, nil
}

// Restrict fallback management to packages this importer created, with no
// executable, script, cheat or additional capability in the manifest.
func validateLocalRomFS(e entry, m Mod) error {
	if e.Profile == nil || !validPart(m.Rel) || key(e.Profile.ModsDirectory) != key(filepath.Join(e.Profile.Directory, "mods")) {
		return fmt.Errorf("Unexpected mod location")
	}
	p := e.Profile.Directory
	if err := safeDir(p); err != nil {
		return err
	}
	root := e.Profile.ModsDirectory
	if err := safeDir(root); err != nil {
		return err
	}
	mod := filepath.Join(root, m.Rel)
	if err := safeDir(mod); err != nil {
		return err
	}
	mf := filepath.Join(mod, "mod.json")
	if _, err := safeInfo(mf); err != nil {
		return err
	}
	raw, err := smallRead(mf)
	if err != nil {
		return err
	}
	var v struct {
		ID          string
		Local       bool `json:"nomercimods_local_romfs"`
		Permissions []string
		Runtime     string
	}
	if json.Unmarshal(raw, &v) != nil || !v.Local || v.ID != "local/"+m.Rel || v.Runtime != "" || len(v.Permissions) != 1 || v.Permissions[0] != "romfs.provide" {
		return fmt.Errorf("Use the official Longshot Launcher to manage this package; the local fallback is only for file-only imports made by this manager")
	}
	es, err := os.ReadDir(mod)
	if err != nil {
		return err
	}
	for _, f := range es {
		if f.Name() != "romfs" && f.Name() != "mod.json" {
			return fmt.Errorf("Package changed; use the official launcher")
		}
	}
	rf := filepath.Join(mod, "romfs")
	if err = safeDir(rf); err != nil {
		return err
	}
	files, _, err := inspectTree(rf)
	if err != nil {
		return err
	}
	for _, f := range files {
		if forbidden(f) {
			return fmt.Errorf("Package contains unsupported code-like files")
		}
	}
	return nil
}
func localRomFSAction(e entry, m Mod, op string) error {
	if err := validateLocalRomFS(e, m); err != nil {
		return err
	}
	return localContentAction(e, m, op)
}
func localContentAction(e entry, m Mod, op string) error {
	p := e.Profile.Directory
	root := e.Profile.ModsDirectory
	mod := filepath.Join(root, m.Rel)
	t := Target{Platform: "Longshot Nightly", Root: p, Mods: root}
	switch op {
	case "enable", "disable":
		l, err := readList(t)
		if err != nil {
			return err
		}
		listPath := filepath.Join(p, "mods.json")
		if l == nil {
			l = &LoaderList{Path: listPath, Raw: map[string]json.RawMessage{}}
			l.set(m.Rel, op == "enable")
			l.Raw["mods"], err = json.Marshal(l.Items)
			if err != nil {
				return err
			}
			b, err := json.MarshalIndent(l.Raw, "", "  ")
			if err != nil {
				return err
			}
			if exists(listPath) {
				return fmt.Errorf("Profile list appeared during update; retry")
			}
			return atomicWrite(listPath, b)
		}
		if key(l.Path) != key(listPath) {
			return fmt.Errorf("Unexpected profile list location")
		}
		l.set(m.Rel, op == "enable")
		return l.write(t)
	case "remove":
		backup := t.backupRoot()
		if err := ensureDir(backup); err != nil {
			return err
		}
		folder, err := os.MkdirTemp(backup, "local-romfs-")
		if err != nil {
			return err
		}
		if err = os.Rename(mod, filepath.Join(folder, m.Rel)); err != nil {
			os.Remove(folder)
			return err
		}
		return nil
	default:
		return fmt.Errorf("Unsupported local mod action")
	}
}

// Update only a manager-created file-only package. Keep its manifest ID and
// loader order/enable state, and preserve the previous package outside mods.
func updateLocalGB(e entry, archive string, m Mod, version string) error {
	if err := gameClosed(); err != nil {
		return err
	}
	if err := validateLocalRomFS(e, m); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "nmm-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err = unpackArchive(archive, tmp); err != nil {
		return err
	}
	roots := modRoots(tmp)
	if len(roots) != 1 {
		return fmt.Errorf("Update needs exactly one RomFS package; no files changed")
	}
	src := roots[0]
	if err = checkPlainRomFS(src); err != nil {
		return err
	}
	p := e.Profile.Directory
	root := e.Profile.ModsDirectory
	dest := filepath.Join(root, m.Rel)
	raw, err := smallRead(filepath.Join(dest, "mod.json"))
	if err != nil {
		return err
	}
	var manifest map[string]any
	if err = json.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	if version != "" {
		manifest["version"] = version
	}
	raw, err = json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	backup := Target{Platform: "Longshot Nightly", Root: p, Mods: root}.backupRoot()
	if err = ensureDir(backup); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(backup, ".nmm-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = copyTree(filepath.Join(src, "romfs"), filepath.Join(stage, "romfs")); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(stage, "mod.json"), raw, 0600); err != nil {
		return err
	}
	if err = validateLocalRomFS(e, m); err != nil {
		return err
	}
	prev, err := os.MkdirTemp(backup, "previous-mod-")
	if err != nil {
		return err
	}
	old := filepath.Join(prev, m.Rel)
	if err = os.Rename(dest, old); err != nil {
		os.Remove(prev)
		return err
	}
	if err = os.Rename(stage, dest); err != nil {
		if !exists(dest) {
			if rb := os.Rename(old, dest); rb != nil {
				return fmt.Errorf("Update failed; original preserved at %s: %v", old, rb)
			}
		}
		return err
	}
	return nil
}
func checkPlainRomFS(source string) error {
	for _, n := range []string{"mod.json", "exefs", "cheats", "patches", "textures", "dist", "src"} {
		if exists(filepath.Join(source, n)) {
			return fmt.Errorf("%w: this package requires the official Longshot importer (%s)", errPackageUnavailable, n)
		}
	}
	rf := filepath.Join(source, "romfs")
	if err := safeDir(rf); err != nil {
		return err
	}
	files, _, err := inspectTree(rf)
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return fmt.Errorf("Empty RomFS payload")
	}
	for _, f := range files {
		if forbidden(f) {
			return fmt.Errorf("%w: unsupported code-like file in RomFS: %s", errPackageUnavailable, f)
		}
	}
	return nil
}
