package main

import (
	"archive/tar"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func supportedArchive(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".zip", ".lsmod", ".rar", ".7z":
		return true
	}
	return false
}

// Native ZIP reader remains unchanged. Other formats are decoded to a stream by
// the OS archive reader, never extracted by an external program into a folder.
func unpackArchive(src, dst string) error {
	switch strings.ToLower(filepath.Ext(src)) {
	case ".zip", ".lsmod":
		return unpackZip(src, dst)
	case ".rar", ".7z":
		if err := checkArchiveMagic(src); err != nil {
			return err
		}
		return decodeArchive(src, dst)
	default:
		return fmt.Errorf("Unsupported archive type: %s", filepath.Ext(src))
	}
}
func checkArchiveMagic(src string) error {
	f, err := os.Open(src)
	if err != nil {
		return err
	}
	defer f.Close()
	var b [8]byte
	n, err := io.ReadFull(f, b[:])
	if err != nil {
		return fmt.Errorf("Invalid or incomplete archive: %w", err)
	}
	p := b[:n]
	switch strings.ToLower(filepath.Ext(src)) {
	case ".rar":
		if bytes.HasPrefix(p, []byte{'R', 'a', 'r', '!', 0x1a, 7, 0}) || bytes.HasPrefix(p, []byte{'R', 'a', 'r', '!', 0x1a, 7, 1, 0}) {
			return nil
		}
	case ".7z":
		if bytes.HasPrefix(p, []byte{'7', 'z', 0xbc, 0xaf, 0x27, 0x1c}) {
			return nil
		}
	}
	return fmt.Errorf("File contents do not match its archive extension")
}

// The caller always supplies a new private staging directory and discards it on
// any error. Validate each member before writing, including Windows path aliases.
func unpackTarStream(in io.Reader, dst string) error {
	tr := tar.NewReader(in)
	seen := map[string]string{}
	types := map[string]bool{}
	explicit := map[string]bool{}
	var total int64
	count := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		count++
		if count > maxFiles {
			return fmt.Errorf("Archive has too many entries")
		}
		n := strings.TrimSuffix(strings.ReplaceAll(h.Name, "\\", "/"), "/")
		// Some packers prefix relative names with ./; remove only that exact prefix.
		for strings.HasPrefix(n, "./") {
			n = strings.TrimPrefix(n, "./")
		}
		if n == "." && h.Typeflag == tar.TypeDir {
			continue
		}
		parts := strings.Split(n, "/")
		isDir := h.Typeflag == tar.TypeDir
		if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeRegA && !isDir {
			return fmt.Errorf("Unsupported archive entry: %s (links and special files are not allowed)", h.Name)
		}
		if h.Linkname != "" || h.Size < 0 || (isDir && h.Size != 0) || h.Size > (4<<30)-total {
			return fmt.Errorf("Invalid archive entry or extraction limit exceeded: %s", h.Name)
		}
		total += h.Size
		for i, p := range parts {
			if !safeZipPart(p) || !validPart(p) || !safeArchiveBase(p) {
				return fmt.Errorf("Unsafe archive path: %s", h.Name)
			}
			prefix := strings.Join(parts[:i+1], "/")
			k := strings.ToLower(prefix)
			dir := i < len(parts)-1 || isDir
			if old, ok := seen[k]; ok && (old != prefix || types[k] != dir) {
				return fmt.Errorf("Conflicting archive path: %s", h.Name)
			}
			seen[k] = prefix
			types[k] = dir
			if i == len(parts)-1 {
				if explicit[k] {
					return fmt.Errorf("Duplicate archive entry: %s", h.Name)
				}
				explicit[k] = true
			}
		}
		p := filepath.Join(dst, filepath.FromSlash(n))
		if isDir {
			if err = os.MkdirAll(p, 0700); err != nil {
				return err
			}
			continue
		}
		if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			return err
		}
		out, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return err
		}
		written, copyErr := io.CopyN(out, tr, h.Size)
		closeErr := out.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if written != h.Size {
			return fmt.Errorf("Incomplete archive entry: %s", n)
		}
	}
	if count == 0 {
		return fmt.Errorf("Archive contains no entries")
	}
	return nil
}

// Windows can interpret spaces before the extension of a device alias specially.
func safeArchiveBase(p string) bool {
	base := strings.TrimRight(strings.SplitN(p, ".", 2)[0], " ")
	if base == "" {
		return strings.HasPrefix(p, ".")
	}
	return validPart(base) && safeZipPart(base)
}
