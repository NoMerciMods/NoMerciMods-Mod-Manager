package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const autoplayerID = "local/nomercimods_ocarina_autoplayer"
const autoplayerFolder = "local~nomercimods_ocarina_autoplayer"

func autoplayerPatchManifest(root string) bool {
	b, err := smallRead(filepath.Join(root, "mod.json"))
	if err != nil {
		return false
	}
	m, err := parseManifest(b)
	return err == nil && strings.EqualFold(m.ID, autoplayerID) && dirExists(filepath.Join(root, "exefs"))
}

// IPS32 and classic IPS are data patches, not runtime cheats or executable modules.
func validAutoplayerIPS(b []byte) bool {
	if bytes.HasPrefix(b, []byte("IPS32")) {
		return validTrainerIPS(b)
	}
	if !bytes.HasPrefix(b, []byte("PATCH")) {
		return false
	}
	n := 0
	for i := 5; i+3 <= len(b); {
		if bytes.Equal(b[i:i+3], []byte("EOF")) {
			return n > 0 && i+3 == len(b)
		}
		if i+5 > len(b) {
			return false
		}
		off := uint64(b[i])<<16 | uint64(b[i+1])<<8 | uint64(b[i+2])
		l := int(binary.BigEndian.Uint16(b[i+3 : i+5]))
		i += 5
		if l == 0 {
			if i+3 > len(b) {
				return false
			}
			l = int(binary.BigEndian.Uint16(b[i : i+2]))
			if l == 0 {
				return false
			}
			i += 3
		} else {
			if i+l > len(b) {
				return false
			}
			i += l
		}
		if off+uint64(l) > 1<<24 {
			return false
		}
		n++
	}
	return false
}

func inspectAutoplayerPatch(root string) (map[string][]byte, error) {
	if err := safeDir(root); err != nil {
		return nil, err
	}
	fs, size, err := inspectTree(root)
	if err != nil {
		return nil, err
	}
	if len(fs) < 2 || len(fs) > 64 || size > 32<<20 {
		return nil, fmt.Errorf("Unexpected Autoplayer package size")
	}
	payload := map[string][]byte{}
	paths := newArchivePaths()
	patch := false
	for _, f := range fs {
		if err = paths.add(strings.Split(f, "/"), false); err != nil {
			return nil, err
		}
		p := filepath.Join(root, filepath.FromSlash(f))
		if err = safeWithin(root, p); err != nil {
			return nil, err
		}
		i, er := safeInfo(p)
		if er != nil || i.Size() > 16<<20 {
			return nil, fmt.Errorf("Unsafe Autoplayer file: %s", f)
		}
		b, er := os.ReadFile(p)
		if er != nil {
			return nil, er
		}
		switch {
		case f == "mod.json":
			var raw map[string]json.RawMessage
			if json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), &raw) != nil || raw == nil {
				return nil, fmt.Errorf("Invalid Autoplayer manifest")
			}
			for k := range raw {
				switch k {
				case "id", "name", "version", "author", "description", "game", "permissions":
				default:
					return nil, fmt.Errorf("Unsupported Autoplayer manifest field: %s", k)
				}
			}
			m, er := parseManifest(b)
			if er != nil || !strings.EqualFold(m.ID, autoplayerID) {
				return nil, fmt.Errorf("Unexpected Autoplayer ID")
			}
			if g, ok := raw["game"]; ok {
				var v struct {
					Builds []string `json:"builds"`
				}
				if json.Unmarshal(g, &v) != nil {
					return nil, fmt.Errorf("Invalid Autoplayer build metadata")
				}
				if len(v.Builds) > 0 {
					match := false
					for _, id := range v.Builds {
						match = match || strings.EqualFold(id, cheatBuild)
					}
					if !match {
						return nil, fmt.Errorf("Autoplayer game build mismatch")
					}
				}
			}
			if p, ok := raw["permissions"]; ok {
				var ps []string
				if json.Unmarshal(p, &ps) != nil {
					return nil, fmt.Errorf("Invalid Autoplayer permissions")
				}
				for _, v := range ps {
					if v != "exefs" && v != "romfs" && v != "romfs.provide" {
						return nil, fmt.Errorf("Unsupported Autoplayer permission: %s", v)
					}
				}
			}
		case strings.EqualFold(f, "exefs/"+cheatBuild+".ips"):
			if patch || len(b) > 2<<20 || !validAutoplayerIPS(b) {
				return nil, fmt.Errorf("Invalid Autoplayer IPS patch")
			}
			patch = true
		case strings.HasPrefix(f, "romfs/") && !forbidden(f):
			if len(b) == 0 {
				return nil, fmt.Errorf("Empty Autoplayer resource: %s", f)
			}
		case strings.EqualFold(f, "README.txt"), strings.EqualFold(f, "README.md"), strings.EqualFold(f, "LICENSE.txt"):
		default:
			return nil, fmt.Errorf("Unexpected Autoplayer file: %s", f)
		}
		payload[f] = b
	}
	if !patch || payload["mod.json"] == nil {
		return nil, fmt.Errorf("Missing Autoplayer patch or manifest")
	}
	return payload, nil
}

