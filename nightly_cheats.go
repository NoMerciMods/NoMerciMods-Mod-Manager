package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const runtimeCheatKind = "Runtime cheats"
const runtimeCheatMarker = ".nomercimods-runtime-cheats"
const cheatBuild = "E0F3CCFAF50065AE4EA01EB5AEB13B1A45DA3348"

var cheatWord = regexp.MustCompile(`^[0-9a-fA-F]{8}$`)
var localCheatID = regexp.MustCompile(`^local/[a-z0-9][a-z0-9_-]{0,63}$`)

// Only the simple documented Atmosphere layout qualifies. Mixed packages,
// executable patches, native scripts and additional manifest capabilities are
// never converted to this route. The runtime decides which cheats it supports.
func cheatOnly(root string) bool {
	return dirExists(filepath.Join(root, "cheats")) && !exists(filepath.Join(root, "exefs")) && !exists(filepath.Join(root, "romfs"))
}
func inspectRuntimeCheats(root string, installed bool) (map[string][]byte, managedManifest, error) {
	bad := func(s string) (map[string][]byte, managedManifest, error) {
		return nil, managedManifest{}, fmt.Errorf("%w: runtime cheat package: %s", errPackageUnavailable, s)
	}
	if !cheatOnly(root) {
		return bad("not a cheat-only package")
	}
	if err := safeDir(root); err != nil {
		return nil, managedManifest{}, err
	}
	files, size, err := inspectTree(root)
	if err != nil {
		return nil, managedManifest{}, err
	}
	if len(files) > 32 || size > 2<<20 {
		return bad("package exceeds text-only limits")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, managedManifest{}, err
	}
	for _, x := range entries {
		if x.IsDir() && x.Name() != "cheats" {
			return bad("unexpected folder: " + x.Name())
		}
	}
	payload := map[string][]byte{}
	var m managedManifest
	count := 0
	for _, f := range files {
		b, err := smallRead(filepath.Join(root, filepath.FromSlash(f)))
		if err != nil {
			return nil, m, err
		}
		switch {
		case f == "mod.json":
			var raw map[string]json.RawMessage
			if json.Unmarshal(b, &raw) != nil || raw == nil {
				return bad("invalid manifest")
			}
			for k := range raw {
				switch k {
				case "id", "name", "version", "author", "description", "game", "permissions":
				default:
					return bad("manifest declares unsupported field: " + k)
				}
			}
			m, err = parseManifest(b)
			if err != nil || !localCheatID.MatchString(m.ID) || !validPart(strings.TrimPrefix(m.ID, "local/")) {
				return bad("expected a valid local manifest ID")
			}
			if g, ok := raw["game"]; ok {
				var game struct {
					Builds []string `json:"builds"`
				}
				if json.Unmarshal(g, &game) != nil {
					return bad("invalid game build list")
				}
				match := false
				for _, v := range game.Builds {
					if strings.EqualFold(v, cheatBuild) {
						match = true
					}
				}
				if !match {
					return bad("manifest does not list the supported game build")
				}
			}
			// Permissions are declarations, not approvals. Preserve the supplied bytes;
			// never synthesize a grant or edit trust settings.
			if p, ok := raw["permissions"]; ok {
				var perms []string
				if json.Unmarshal(p, &perms) != nil {
					return bad("invalid permissions")
				}
				for _, v := range perms {
					if v != "exefs" {
						return bad("additional permission requires official importer: " + v)
					}
				}
			}
		case strings.HasPrefix(f, "cheats/"):
			if !strings.EqualFold(f, "cheats/"+cheatBuild[:16]+".txt") {
				return bad("unsupported cheat filename/build ID: " + f)
			}
			if !validCheatText(b) {
				return bad("invalid Atmosphere cheat text: " + f)
			}
			count++
		case strings.EqualFold(f, "README.txt"), strings.EqualFold(f, "README.md"), strings.EqualFold(f, "LICENSE.txt"):
			// inert documentation
		case installed && f == runtimeCheatMarker:
			if string(b) != "1\n" {
				return bad("invalid local receipt")
			}
			continue
		default:
			return bad("unexpected file: " + f)
		}
		payload[f] = b
	}
	if count != 1 {
		return bad("expected one matching cheat text file")
	}
	return payload, m, nil
}
func validCheatText(b []byte) bool {
	// Text-format sanity only, not proof of safe addresses or supported opcodes.
	if bytes.IndexByte(b, 0) >= 0 {
		return false
	}
	header, words := false, false
	for _, l := range strings.Split(strings.TrimPrefix(string(b), "\ufeff"), "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if strings.HasPrefix(l, "[") && strings.HasSuffix(l, "]") && len(l) > 2 {
			header = true
			continue
		}
		// Master blocks execute automatically; leave these to the official importer.
		if !header {
			return false
		}
		for _, w := range strings.Fields(l) {
			if !cheatWord.MatchString(w) {
				return false
			}
			words = true
		}
	}
	return header && words
}

