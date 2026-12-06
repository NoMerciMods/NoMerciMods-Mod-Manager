package main

import (
	"archive/zip"
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fixtureAccount = "0123456789abcdef0123456789abcdef"

func portableFixture(t *testing.T, path, mark string) portableLocation {
	t.Helper()
	b := make([]byte, 48)
	binary.LittleEndian.PutUint32(b, 0x01020304)
	binary.LittleEndian.PutUint32(b[4:], 0x002d80eb)
	binary.LittleEndian.PutUint32(b[8:], 48)
	binary.LittleEndian.PutUint32(b[40:], 1)
	binary.LittleEndian.PutUint32(b[44:], 1)
	put(t, filepath.Join(path, "slot_00", "progress.sav"), string(b))
	put(t, filepath.Join(path, "marker"), mark)
	l, e := portableLocationFor(path)
	if e != nil {
		t.Fatal(e)
	}
	return l
}
func readMarker(t *testing.T, p string) string {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(p, "marker"))
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func TestPortableSaveRoundTrip(t *testing.T) {
	for _, layout := range []string{"user", "profile", "emu"} {
		t.Run(layout, func(t *testing.T) {
			r := t.TempDir()
			p := filepath.Join(r, layout, "save", fixtureAccount)
			if layout == "emu" {
				p = filepath.Join(r, "nand", "user", "save", "0000000000000000", fixtureAccount, strings.ToUpper(ootTitleID))
			}
			l := portableFixture(t, p, "first")
			s, e := l.read()
			if e != nil || s.Active != "default" || exists(l.store()) {
				t.Fatal(s, e)
			}
			id, e := l.create("Second adventure", "")
			if e != nil {
				t.Fatal(e)
			}
			if e = l.switchTo(id); e != nil {
				t.Fatal(e)
			}
			if len(portableSlots(l.Live)) != 0 || readMarker(t, l.parked("default")) != "first" {
				t.Fatal("original changed")
			}
			portableFixture(t, l.Live, "second")
			if e = l.switchTo("default"); e != nil {
				t.Fatal(e)
			}
			if readMarker(t, l.Live) != "first" || readMarker(t, l.parked(id)) != "second" {
				t.Fatal("data crossed")
			}
			if e = l.rename(id, "Renamed"); e != nil {
				t.Fatal(e)
			}
			if e = l.delete("default"); e == nil {
				t.Fatal("active delete permitted")
			}
			if e = l.delete(id); e != nil {
				t.Fatal(e)
			}
			s, e = l.read()
			if e != nil || len(s.Names) != 1 || exists(l.parked(id)) {
				t.Fatal(s, e)
			}
		})
	}
}
func TestPortableRecoveryPhases(t *testing.T) {
	for phase := 0; phase < 3; phase++ {
		t.Run(itoa(phase), func(t *testing.T) {
			l := portableFixture(t, filepath.Join(t.TempDir(), "user", "save", fixtureAccount), "old")
			id, e := l.create("next", "")
			if e != nil {
				t.Fatal(e)
			}
			put(t, filepath.Join(l.parked(id), "marker"), "new")
			s, _ := l.read()
			s.Pending = id
			if e = l.write(s); e != nil {
				t.Fatal(e)
			}
			if phase >= 1 {
				if e = os.Rename(l.Live, l.parked(s.Active)); e != nil {
					t.Fatal(e)
				}
			}
			if phase >= 2 {
				if e = os.Rename(l.parked(id), l.Live); e != nil {
					t.Fatal(e)
				}
			}
			s, e = l.recover()
			if e != nil || s.Active != id || s.Pending != "" || readMarker(t, l.Live) != "new" || readMarker(t, l.parked("default")) != "old" {
				t.Fatal(s, e)
			}
		})
	}
}
func TestPortableRefusesAmbiguityAndPendingNativeWrites(t *testing.T) {
	l := portableFixture(t, filepath.Join(t.TempDir(), "user", "save", fixtureAccount), "old")
	id, e := l.create("next", "")
	if e != nil {
		t.Fatal(e)
	}
	put(t, filepath.Join(l.Base, "save-work", fixtureAccount+".journal"), "pending")
	if e = l.switchTo(id); e == nil {
		t.Fatal("ignored native journal")
	}
	if readMarker(t, l.Live) != "old" {
		t.Fatal("changed live")
	}
	os.Remove(filepath.Join(l.Base, "save-work", fixtureAccount+".journal"))
	s, _ := l.read()
	s.Pending = id
	if e = l.write(s); e != nil {
		t.Fatal(e)
	}
	put(t, filepath.Join(l.parked("default"), "marker"), "conflict")
	if _, e = l.recover(); e == nil {
		t.Fatal("ambiguous state accepted")
	}
	if readMarker(t, l.Live) != "old" || readMarker(t, l.parked("default")) != "conflict" {
		t.Fatal("overwritten")
	}
}
func TestPortableCrossPlatformImportAndExport(t *testing.T) {
	a := portableFixture(t, filepath.Join(t.TempDir(), "user", "save", fixtureAccount), "native")
	b := portableFixture(t, filepath.Join(t.TempDir(), "nand", "user", "save", "0000000000000000", fixtureAccount, ootTitleID), "emulator")
	id, e := b.create("Imported", a.Live)
	if e != nil {
		t.Fatal(e)
	}
	if readMarker(t, b.parked(id)) != "native" || readMarker(t, b.Live) != "emulator" || readMarker(t, a.Live) != "native" {
		t.Fatal("import mutated source or target")
	}
	dest := filepath.Join(t.TempDir(), "export.zip")
	if e = b.export(id, dest); e != nil {
		t.Fatal(e)
	}
	z, e := zip.OpenReader(dest)
	if e != nil {
		t.Fatal(e)
	}
	defer z.Close()
	if len(z.File) != 2 {
		t.Fatal(z.File)
	}
	if e = b.export(id, dest); e == nil {
		t.Fatal("overwrote existing export")
	}
}
func TestPortableSaveDetectionIsolation(t *testing.T) {
	r := t.TempDir()
	native := portableFixture(t, filepath.Join(r, "rc", "user", "save", fixtureAccount), "native")
	t.Setenv("APPDATA", filepath.Join(r, "empty"))
	t.Setenv("LOCALAPPDATA", filepath.Join(r, "empty"))
	tgt := Target{"Longshot", filepath.Join(r, "rc"), filepath.Join(r, "rc", "mods"), filepath.Join(r, "rc", "longshot.exe")}
	got := portableCandidates(tgt)
	if len(got) != 1 || got[0] != native {
		t.Fatal(got)
	}
	emu := portableFixture(t, filepath.Join(r, "Lichii", "nand", "user", "save", "0000000000000000", fixtureAccount, ootTitleID), "emu")
	put(t, filepath.Join(r, "Lichii", "nand", "user", "save", "0000000000000000", fixtureAccount, "0000000000000001", "slot_00", "progress.sav"), "other title")
	m := filepath.Join(r, "Lichii", "load", ootTitleID)
	os.MkdirAll(m, 0755)
	got = portableCandidates(Target{"Emulator", m, m, ""})
	if len(got) != 1 || got[0] != emu {
		t.Fatal(got)
	}
	if _, e := portableLocationFor(filepath.Join(r, "Lichii", "nand")); e == nil {
		t.Fatal("accepted NAND root")
	}
	if exists(native.store()) || exists(emu.store()) {
		t.Fatal("discovery wrote state")
	}
}
func TestPortableRejectLinkedAncestor(t *testing.T) {
	r := t.TempDir()
	l := portableFixture(t, filepath.Join(r, "real", "user", "save", fixtureAccount), "original")
	if e := os.Symlink(filepath.Join(r, "real"), filepath.Join(r, "link")); e != nil {
		t.Skip(e)
	}
	if _, e := portableLocationFor(filepath.Join(r, "link", "user", "save", fixtureAccount)); e == nil {
		t.Fatal("linked ancestor accepted")
	}
	if readMarker(t, l.Live) != "original" {
		t.Fatal("changed save")
	}
}
func TestExpandedPortDetection(t *testing.T) {
	r := t.TempDir()
	tri := filepath.Join(r, "Triforce", "triforce.exe")
	nx := filepath.Join(r, "NX2navi", "ocarina.exe")
	put(t, tri, "fixture")
	put(t, nx, "fixture")
	put(t, filepath.Join(filepath.Dir(nx), "nx2navi.ini"), "[mods]\n")
	put(t, filepath.Join(r, "Other", "ocarina.exe"), "fixture")
	ts := nativeTargets([]string{r}, accept)
	if len(ts) != 2 {
		t.Fatal(ts)
	}
	if ts[0].Platform != "NX2navi" || ts[1].Platform != "Triforce" {
		t.Fatal(ts)
	}
	for _, f := range []string{"Fritchii", "Eglantine", "Orchid", "CheezyEmu"} {
		exe := filepath.Join(r, f, strings.ToLower(f)+".exe")
		put(t, exe, "fixture")
		m := filepath.Join(r, f, "user", "load", ootTitleID)
		os.MkdirAll(m, 0755)
	}
	if out := lichiiTargets([]string{r}, nil, accept); len(out) != 4 {
		t.Fatal(out)
	}
}
func TestPortableZIPRoundTripAndSlotManagement(t *testing.T) {
	a := portableFixture(t, filepath.Join(t.TempDir(), "user", "save", fixtureAccount), "original")
	b := portableFixture(t, filepath.Join(t.TempDir(), "profile", "save", fixtureAccount), "target")
	z := filepath.Join(t.TempDir(), "export.zip")
	if e := a.export("default", z); e != nil {
		t.Fatal(e)
	}
	id, e := b.importZip("Imported", z)
	if e != nil {
		t.Fatal(e)
	}
	rows := portableSlots(b.parked(id))
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	if e = b.renameSlot(id, rows[0], "My save"); e != nil {
		t.Fatal(e)
	}
	s, e := b.read()
	if e != nil || s.SlotNames[id+"/slot_00"] != "My save" {
		t.Fatal(s, e)
	}
	dest := filepath.Join(t.TempDir(), "slot.zip")
	if e = b.exportSlot(id, &rows[0], dest); e != nil {
		t.Fatal(e)
	}
	if e = b.deleteSlot(id, rows[0]); e != nil {
		t.Fatal(e)
	}
	if len(portableSlots(b.parked(id))) != 0 || readMarker(t, b.Live) != "target" {
		t.Fatal("wrong account changed")
	}
}

func TestPortableRejectImportContainingDestination(t *testing.T) {
	root := t.TempDir()
	loc := portableFixture(t, filepath.Join(root, "user", "save", fixtureAccount), "A")
	if _, err := loc.create("Bad", root); err == nil || !strings.Contains(err.Error(), "destination profile store") {
		t.Fatalf("unsafe import: %v", err)
	}
	if readMarker(t, loc.Live) != "A" {
		t.Fatal("original changed")
	}
}

func TestAutomaticPortableLocation(t *testing.T) {
	r := t.TempDir()
	t.Setenv("APPDATA", filepath.Join(r, "roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(r, "local"))
	base := filepath.Join(r, "game", "rc")
	tgt := Target{"Longshot", base, filepath.Join(base, "mods"), filepath.Join(base, "longshot.exe")}
	bindings := map[string]portableLocation{}
	if _, ok := automaticPortableLocation(tgt, bindings); ok {
		t.Fatal("selected a missing location")
	}
	a := portableFixture(t, filepath.Join(r, "roaming", "Longshot", "save", fixtureAccount), "original")
	if got, ok := automaticPortableLocation(tgt, bindings); !ok || got != a {
		t.Fatal(got, ok)
	}
	if len(bindings) != 0 || exists(a.store()) || readMarker(t, a.Live) != "original" {
		t.Fatal("detection modified saves")
	}
	bindings[targetIdentity(tgt)] = a
	if _, ok := automaticPortableLocation(tgt, bindings); ok {
		t.Fatal("overrode remembered binding")
	}
	b := portableFixture(t, filepath.Join(base, "user", "save", fixtureAccount), "other")
	delete(bindings, targetIdentity(tgt))
	if _, ok := automaticPortableLocation(tgt, bindings); ok {
		t.Fatal("selected ambiguous account")
	}
	bindings[targetIdentity(tgt)] = b
	if _, ok := automaticPortableLocation(tgt, bindings); ok {
		t.Fatal("overrode explicitly chosen account")
	}
	if err := os.RemoveAll(b.Live); err != nil {
		t.Fatal(err)
	}
	if _, ok := automaticPortableLocation(tgt, bindings); ok {
		t.Fatal("silently replaced unavailable binding")
	}
	if readMarker(t, a.Live) != "original" || exists(a.store()) {
		t.Fatal("modified original save")
	}
}

func TestAutomaticEmulatorLocation(t *testing.T) {
	r := t.TempDir()
	m := filepath.Join(r, "Lichii", "load", ootTitleID)
	a := portableFixture(t, filepath.Join(r, "Lichii", "nand", "user", "save", "0000000000000000", fixtureAccount, ootTitleID), "emulator")
	portableFixture(t, filepath.Join(r, "Eden", "nand", "user", "save", "0000000000000000", fixtureAccount, ootTitleID), "unrelated")
	tgt := Target{"Emulator", m, m, ""}
	if got, ok := automaticPortableLocation(tgt, nil); !ok || got != a {
		t.Fatal(got, ok)
	}
	if exists(a.store()) {
		t.Fatal("created save state during detection")
	}
	if _, ok := automaticPortableLocation(Target{"Longshot Nightly", r, m, ""}, nil); ok {
		t.Fatal("changed Nightly behavior")
	}
}