func autoplayerTarget(e entry) (Target, error) {
	t, err := runtimeCheatTarget(e)
	if err != nil {
		return t, err
	}
	parts := strings.Split(strings.ToLower(e.Build.Version), "-")
	if len(parts) < 3 || parts[0] != "nightly" {
		return t, fmt.Errorf("Direct Autoplayer staging requires a supported managed Nightly build")
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < 908 {
		return t, fmt.Errorf("Direct Autoplayer staging requires Nightly 908 or newer")
	}
	return t, nil
}
func autoplayerList(t Target) (*LoaderList, bool, error) {
	l, err := readList(t)
	if err != nil {
		return nil, false, err
	}
	path := filepath.Join(t.Root, "mods.json")
	if l == nil {
		return &LoaderList{Path: path, Raw: map[string]json.RawMessage{}}, true, nil
	}
	if key(l.Path) != key(path) {
		return nil, false, fmt.Errorf("Unexpected profile mod list location")
	}
	return l, false, nil
}
func autoplayerListMatch(it map[string]json.RawMessage, rel string) bool {
	var id string
	_ = json.Unmarshal(it["id"], &id)
	return strings.EqualFold(id, autoplayerID) || strings.EqualFold(id, "local/"+rel) || strings.EqualFold(id, rel)
}
func setAutoplayerList(l *LoaderList, rel string, on bool) {
	for _, it := range l.Items {
		if autoplayerListMatch(it, rel) {
			it["enabled"], _ = json.Marshal(on)
		}
	}
	l.set(rel, on)
}
func writeAutoplayerList(t Target, l *LoaderList, fresh bool) error {
	if !fresh {
		return l.write(t)
	}
	var err error
	l.Raw["mods"], err = json.Marshal(l.Items)
	if err != nil {
		return err
	}
	raw, err := json.MarshalIndent(l.Raw, "", "  ")
	if err != nil {
		return err
	}
	// Exclusive creation avoids replacing a newly created profile list.
	f, err := os.OpenFile(l.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if _, err = f.Write(raw); err == nil {
		err = f.Sync()
	}
	if er := f.Close(); err == nil {
		err = er
	}
	if err != nil {
		_ = os.Remove(l.Path)
	}
	return err
}
func stageAutoplayerPatch(e entry, src string) error {
	t, err := autoplayerTarget(e)
	if err != nil {
		return err
	}
	payload, err := inspectAutoplayerPatch(src)
	if err != nil {
		return err
	}
	if err = gameClosed(); err != nil {
		return err
	}
	l, fresh, err := autoplayerList(t)
	if err != nil {
		return err
	}
	ms, err := managedMods(e)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if strings.EqualFold(m.NativeID, autoplayerID) || strings.EqualFold(m.Rel, autoplayerFolder) || strings.EqualFold(m.Rel, strings.TrimPrefix(autoplayerID, "local/")) {
			return fmt.Errorf("Autoplayer already installed; remove the existing version first")
		}
	}
	if err = ensureDir(t.Mods); err != nil {
		return err
	}
	dest := filepath.Join(t.Mods, autoplayerFolder)
	if exists(dest) {
		return fmt.Errorf("Autoplayer destination exists; no files overwritten")
	}
	if err = ensureDir(t.backupRoot()); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(t.backupRoot(), ".nmm-autoplayer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for f, b := range payload {
		p := filepath.Join(stage, filepath.FromSlash(f))
		if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return err
		}
		if err = os.WriteFile(p, b, 0600); err != nil {
			return err
		}
	}
	if err = gameClosed(); err != nil {
		return err
	}
	if err = safeDir(t.Mods); err != nil {
		return err
	}
	if exists(dest) {
		return fmt.Errorf("Autoplayer destination appeared; nothing overwritten")
	}
	// Code changes must be verified by the existing build-on-launch mechanism.
	if err = markCodeChange(e); err != nil {
		return err
	}
	if err = os.Rename(stage, dest); err != nil {
		return err
	}
	rollback := func(cause error) error {
		if rb := os.Rename(dest, stage); rb != nil {
			return fmt.Errorf("%v; rollback failed: %v", cause, rb)
		}
		return cause
	}
	got, err := inspectAutoplayerPatch(dest)
	if err != nil {
		return rollback(err)
	}
	for f, b := range payload {
		if !bytes.Equal(got[f], b) {
			return rollback(fmt.Errorf("Autoplayer verification failed: %s", f))
		}
	}
	setAutoplayerList(l, autoplayerFolder, true)
	if err = writeAutoplayerList(t, l, fresh); err != nil {
		return rollback(err)
	}
	// Verify effective registration against the same scanner the UI uses.
	ms, err = managedMods(e)
	if err != nil {
		return fmt.Errorf("Autoplayer staged and registered; rescan failed: %w", err)
	}
	for _, m := range ms {
		if m.Rel == autoplayerFolder && m.NativeID == autoplayerID && m.Enabled {
			return nil
		}
	}
	return fmt.Errorf("Autoplayer staged; registration could not be verified; refresh My Mods before launching")
}

