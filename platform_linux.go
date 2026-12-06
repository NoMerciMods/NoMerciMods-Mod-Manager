package main

import (
	"io/fs"
	"os"
	"syscall"
)

func reparse(i fs.FileInfo) bool    { return false }
func gameClosed() error             { return nil }
func replaceFile(a, b string) error { return os.Rename(a, b) }

func checkFreeSpace(path string, need int64) error {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return err
	}
	return validateFreeSpace(uint64(s.Bavail)*uint64(s.Bsize), need)
}
