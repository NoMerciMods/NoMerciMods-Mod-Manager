package main

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Track implicit directory prefixes as well as explicit archive entries. On
// Windows, case-only aliases are the same path, even if their children differ.
type archivePaths struct {
	names          map[string]string
	dirs, explicit map[string]bool
}

func newArchivePaths() archivePaths {
	return archivePaths{map[string]string{}, map[string]bool{}, map[string]bool{}}
}
func (a archivePaths) add(parts []string, isDir bool) error {
	for i := range parts {
		p := strings.Join(parts[:i+1], "/")
		k := strings.ToLower(p)
		dir := i < len(parts)-1 || isDir
		if prev, ok := a.names[k]; ok && (prev != p || a.dirs[k] != dir) {
			return fmt.Errorf("Conflicting archive path: %s", p)
		}
		a.names[k] = p
		a.dirs[k] = dir
		if i == len(parts)-1 {
			if a.explicit[k] {
				return fmt.Errorf("Duplicate archive entry: %s", p)
			}
			a.explicit[k] = true
		}
	}
	return nil
}

// Bound captured output from the external builder. Preserve the prefix (JSON
// info) and tail (failure diagnostics), without unbounded memory allocation.
type builderLog struct{ head, tail []byte }

func (b *builderLog) Write(p []byte) (int, error) {
	n := len(p)
	const capHead = 2 << 20
	const capTail = 8192
	if room := capHead - len(b.head); room > 0 {
		if room > len(p) {
			room = len(p)
		}
		b.head = append(b.head, p[:room]...)
		p = p[room:]
	}
	if len(p) >= capTail {
		b.tail = append(b.tail[:0], p[len(p)-capTail:]...)
	} else if len(p) > 0 {
		if over := len(b.tail) + len(p) - capTail; over > 0 {
			copy(b.tail, b.tail[over:])
			b.tail = b.tail[:len(b.tail)-over]
		}
		b.tail = append(b.tail, p...)
	}
	return n, nil
}
func (b *builderLog) Bytes() []byte {
	if len(b.tail) == 0 {
		return b.head
	}
	result := append([]byte(nil), b.head...)
	result = append(result, '\n')
	return append(result, b.tail...)
}

// Check every existing component below a trusted root, not merely the final
// path. A junction in an intermediate folder must not redirect writes.
func safeWithin(root, path string) error {
	if err := safeDir(root); err != nil {
		return err
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return err
	}
	if rel == "." {
		return nil
	}
	p := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		if !validPart(part) {
			return fmt.Errorf("Path outside installation: %s", path)
		}
		p = filepath.Join(p, part)
		if _, err = safeInfo(p); err != nil {
			return err
		}
	}
	return nil
}

// A small margin covers filesystem allocation and metadata; fail before staging.
func validateFreeSpace(available uint64, need int64) error {
	if need < 0 || available < uint64(need) || available-uint64(need) < 16<<20 {
		return fmt.Errorf("Not enough free disk space to stage this mod safely")
	}
	return nil
}
