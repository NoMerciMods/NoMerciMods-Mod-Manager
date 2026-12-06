package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Package inspection uses the same variant discovery and compatibility rules as
// installation. It never runs an installer, builder, or writes to a mod folder.
type packageCheck uint8

const (
	checkUnknown packageCheck = iota
	checkReady
	checkBlocked
	checkPending
)
const automaticCheckLimit int64 = 32 << 20

var errCheckBudget = errors.New("Download exceeds the permitted size limit")

func inspectGBPackage(src, platform string) error {
	scratch, err := os.MkdirTemp("", "nmm-check-variants-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(scratch)
	vs, _, err := discoverVariants(src, scratch)
	if err != nil {
		return err
	}
	if strings.EqualFold(filepath.Ext(src), ".lsmod") && len(vs) != 1 {
		return errPackageUnavailable
	}
	var uncertain error
	for _, v := range vs {
		if err = variantCompatibility(v, platform); err != nil {
			if !errors.Is(err, errPackageUnavailable) {
				uncertain = err
			}
			continue
		}
		// Additional structural validation is read-only. Native builder acceptance
		// cannot be guaranteed without importing, so do not claim runtime support.
		if platform == "Longshot Nightly" {
			if strings.EqualFold(filepath.Base(v.Path), "romfs") {
				// Existing discovery accepts bare RomFS, but the importer needs a wrapper.
				files, _, e := inspectTree(v.Path)
				if e != nil {
					uncertain = e
					continue
				}
				if len(files) == 0 {
					continue
				}
			} else if !regular(filepath.Join(v.Path, "mod.json")) && !dirExists(filepath.Join(v.Path, "exefs")) && !dirExists(filepath.Join(v.Path, "cheats")) {
				files, _, e := inspectTree(filepath.Join(v.Path, "romfs"))
				if e != nil {
					uncertain = e
					continue
				}
				if len(files) == 0 {
					continue
				}
			}
		} else if platform != "Emulator" {
			if _, e := payload(v.Path); e != nil {
				continue
			}
		}
		return nil
	}
	if uncertain != nil {
		return uncertain
	}
	return fmt.Errorf("%w: no compatible package variants", errPackageUnavailable)
}

func preflightGBFile(f gbFile, platform string, limit int64) packageCheck {
	if !availableFile(f, platform) {
		return checkBlocked
	}
	if f.Size > limit {
		return checkUnknown
	}
	dir, err := os.MkdirTemp("", "nmm-gb-check-")
	if err != nil {
		return checkUnknown
	}
	defer os.RemoveAll(dir)
	p, err := gbDownloadLimited(f, dir, nil, limit)
	if err == nil {
		err = inspectGBPackage(p, platform)
	}
	if err == nil {
		return checkReady
	}
	if confirmedGBIncompatible(err) {
		return checkBlocked
	}
	return checkUnknown
}

// Distinguish deterministic inspection rejection from transient errors.
func confirmedGBIncompatible(err error) bool {
	return errors.Is(err, errPackageUnavailable) || errors.Is(err, errNoVariant) || errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrAlgorithm)
}
