package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A builder verification belongs to a specific physical executable and code
// configuration, not to a logical save profile. Never clear a pending marker
// without recording the verified configuration first.
func buildReceiptPath(e entry) string {
	h := sha256.Sum256([]byte(key(e.Build.Directory)))
	return filepath.Join(e.Profile.Directory, fmt.Sprintf(".nomercimods-verified-%x", h[:8]))
}
func codeFingerprint(e entry) (string, bool, error) {
	h := sha256.New()
	ms, err := managedMods(e)
	if err != nil {
		return "", false, err
	}
	has := false
	for _, m := range ms {
		if !strings.Contains(m.Kind, "ExeFS") {
			continue
		}
		has = true
		fmt.Fprintf(h, "%q %q %q %t %t %q\n", m.Rel, m.NativeID, m.Version, m.Enabled, m.Managed, m.State)
		p := filepath.Join(e.Profile.ModsDirectory, filepath.FromSlash(m.Rel))
		if err = safeWithin(e.Profile.ModsDirectory, p); err != nil {
			return "", false, err
		}
		i, err := safeInfo(p)
		if err != nil {
			return "", false, err
		}
		var files []string
		if i.IsDir() {
			p = filepath.Join(p, "exefs")
			files, _, err = inspectTree(p)
			if err != nil {
				return "", false, err
			}
		} else {
			files = []string{filepath.Base(p)}
			p = filepath.Dir(p)
		}
		for _, n := range files {
			fpath := filepath.Join(p, filepath.FromSlash(n))
			if err = safeWithin(p, fpath); err != nil {
				return "", false, err
			}
			f, err := os.Open(fpath)
			if err != nil {
				return "", false, err
			}
			fmt.Fprintf(h, "%q\n", n)
			_, err = io.Copy(h, f)
			f.Close()
			if err != nil {
				return "", false, err
			}
		}
	}
	i, err := safeInfo(e.Build.Executable)
	if err != nil {
		return "", false, err
	}
	fmt.Fprintf(h, "%q %d %d\n", key(e.Build.Executable), i.Size(), i.ModTime().UnixNano())
	b, err := smallRead(filepath.Join(e.Build.Directory, "longshot_build.json"))
	if err != nil && !os.IsNotExist(err) {
		return "", false, err
	}
	h.Write(b)
	return fmt.Sprintf("%x", h.Sum(nil)), has, nil
}
func needsVerifiedGameBuild(e entry) (bool, error) {
	if needsBuilderVerification(e) {
		return true, nil
	}
	fp, has, err := codeFingerprint(e)
	if err != nil {
		return false, err
	}
	p := buildReceiptPath(e)
	if _, err = os.Lstat(p); os.IsNotExist(err) {
		return has, nil
	} else if err != nil {
		return false, err
	}
	if err = safeWithin(e.Profile.Directory, p); err != nil {
		return false, err
	}
	b, err := smallRead(p)
	if err != nil {
		return false, err
	}
	return string(b) != fp, nil
}
func recordVerifiedGameBuild(e entry) error {
	fp, _, err := codeFingerprint(e)
	if err != nil {
		return err
	}
	p := buildReceiptPath(e)
	if exists(p) {
		if err = safeWithin(e.Profile.Directory, p); err != nil {
			return err
		}
	}
	if err = atomicWrite(p, []byte(fp)); err != nil {
		return err
	}
	return clearCodeChange(e)
}
