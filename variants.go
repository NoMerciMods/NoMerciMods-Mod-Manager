package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var errVariantCancelled = errors.New("installation cancelled")
var errNoVariant = errors.New("No supported RomFS/ExeFS/cheat package was found")

type packageVariant struct{ Path, Label, Unavailable string }

// Inspect only package wrappers, never archives embedded inside a RomFS payload.
// Each nested extraction uses a private directory and the existing safe extractors.
func discoverVariants(src, scratch string) ([]packageVariant, bool, error) {
	var variants []packageVariant
	var nested bool
	var archives, entries int
	var total int64
	var walk func(string, string, int) error
	walk = func(p, label string, depth int) error {
		if depth > 12 {
			return fmt.Errorf("Archive nesting exceeds limit")
		}
		entries++
		if entries > maxFiles {
			return fmt.Errorf("Too many package entries")
		}
		i, err := safeInfo(p)
		if err != nil {
			return err
		}
		if !i.IsDir() {
			if !i.Mode().IsRegular() {
				return fmt.Errorf("Invalid package member")
			}
			if !supportedArchive(p) {
				return nil
			}
			archives++
			if archives > 16 {
				return fmt.Errorf("Too many nested archives")
			}
			if archives > 1 || dirExists(src) {
				nested = true
			}
			dst, err := os.MkdirTemp(scratch, "archive-")
			if err != nil {
				return err
			}
			stem := cleanName(strings.TrimSuffix(filepath.Base(p), filepath.Ext(p)))
			dst = filepath.Join(dst, stem)
			if err = os.Mkdir(dst, 0700); err != nil {
				return err
			}
			if err = unpackArchive(p, dst); err != nil {
				return err
			}
			fs, size, err := inspectTree(dst)
			if err != nil {
				return err
			}
			total += size
			entries += len(fs)
			if total > maxBytes || entries > maxFiles {
				return fmt.Errorf("Combined archive extraction limit exceeded")
			}
			return walk(dst, label, depth+1)
		}
		if strings.EqualFold(filepath.Base(p), "romfs") || regular(filepath.Join(p, "mod.json")) || dirExists(filepath.Join(p, "romfs")) || dirExists(filepath.Join(p, "exefs")) || dirExists(filepath.Join(p, "cheats")) {
			variants = append(variants, packageVariant{Path: p, Label: label})
			if len(variants) > 256 {
				return fmt.Errorf("Too many mod variants")
			}
			return nil
		}
		children, err := os.ReadDir(p)
		if err != nil {
			return err
		}
		for _, c := range children {
			if !c.IsDir() && !supportedArchive(c.Name()) {
				continue
			}
			if err = walk(filepath.Join(p, c.Name()), label+" / "+c.Name(), depth+1); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(src, filepath.Base(src), 0); err != nil {
		return nil, false, err
	}
	if len(variants) == 0 {
		return nil, false, errNoVariant
	}
	return variants, nested, nil
}

// Return the original archive when it already contains a single ordinary package.
// Selected or nested variants are repackaged alone for the existing installers.
var errPackageUnavailable = errors.New("Package incompatible with the selected installation")

func variantCompatibility(v packageVariant, platform string) error {
	if platform == "Longshot Nightly" {
		return checkNightlyCodeModules(v.Path)
	}
	if platform == "Emulator" {
		if strings.EqualFold(filepath.Base(v.Path), "romfs") {
			return nil
		}
		if e := validateEmulatorPackage(v.Path); e != nil {
			return fmt.Errorf("%w: %v", errPackageUnavailable, e)
		}
		return nil
	}
	if platform != "" && (dirExists(filepath.Join(v.Path, "exefs")) || dirExists(filepath.Join(v.Path, "cheats")) || regular(filepath.Join(v.Path, "mod.json")) && !dirExists(filepath.Join(v.Path, "romfs"))) {
		return fmt.Errorf("%w: this platform's current importer supports RomFS only", errPackageUnavailable)
	}
	return nil
}
func prepareVariant(src string, choose func([]packageVariant) int) (string, func(), error) {
	p, c, _, e := prepareVariantFor(src, choose, "")
	return p, c, e
}
func prepareVariantFor(src string, choose func([]packageVariant) int, platform string) (string, func(), bool, error) {
	return prepareVariantRecorded(src, choose, platform, nil)
}

// Record a stable relative variant path, never the outer download filename.
func variantIdentity(label string) string {
	_, path, ok := strings.Cut(label, " / ")
	if !ok {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(path))
}
func findRecordedVariant(vs []packageVariant, identity string) int {
	if identity == "" {
		return -1
	}
	match := -1
	for i, v := range vs {
		if v.Unavailable == "" && variantIdentity(v.Label) == identity {
			if match >= 0 {
				return -1
			}
			match = i
		}
	}
	return match
}
func prepareVariantRecorded(src string, choose func([]packageVariant) int, platform string, recorded *string, expected ...string) (string, func(), bool, error) {
	noop := func() {}
	scratch, err := os.MkdirTemp("", "nmm-variants-")
	if err != nil {
		return "", noop, false, err
	}
	defer os.RemoveAll(scratch)
	vs, nested, err := discoverVariants(src, scratch)
	if err != nil {
		return "", noop, false, err
	}
	all := len(vs)
	usable := 0
	for i, v := range vs {
		if e := variantCompatibility(v, platform); e != nil {
			if !errors.Is(e, errPackageUnavailable) {
				return "", noop, false, e
			}
			vs[i].Unavailable = "Not compatible with this installation"
		} else {
			usable++
		}
	}
	if usable == 0 {
		return "", noop, false, fmt.Errorf("%w: none of the %d package variants can be installed by this manager", errPackageUnavailable, all)
	}
	if strings.EqualFold(filepath.Ext(src), ".lsmod") && all > 1 {
		return "", noop, false, fmt.Errorf("%w: a native LSMOD must contain one package", errPackageUnavailable)
	}
	forceChoice := len(expected) > 0 && expected[0] != "" && findRecordedVariant(vs, expected[0]) < 0
	if all == 1 && !nested && !dirExists(src) && !forceChoice {
		if recorded != nil {
			*recorded = variantIdentity(vs[0].Label)
		}
		return src, noop, true, nil
	}
	idx := 0
	if all > 1 || forceChoice {
		if choose == nil {
			return "", noop, false, errVariantCancelled
		}
		idx = choose(vs)
		if idx < 0 || idx >= len(vs) {
			return "", noop, false, errVariantCancelled
		}
		if vs[idx].Unavailable != "" {
			return "", noop, false, errVariantCancelled
		}
	}
	if recorded != nil {
		*recorded = variantIdentity(vs[idx].Label)
	}
	p, c, e := folderArchive(vs[idx].Path)
	return p, c, usable == 1, e
}
