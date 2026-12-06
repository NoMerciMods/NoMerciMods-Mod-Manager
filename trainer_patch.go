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

const trainerID = "local/nomercimods-trainer"

// This narrow compatibility path stages the user's native Trainer package.
// It never edits grants, trust, executable bytes or builder metadata.
func trainerPatchManifest(root string) bool {
	b, err := smallRead(filepath.Join(root, "mod.json"))
	if err != nil {
		return false
	}
	m, err := parseManifest(b)
	return err == nil && strings.EqualFold(m.ID, trainerID) && dirExists(filepath.Join(root, "exefs"))
}
func validTrainerIPS(b []byte) bool {
	if len(b) < 15 || !bytes.HasPrefix(b, []byte("IPS32")) {
		return false
	}
	n := 0
	for i := 5; i+4 <= len(b); {
		if bytes.Equal(b[i:i+4], []byte("EEOF")) {
			return n > 0 && i+4 == len(b)
		}
		if i+6 > len(b) {
			return false
		}
		off := binary.BigEndian.Uint32(b[i : i+4])
		l := int(binary.BigEndian.Uint16(b[i+4 : i+6]))
		i += 6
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
		if uint64(off)+uint64(l) > 0x100000000 {
			return false
		}
		n++
	}
	return false
}
func inspectTrainerPatch(root string) (map[string][]byte, error) {
	if err := safeDir(root); err != nil {
		return nil, err
	}
	fs, size, err := inspectTree(root)
	if err != nil {
		return nil, err
	}
	if len(fs) < 2 || len(fs) > 64 || size > 32<<20 {
		return nil, fmt.Errorf("Unexpected Trainer package size")
	}
	payload := map[string][]byte{}
	paths := newArchivePaths()
	patch := false
	for _, f := range fs {
		if err := paths.add(strings.Split(f, "/"), false); err != nil {
			return nil, err
		}
		path := filepath.Join(root, filepath.FromSlash(f))
		if err := safeWithin(root, path); err != nil {
			return nil, err
		}
		i, err := safeInfo(path)
		if err != nil || i.Size() > 16<<20 {
			return nil, fmt.Errorf("Trainer file too large or unsafe: %s", f)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		switch {
		case f == "mod.json":
			var raw map[string]json.RawMessage
			if json.Unmarshal(b, &raw) != nil {
				return nil, fmt.Errorf("Invalid Trainer manifest")
			}
			for k := range raw {
				switch k {
				case "id", "name", "version", "author", "description", "game", "permissions":
				default:
					return nil, fmt.Errorf("Unsupported Trainer manifest field: %s", k)
				}
			}
			m, err := parseManifest(b)
			if err != nil || m.ID != trainerID {
				return nil, fmt.Errorf("Unexpected Trainer manifest ID")
			}
			var g struct {
				Builds []string `json:"builds"`
			}
			if json.Unmarshal(raw["game"], &g) != nil || len(g.Builds) != 1 || !strings.EqualFold(g.Builds[0], cheatBuild) {
				return nil, fmt.Errorf("Trainer game build ID mismatch")
			}
			if p, ok := raw["permissions"]; ok {
				var ps []string
				if json.Unmarshal(p, &ps) != nil {
					return nil, fmt.Errorf("Invalid Trainer permissions")
				}
				for _, v := range ps {
					if v != "exefs" && v != "romfs" && v != "romfs.provide" {
						return nil, fmt.Errorf("Unsupported Trainer permission: %s", v)
					}
				}
			}
		case strings.EqualFold(f, "exefs/"+cheatBuild+".ips"):
			if patch || len(b) > 2<<20 || !validTrainerIPS(b) {
				return nil, fmt.Errorf("Invalid Trainer IPS32 patch")
			}
			patch = true
		case trainerHUDResource(f):
			if len(b) == 0 {
				return nil, fmt.Errorf("Empty Trainer HUD resource: %s", f)
			}
		case strings.EqualFold(f, "README.txt"), strings.EqualFold(f, "README.md"), strings.EqualFold(f, "LICENSE.txt"):
		default:
			return nil, fmt.Errorf("Unexpected Trainer file: %s", f)
		}
		payload[f] = b
	}
	if !patch || payload["mod.json"] == nil {
		return nil, fmt.Errorf("Missing Trainer patch or manifest")
	}
	return payload, nil
}

// Allow bounded layout resources under RomFS, not scripts or native binaries.
func trainerHUDResource(f string) bool {
	p := strings.Split(f, "/")
	if len(p) < 2 || !strings.EqualFold(p[0], "romfs") || forbidden(f) {
		return false
	}
	for _, v := range p {
		if !validPart(v) || !safeArchiveBase(v) {
			return false
		}
	}
	n := strings.ToLower(p[len(p)-1])
	for _, ext := range []string{".bflyt", ".bflan", ".bflyt.zs", ".bflan.zs", ".sarc", ".sarc.zs", ".szs", ".pack.zs", ".blarc", ".blarc.zs", ".bntx", ".bntx.zs", ".bfarc", ".bfarc.zs"} {
		if strings.HasSuffix(n, ext) {
			return true
		}
	}
	return false
}
func stageTrainerPatch(e entry, src string) error {
	t, err := runtimeCheatTarget(e)
	if err != nil {
		return err
	}
	parts := strings.Split(strings.ToLower(e.Build.Version), "-")
	supported := false
	if len(parts) >= 3 && parts[0] == "nightly" {
		n, er := strconv.Atoi(parts[1])
		supported = er == nil && n >= 908
	}
	if !supported {
		return fmt.Errorf("Unsupported Nightly build for Trainer staging")
	}
	payload, err := inspectTrainerPatch(src)
	if err != nil {
		return err
	}
	if err = gameClosed(); err != nil {
		return err
	}
	if err = ensureDir(t.Mods); err != nil {
		return err
	}
	// Read the actual list before moving files; malformed/ambiguous state is not overwritten.
	l, err := readList(t)
	if err != nil {
		return err
	}
	ms, err := managedMods(e)
	if err != nil {
		return err
	}
	for _, m := range ms {
		if strings.EqualFold(m.NativeID, trainerID) {
			return fmt.Errorf("Trainer already installed; Remove the old version in My Mods first")
		}
	}
	dest := filepath.Join(t.Mods, "local~nomercimods-trainer")
	if exists(dest) {
		return fmt.Errorf("Trainer destination already exists; no files overwritten")
	}
	if err = ensureDir(t.backupRoot()); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(t.backupRoot(), ".nmm-trainer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	if err = os.Mkdir(filepath.Join(stage, "exefs"), 0700); err != nil {
		return err
	}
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
		return fmt.Errorf("Trainer destination appeared; nothing overwritten")
	}
	if err = markCodeChange(e); err != nil {
		return err
	}
	if err = os.Rename(stage, dest); err != nil {
		return err
	}
	got, err := inspectTrainerPatch(dest)
	if err == nil {
		for f, b := range payload {
			if !bytes.Equal(got[f], b) {
				err = fmt.Errorf("Trainer file verification failed: %s", f)
				break
			}
		}
	}
	// A legacy manifest-ID switch may not match the builder's folder ID.
	// Mirror only its boolean into the canonical folder entry, not its grants.
	if err == nil && l != nil {
		exact, alias := false, false
		on := true
		for _, it := range l.Items {
			var id string
			_ = json.Unmarshal(it["id"], &id)
			if strings.EqualFold(id, "local/"+filepath.Base(dest)) {
				exact = true
			}
			if strings.EqualFold(id, trainerID) || strings.EqualFold(id, filepath.Base(dest)) {
				alias = true
				_ = json.Unmarshal(it["enabled"], &on)
			}
		}
		if !exact && alias {
			l.set(filepath.Base(dest), on)
			err = l.write(t)
		}
	}
	if err != nil {
		if rb := os.Rename(dest, stage); rb != nil {
			return fmt.Errorf("%v; rollback failed: %v", err, rb)
		}
		return err
	}
	return nil
}