// The release notes for nightly-591 and stable 3.1.0 list runtime Atmosphere
// support. Older or unrecognized builds stay on the original import route.
func runtimeCheatsSupported(e entry) bool {
	v := strings.ToLower(e.Build.Version)
	if nightly.MatchString(v) {
		parts := strings.Split(v, "-")
		n, err := strconv.Atoi(parts[1])
		return err == nil && n >= 591
	}
	if stable.MatchString(v) {
		return v == "v3.1.0" || v == "3.1.0" || newerGB(v, "3.1.0")
	}
	return false
}
func runtimeCheatTarget(e entry) (Target, error) {
	if e.Profile == nil || !e.Build.ManagedProfile || key(e.Profile.ModsDirectory) != key(filepath.Join(e.Profile.Directory, "mods")) {
		return Target{}, fmt.Errorf("Invalid runtime cheat profile")
	}
	if err := safeWithin(e.Build.DataRoot, e.Profile.Directory); err != nil {
		return Target{}, err
	}
	if !managedID.MatchString(e.Profile.ID) || key(e.Profile.Directory) != key(filepath.Join(e.Build.DataRoot, "profiles", e.Profile.ID)) {
		return Target{}, fmt.Errorf("Unexpected profile path")
	}
	return Target{Platform: "Longshot Nightly", Root: e.Profile.Directory, Mods: e.Profile.ModsDirectory}, nil
}
func installRuntimeCheats(e entry, source, archiveName, version string) (string, error) {
	t, err := runtimeCheatTarget(e)
	if err != nil {
		return "", err
	}
	if !runtimeCheatsSupported(e) {
		return "", fmt.Errorf("Runtime cheat support is not verified for this build")
	}
	payload, m, err := inspectRuntimeCheats(source, false)
	if err != nil {
		return "", err
	}
	if m.ID == "" {
		name := strings.TrimSuffix(filepath.Base(archiveName), filepath.Ext(archiveName))
		slug := strings.Trim(localSlug.ReplaceAllString(strings.ToLower(name), "-"), "-_")
		if len(slug) > 64 {
			slug = strings.TrimRight(slug[:64], "-_")
		}
		if _, ok := versionParts(version); !ok {
			version = "1.0.0"
		} else {
			version = strings.TrimLeft(version, "vV")
		}
		m = managedManifest{ID: "local/" + slug, Name: name, Version: version}
		if !localCheatID.MatchString(m.ID) || !validPart(slug) {
			return "", fmt.Errorf("Invalid cheat package name")
		}
		payload["mod.json"], err = json.MarshalIndent(map[string]any{"id": m.ID, "name": m.Name, "version": m.Version, "game": map[string]any{"builds": []string{cheatBuild}}}, "", "  ")
		if err != nil {
			return "", err
		}
	}
	slug := strings.TrimPrefix(m.ID, "local/")
	dest := filepath.Join(t.Mods, slug)
	if err = gameClosed(); err != nil {
		return "", err
	}
	if err = ensureDir(t.Mods); err != nil {
		return "", err
	}
	ms, err := managedMods(e)
	if err != nil {
		return "", err
	}
	for _, v := range ms {
		if strings.EqualFold(v.NativeID, m.ID) || strings.EqualFold(v.Rel, slug) || strings.EqualFold(v.Rel, "local~"+slug) {
			return "", fmt.Errorf("A mod with this ID is already installed: %s", m.ID)
		}
	}
	if exists(dest) {
		return "", fmt.Errorf("Destination already exists; no files overwritten")
	}
	if err = ensureDir(t.backupRoot()); err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(t.backupRoot(), ".nmm-cheats-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err = os.Mkdir(filepath.Join(stage, "cheats"), 0700); err != nil {
		return "", err
	}
	payload[runtimeCheatMarker] = []byte("1\n")
	for f, b := range payload {
		if err = os.WriteFile(filepath.Join(stage, filepath.FromSlash(f)), b, 0600); err != nil {
			return "", err
		}
	}
	if err = gameClosed(); err != nil {
		return "", err
	}
	if err = safeDir(t.Mods); err != nil {
		return "", err
	}
	if exists(dest) {
		return "", fmt.Errorf("Destination appeared; no files overwritten")
	}
	if err = os.Rename(stage, dest); err != nil {
		return "", err
	}
	verify := func() error {
		for f, b := range payload {
			p := filepath.Join(dest, filepath.FromSlash(f))
			if err := safeWithin(dest, p); err != nil {
				return err
			}
			got, err := smallRead(p)
			if err != nil || !bytes.Equal(got, b) {
				return fmt.Errorf("Runtime cheat verification failed: %s", f)
			}
		}
		return nil
	}
	if err = verify(); err != nil {
		if rb := os.Rename(dest, stage); rb != nil {
			return "", fmt.Errorf("%v; rollback failed: %v", err, rb)
		}
		return "", err
	}
	return m.Name, nil
}
func validateLocalCheats(e entry, m Mod) error {
	t, err := runtimeCheatTarget(e)
	if err != nil {
		return err
	}
	if !validPart(m.Rel) || !m.Managed {
		return fmt.Errorf("Invalid runtime cheat selection")
	}
	if err = safeDir(t.Mods); err != nil {
		return err
	}
	d := filepath.Join(t.Mods, m.Rel)
	marker := filepath.Join(d, runtimeCheatMarker)
	if !regular(marker) {
		return fmt.Errorf("Not a manager-installed runtime cheat")
	}
	_, v, err := inspectRuntimeCheats(d, true)
	if err != nil {
		return err
	}
	if v.ID != "local/"+m.Rel {
		return fmt.Errorf("Runtime cheat ID changed")
	}
	return nil
}
