package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var kernel = syscall.NewLazyDLL("kernel32.dll")

func reparse(i fs.FileInfo) bool {
	if d, ok := i.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.FileAttributes&0x400 != 0
	}
	return false
}
func replaceFile(a, b string) error {
	aa, _ := syscall.UTF16PtrFromString(a)
	bb, _ := syscall.UTF16PtrFromString(b)
	r, _, e := kernel.NewProc("MoveFileExW").Call(uintptr(unsafe.Pointer(aa)), uintptr(unsafe.Pointer(bb)), 9)
	if r == 0 {
		return e
	}
	return nil
}

type processEntry struct {
	Size, Usage, PID        uint32
	Heap                    uintptr
	Module, Threads, Parent uint32
	Pri                     int32
	Flags                   uint32
	Exe                     [260]uint16
}

var configuredGameNames atomic.Value

func gameClosed() error {
	h, _, e := kernel.NewProc("CreateToolhelp32Snapshot").Call(2, 0)
	if h == ^uintptr(0) {
		return fmt.Errorf("Cannot check running games: %v", e)
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	var p processEntry
	p.Size = uint32(unsafe.Sizeof(p))
	first := kernel.NewProc("Process32FirstW")
	next := kernel.NewProc("Process32NextW")
	r, _, e := first.Call(h, uintptr(unsafe.Pointer(&p)))
	if r == 0 {
		return fmt.Errorf("Cannot check running games: %v", e)
	}
	for r != 0 {
		n := strings.ToLower(syscall.UTF16ToString(p.Exe[:]))
		if emulatorExecutableFamily(n) != "" {
			return fmt.Errorf("Close %s before changing game files.", n)
		}
		if names, ok := configuredGameNames.Load().(map[string]bool); ok && names[n] {
			return fmt.Errorf("Close %s before changing mods.", n)
		}
		switch n {
		case "longshot.exe", "hookshot.exe", "ocarina_reborn.exe", "triforce.exe", "ryujinx.exe", "yuzu.exe", "nx2navi.exe", "lichii.exe", "relink.exe", "fritchii.exe", "eden.exe", "switch2.exe", "ocarina.exe", "ocarina-mod.exe", "eglantine.exe", "orchid.exe", "cheezyemu.exe", "selevet.exe", "pokedinner.exe", "hortensia.exe", "heylisten.exe", "relink-game.exe":
			return fmt.Errorf("Close %s before changing mods.", n)
		}
		r, _, e = next.Call(h, uintptr(unsafe.Pointer(&p)))
		if r == 0 && e != syscall.ERROR_NO_MORE_FILES {
			return fmt.Errorf("Cannot complete running-game check: %v", e)
		}
	}
	return nil
}

// Only common installation folders on fixed local drives; never scan a whole drive.
func fixedInstallRoots() []string {
	mask, _, _ := kernel.NewProc("GetLogicalDrives").Call()
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		root := fmt.Sprintf("%c:\\", 'A'+i)
		p, _ := syscall.UTF16PtrFromString(root)
		typ, _, _ := kernel.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(p)))
		if typ != 3 {
			continue
		}
		for _, d := range childDirs(root) {
			if nativeName(filepath.Base(d)) && safeDir(d) == nil {
				out = append(out, d)
			}
		}
		for _, name := range []string{"Games", "Emulators", "Switch2", "Switch 2", "Lichii", "Longshot", "Hookshot"} {
			out = append(out, filepath.Join(root, name))
		}
	}
	return out
}

func checkFreeSpace(path string, need int64) error {
	p, e := syscall.UTF16PtrFromString(path)
	if e != nil {
		return e
	}
	var available uint64
	r, _, e := kernel.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&available)), 0, 0)
	if r == 0 {
		return fmt.Errorf("Cannot verify available disk space: %v", e)
	}
	return validateFreeSpace(available, need)
}