// Removal is a backup move, not deletion. It also supports older Trainer
// folders imported by another manager, and native root-manifest archives.
// Keeping mods.json byte-identical preserves all grants, order and switches.
func removeTrainerPatch(e entry, m Mod) error {
	t, err := runtimeCheatTarget(e)
	if err != nil {
		return err
	}
	if !m.Managed || !validPart(m.Rel) || !strings.EqualFold(m.NativeID, trainerID) {
		return fmt.Errorf("Invalid Trainer selection")
	}
	if err = gameClosed(); err != nil {
		return err
	}
	p := filepath.Join(t.Mods, m.Rel)
	if err = safeWithin(t.Mods, p); err != nil {
		return err
	}
	if managedModID(e, m) != trainerID {
		return fmt.Errorf("Trainer identity changed; refresh and retry")
	}
	// Removal must also work for damaged or repackaged Trainer files. Identity,
	// selected profile containment and a link-free tree are sufficient to move
	// the entire selected package; no payload is executed or rewritten.
	if dirExists(p) {
		if _, _, err = inspectTree(p); err != nil {
			return err
		}
	} else if _, err = safeInfo(p); err != nil {
		return err
	}

	if err = ensureDir(t.backupRoot()); err != nil {
		return err
	}
	folder, err := os.MkdirTemp(t.backupRoot(), "trainer-removed-")
	if err != nil {
		return err
	}
	if err = gameClosed(); err != nil {
		os.Remove(folder)
		return err
	}
	if err = markCodeChange(e); err != nil {
		os.Remove(folder)
		return err
	}
	if err = os.Rename(p, filepath.Join(folder, m.Rel)); err != nil {
		os.Remove(folder)
		return err
	}
	if exists(p) {
		return fmt.Errorf("Trainer folder still exists; refresh and inspect backup: %s", folder)
	}
	return nil
}
