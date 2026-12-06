package main

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func decodeArchive(src, dst string) error {
	var buf [32768]uint16
	n, _, _ := kernel.NewProc("GetSystemDirectoryW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 || n >= uintptr(len(buf)) {
		return fmt.Errorf("Could not locate Windows archive reader")
	}
	tool := filepath.Join(syscall.UTF16ToString(buf[:]), "tar.exe")
	if !regular(tool) {
		return fmt.Errorf("Windows archive reader is missing. Update Windows or extract the archive to ZIP first.")
	}
	path, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	// bsdtar @archive reads an existing archive into a new tar. -P preserves
	// member names so the Go validator can reject absolute and parent paths.
	cmd := exec.CommandContext(ctx, tool, "-cPf", "-", "--format", "pax", "@"+path)
	cmd.Dir = dst
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	var stderr boundedArchiveLog
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return fmt.Errorf("Could not start Windows archive reader: %w", err)
	}
	parseErr := unpackTarStream(pipe, dst)
	if parseErr != nil {
		cancel()
		_ = pipe.Close()
	} else {
		_, parseErr = io.Copy(io.Discard, pipe)
	}
	waitErr := cmd.Wait()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("Archive extraction timed out")
	}
	if parseErr != nil {
		return fmt.Errorf("Cannot extract archive: %w. %s", parseErr, strings.TrimSpace(stderr.s))
	}
	if waitErr != nil || strings.TrimSpace(stderr.s) != "" {
		return fmt.Errorf("Windows could not fully decode this archive (%v): %s", waitErr, strings.TrimSpace(stderr.s))
	}
	return nil
}

type boundedArchiveLog struct{ s string }

func (l *boundedArchiveLog) Write(p []byte) (int, error) {
	n := len(p)
	if room := 4096 - len(l.s); room > 0 {
		if len(p) > room {
			p = p[:room]
		}
		l.s += string(p)
	}
	return n, nil
}
