package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSharedGameLibraryRoundTrip(t *testing.T) {
	e, _ := directFixture(t)
	folder := filepath.Join(e.Profile.ModsDirectory, "local~example")
	nightPut(t, filepath.Join(folder, "mod.json"), `{"id":"local/example","name":"Example","version":"1"}`)
	nightPut(t, filepath.Join(folder, "romfs", "example.bin"), "mod bytes")
	nightPut(t, filepath.Join(e.Profile.Directory, "mods.json"), `{"mods":[{"id":"local/local~example","enabled":true}],"extra":"retained"}`)
	progress := filepath.Join(e.Profile.Directory, "saves", "save", "0123456789abcdef0123456789abcdef", "slot_00", "progress.sav")
	nightPut(t, progress, "original progress")
	q, err := createSaveProfile(e, "New game")
	if err != nil {
		t.Fatal(err)
	}
	if err = switchSharedLibrary(e, q); err != nil {
		t.Fatal(err)
	}
	if exists(folder) {
		t.Fatal("original library duplicated")
	}
	moved := filepath.Join(q.Profile.ModsDirectory, "local~example", "romfs", "example.bin")
	if b, err := os.ReadFile(moved); err != nil || string(b) != "mod bytes" {
		t.Fatal(string(b), err)
	}
	ms, err := managedMods(q)
	if err != nil || len(ms) != 1 || !ms[0].Enabled {
		t.Fatal(ms, err)
	}
	// Turning off the mod in the new game must not affect the original profile.
	target := Target{Platform: "Longshot Nightly", Root: q.Profile.Directory, Mods: q.Profile.ModsDirectory}
	l, err := readList(target)
	if err != nil || l == nil {
		t.Fatal(err)
	}
	l.set("local~example", false)
	if err = l.write(target); err != nil {
		t.Fatal(err)
	}
	owner, err := sharedLibraryOwner(e)
	if err != nil || owner == nil || owner.Profile.ID != q.Profile.ID {
		t.Fatal(owner, err)
	}
	if _, err = archiveSaveProfile(q); err == nil {
		t.Fatal("archived library owner")
	}
	if err = switchSharedLibrary(q, e); err != nil {
		t.Fatal(err)
	}
	ms, err = managedMods(e)
	if err != nil || len(ms) != 1 || !ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if b, err := os.ReadFile(progress); err != nil || string(b) != "original progress" {
		t.Fatal(string(b), err)
	}
	if err = switchSharedLibrary(e, q); err != nil {
		t.Fatal(err)
	}
	ms, err = managedMods(q)
	if err != nil || len(ms) != 1 || ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if err = switchSharedLibrary(q, e); err != nil {
		t.Fatal(err)
	}
	dest, err := archiveSaveProfile(q)
	if err != nil {
		t.Fatal(err)
	}
	if exists(q.Profile.Directory) || !exists(filepath.Join(dest, "profile.json")) {
		t.Fatal("recovery archive missing")
	}
}
func TestSharedGameLibraryConflict(t *testing.T) {
	e, _ := directFixture(t)
	q, err := createSaveProfile(e, "New game")
	if err != nil {
		t.Fatal(err)
	}
	a := filepath.Join(e.Profile.ModsDirectory, "a.txt")
	b := filepath.Join(q.Profile.ModsDirectory, "b.txt")
	nightPut(t, a, "a")
	nightPut(t, b, "b")
	if err = switchSharedLibrary(e, q); err == nil {
		t.Fatal("allowed overwrite")
	}
	if !exists(a) || !exists(b) {
		t.Fatal("lost library")
	}
}
func TestSaveStatsFields(t *testing.T) {
	raw := func(vals map[uint32]uint32) []byte {
		b := make([]byte, 40+8*len(vals))
		binary.LittleEndian.PutUint32(b, 0x01020304)
		binary.LittleEndian.PutUint32(b[4:], 0x002D80EB)
		binary.LittleEndian.PutUint32(b[8:], uint32(len(b)))
		i := 40
		for k, v := range vals {
			binary.LittleEndian.PutUint32(b[i:], k)
			binary.LittleEndian.PutUint32(b[i+4:], v)
			i += 8
		}
		return b
	}
	p := raw(map[uint32]uint32{0x31AB5580: 12, 0xFBE01DA1: 16, 0xA77921D7: 51, 0xE0010A50: 99, 0xcbd1e58c: 1, 0x7d69ad47: 0, 0xb8e3bf45: 0, 0x692d57cb: 0, 0x5ce254a6: 0, 0x0151a68f: 0, 0x204d2063: 0, 0x0c7a5fd0: 0, 0x235c7d9a: 1})
	s, _, _, _ := parseSaveStats(parseSaveFields(p), saveFields{})
	if s.Vitals != "Hearts 3/4" || s.Currency != "Rupees 51/99" || !strings.Contains(s.Unlocks, "Stones 1/3") || !strings.Contains(s.Unlocks, "Medallions 1/6") {
		t.Fatal(s)
	}
	p[0] = 0
	s, _, _, _ = parseSaveStats(parseSaveFields(p), saveFields{})
	if s.Vitals != "" || s.Currency != "" || s.Unlocks != "" {
		t.Fatal("invented stats")
	}
}