// Match only this installed package. No builder import, trust or executable writes.
func autoplayerPatchAction(e entry, m Mod, op string) error {
	t, err := autoplayerTarget(e)
	if err != nil {
		return err
	}
	if !m.Managed || !validPart(m.Rel) || !strings.EqualFold(m.NativeID, autoplayerID) {
		return fmt.Errorf("Invalid Autoplayer selection")
	}
	root := filepath.Join(t.Mods, m.Rel)
	if err = safeWithin(t.Mods, root); err != nil {
		return err
	}
	if !dirExists(root) || !strings.EqualFold(managedModID(e, m), autoplayerID) {
		return fmt.Errorf("Autoplayer identity changed; refresh and retry")
	}
	if err = gameClosed(); err != nil {
		return err
	}
	if op == "enable" || op == "disable" {
		if _, err = inspectAutoplayerPatch(root); err != nil {
			return err
		}
		return patchStateFallback(e, m, op)
	}
	if op != "remove" {
		return fmt.Errorf("Unsupported Autoplayer action")
	}
	if _, _, err = inspectTree(root); err != nil {
		return err
	}
	l, fresh, err := autoplayerList(t)
	if err != nil {
		return err
	}
	if err = ensureDir(t.backupRoot()); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(t.backupRoot(), "autoplayer-removed-")
	if err != nil {
		return err
	}
	if err = gameClosed(); err != nil {
		os.Remove(dir)
		return err
	}
	if err = markCodeChange(e); err != nil {
		os.Remove(dir)
		return err
	}
	archived := filepath.Join(dir, m.Rel)
	if err = os.Rename(root, archived); err != nil {
		os.Remove(dir)
		return err
	}
	if !fresh {
		// Preserve other mods, order, and all approval metadata. Disable matching entries
		// instead of deleting grants that the loader may retain for a later reinstall.
		changed := false
		for _, it := range l.Items {
			if autoplayerListMatch(it, m.Rel) {
				it["enabled"], _ = json.Marshal(false)
				changed = true
			}
		}
		if changed {
			if err = writeAutoplayerList(t, l, false); err != nil {
				if rb := os.Rename(archived, root); rb != nil {
					return fmt.Errorf("%v; original mod retained at %s: %v", err, archived, rb)
				}
				os.Remove(dir)
				return err
			}
		}
	}
	return nil
}
