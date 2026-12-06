package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Disabled packages live outside the loader's scan tree. Their stable relative
// IDs preserve display names and GameBanana receipts across enable/disable.
func (t Target) disabledRoot() string { return filepath.Join(t.backupRoot(), "disabled") }
func (t Target) modPath(m Mod) string {
	if t.Platform == "Emulator" && !m.Enabled && exists(filepath.Join(t.disabledRoot(), m.Rel)) {
		return filepath.Join(t.disabledRoot(), m.Rel)
	}
	return filepath.Join(t.Mods, filepath.FromSlash(m.Rel))
}
func (t Target) emulatorToggle(m Mod) error {
	if !m.Managed || !validPart(m.Rel) {
		return fmt.Errorf("Unmanaged emulator package")
	}
	if err := ensureDir(t.backupRoot()); err != nil {
		return err
	}
	if err := ensureDir(t.disabledRoot()); err != nil {
		return err
	}
	src, dst := filepath.Join(t.Mods, m.Rel), filepath.Join(t.disabledRoot(), m.Rel)
	if !m.Enabled {
		src, dst = dst, src
	}
	if err := safeDir(src); err != nil {
		return err
	}
	if err := validateEmulatorPackage(src); err != nil {
		return err
	}
	if exists(dst) {
		return fmt.Errorf("Destination exists; no files changed")
	}
	return os.Rename(src, dst)
}

// Accept only structurally valid IPS/IPS32 patches, not executable modules.
func validIPS(b []byte) bool {
	n := 3
	end := []byte("EOF")
	pos := 5
	if bytes.HasPrefix(b, []byte("IPS32")) {
		n = 4
		end = []byte("EEOF")
	} else if !bytes.HasPrefix(b, []byte("PATCH")) {
		return false
	}
	records := 0
	for pos+n <= len(b) {
		if bytes.Equal(b[pos:pos+n], end) {
			return records > 0 && (pos+n == len(b) || (n == 3 && pos+n+3 == len(b)))
		}
		pos += n
		if pos+2 > len(b) {
			return false
		}
		size := int(binary.BigEndian.Uint16(b[pos : pos+2]))
		pos += 2
		if size == 0 {
			if pos+3 > len(b) || binary.BigEndian.Uint16(b[pos:pos+2]) == 0 {
				return false
			}
			size = 3
		}
		if pos+size > len(b) {
			return false
		}
		pos += size
		records++
	}
	return false
}
func validateEmulatorPackage(root string) error {
	files, size, err := inspectTree(root)
	if err != nil {
		return err
	}
	if len(files) > maxFiles || size > maxBytes {
		return fmt.Errorf("Package exceeds limits")
	}
	payloads := 0
	for _, f := range files {
		parts := strings.Split(f, "/")
		base := parts[len(parts)-1]
		for _, p := range parts {
			if !validPart(p) || !safeZipPart(p) {
				return fmt.Errorf("Unsafe package path: %s", f)
			}
		}
		if len(parts) > 1 && strings.EqualFold(parts[0], "exefs") {
			if !strings.EqualFold(filepath.Ext(base), ".ips") {
				return fmt.Errorf("Unsupported ExeFS module: %s", f)
			}
			p := filepath.Join(root, filepath.FromSlash(f))
			i, e := safeInfo(p)
			if e != nil {
				return e
			}
			if i.Size() > 32<<20 {
				return fmt.Errorf("Patch too large")
			}
			b, e := os.ReadFile(p)
			if e != nil || !validIPS(b) {
				return fmt.Errorf("Invalid IPS patch: %s", f)
			}
			payloads++
		} else if len(parts) > 1 && strings.EqualFold(parts[0], "cheats") {
			if len(parts) != 2 || !strings.EqualFold(filepath.Ext(base), ".txt") || !validEmulatorCheatID(strings.TrimSuffix(base, filepath.Ext(base))) {
				return fmt.Errorf("Unsupported cheat path or build ID: %s", f)
			}
			p := filepath.Join(root, filepath.FromSlash(f))
			i, e := safeInfo(p)
			if e != nil || i.Size() > 2<<20 {
				return fmt.Errorf("Invalid or oversized cheat: %s", f)
			}
			b, e := os.ReadFile(p)
			if e != nil || !validCheatText(b) {
				return fmt.Errorf("Invalid or unsupported Atmosphere cheat text: %s", f)
			}
			payloads++
		} else if forbidden(base) {
			return fmt.Errorf("Unsupported executable or script: %s", f)
		} else if len(parts) > 1 && strings.EqualFold(parts[0], "romfs") {
			payloads++
		}
	}
	if payloads == 0 {
		return fmt.Errorf("Empty mod payload")
	}
	return nil
}
func emulatorPayload(root string) (string, error) {
	// Existing RomFS-only packages can be imported with their usual wrapper rules.
	if strings.EqualFold(filepath.Base(root), "romfs") {
		return "", fmt.Errorf("Use a package wrapper around RomFS")
	}
	roots := modRoots(root)
	if len(roots) != 1 {
		return "", fmt.Errorf("Select exactly one emulator package")
	}
	r := roots[0]
	if err := validateEmulatorPackage(r); err != nil {
		return "", fmt.Errorf("%w: %v", errPackageUnavailable, err)
	}
	return r, nil
}

// A build ID is exactly 16 hexadecimal characters; the emulator selects the
// active build itself. Do not rename cheat files or grant loader permissions.
func validEmulatorCheatID(s string) bool {
	return len(s) == 16 && cheatWord.MatchString(s[:8]) && cheatWord.MatchString(s[8:])
}
