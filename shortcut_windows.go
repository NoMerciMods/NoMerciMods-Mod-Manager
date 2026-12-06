package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

// Called only from the GUI thread, which is already initialized for COM.
// Native Shell Link, no child process, registry setting edits, or script engine.
//
//go:uintptrescapes
func comCall(obj uintptr, index int, args ...uintptr) uintptr {
	table := *(*uintptr)(unsafe.Pointer(obj))
	method := *(*uintptr)(unsafe.Pointer(table + uintptr(index)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(method, append([]uintptr{obj}, args...)...)
	return r
}
func comError(r uintptr, op string) error {
	if int32(r) < 0 {
		return fmt.Errorf("%s failed (0x%08X)", op, uint32(r))
	}
	return nil
}
func createNativeShortcut(exe string) error {
	desktop := syscall.GUID{Data1: 0xb4bfcc3a, Data2: 0xdb2c, Data3: 0x424c, Data4: [8]byte{0xb0, 0x29, 0x7f, 0xe9, 0x9a, 0x87, 0xc6, 0x41}}
	var ptr *uint16
	r := call(shell, "SHGetKnownFolderPath", uintptr(unsafe.Pointer(&desktop)), 0, 0, uintptr(unsafe.Pointer(&ptr)))
	if e := comError(r, "Desktop lookup"); e != nil {
		return e
	}
	if ptr == nil {
		return fmt.Errorf("Desktop not found")
	}
	defer call(ole, "CoTaskMemFree", uintptr(unsafe.Pointer(ptr)))
	var chars []uint16
	for i := 0; i < 32768; i++ {
		v := *(*uint16)(unsafe.Add(unsafe.Pointer(ptr), i*2))
		if v == 0 {
			break
		}
		chars = append(chars, v)
	}
	if len(chars) == 0 || len(chars) == 32768 {
		return fmt.Errorf("Invalid desktop path")
	}
	dir := syscall.UTF16ToString(chars)
	dest := filepath.Join(dir, "The Legend of Zelda Ocarina of Time.lnk")
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return fmt.Errorf("A shortcut with that name already exists or cannot be checked")
	}
	f, err := os.CreateTemp(dir, ".nomercimods-*.lnk")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if err = f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	defer os.Remove(tmp)
	clsid := syscall.GUID{Data1: 0x00021401, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	iid := syscall.GUID{Data1: 0x000214f9, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	persistID := syscall.GUID{Data1: 0x0000010b, Data4: [8]byte{0xc0, 0, 0, 0, 0, 0, 0, 0x46}}
	var link, persist uintptr
	r = call(ole, "CoCreateInstance", uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&link)))
	if err = comError(r, "Create shortcut"); err != nil {
		return err
	}
	if link == 0 {
		return fmt.Errorf("No shell link returned")
	}
	defer comCall(link, 2)
	target := u(exe)
	working := u(filepath.Dir(exe))
	tempName := u(tmp)
	defer func() { runtime.KeepAlive(target); runtime.KeepAlive(working); runtime.KeepAlive(tempName) }()
	if err = comError(comCall(link, 20, uintptr(unsafe.Pointer(target))), "Set shortcut target"); err != nil {
		return err
	}
	if err = comError(comCall(link, 9, uintptr(unsafe.Pointer(working))), "Set working directory"); err != nil {
		return err
	}
	if err = comError(comCall(link, 17, uintptr(unsafe.Pointer(target)), 0), "Set shortcut icon"); err != nil {
		return err
	}
	if err = comError(comCall(link, 0, uintptr(unsafe.Pointer(&persistID)), uintptr(unsafe.Pointer(&persist))), "Get shortcut writer"); err != nil {
		return err
	}
	if persist == 0 {
		return fmt.Errorf("No shortcut writer returned")
	}
	r = comCall(persist, 6, uintptr(unsafe.Pointer(tempName)), 1)
	comCall(persist, 2)
	if err = comError(r, "Save shortcut"); err != nil {
		return err
	}
	// MoveFileW does not replace an existing desktop shortcut.
	if v, _, e := kernel.NewProc("MoveFileW").Call(uintptr(unsafe.Pointer(u(tmp))), uintptr(unsafe.Pointer(u(dest)))); v == 0 {
		return fmt.Errorf("Publish shortcut: %v", e)
	}
	return nil
}
