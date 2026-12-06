package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLibrarySelectionAndSearch(t *testing.T) {
	ms := []Mod{{Name: "Alpha", Rel: "a"}, {Name: "Beta", Rel: "b"}}
	display := func(m Mod) string {
		if m.Rel == "b" {
			return "Better name"
		}
		return m.Name
	}
	if m, ok := selectedLibrary(ms, "b"); !ok || m.Rel != "b" {
		t.Fatal(m)
	}
	if m, ok := selectedLibrary(filterLibrary(ms, "better", display), "a"); !ok || m.Rel != "b" {
		t.Fatal(m)
	}
	if _, ok := selectedLibrary(filterLibrary(ms, "no match", display), "b"); ok {
		t.Fatal("stale selection")
	}
}
func TestLibraryAlias(t *testing.T) {
	root := t.TempDir()
	nightPut(t, filepath.Join(root, "mod", "romfs", "x.zs"), "x")
	if err := saveAlias(root, "mod", "A Nice Name"); err != nil {
		t.Fatal(err)
	}
	a, err := readAliases(root)
	if err != nil || a["mod"] != "A Nice Name" || !exists(filepath.Join(root, "mod", "romfs", "x.zs")) {
		t.Fatal(a, err)
	}
	if err := saveAlias(root, "mod", "\n"); err == nil {
		t.Fatal("accepted invalid name")
	}
}
func TestNightlyReorderPreservesState(t *testing.T) {
	e, _ := directFixture(t)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "test.zs"), "x")
	for _, n := range []string{"alpha.zip", "beta.zip", "gamma.zip"} {
		if _, err := installLocalRomFS(e, src, n); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(e.Profile.Directory, "mods.json")
	nightPut(t, p, `{"mods":[{"id":"local/alpha","enabled":false,"extra":7},{"id":"local/beta","enabled":true},{"id":"unknown/other","enabled":false}],"extra":"keep"}`)
	if err := reorderNightly(e, "beta", -1); err != nil {
		t.Fatal(err)
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 3 || ms[0].Rel != "beta" || ms[1].Rel != "alpha" || ms[1].Enabled || ms[2].Rel != "gamma" {
		t.Fatal(ms, err)
	}
	b, _ := os.ReadFile(p)
	var v map[string]json.RawMessage
	json.Unmarshal(b, &v)
	if string(v["extra"]) != `"keep"` || !strings.Contains(string(b), "unknown/other") || !strings.Contains(string(b), `"extra": 7`) {
		t.Fatal(string(b))
	}
	if codeChangePending(e) {
		t.Fatal("unnecessary rebuild")
	}
	if err := reorderNightly(e, "beta", -1); err == nil {
		t.Fatal("moved beyond beginning")
	}
}
func TestNightlyReorderFresh(t *testing.T) {
	e, _ := directFixture(t)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "test.zs"), "x")
	for _, n := range []string{"alpha.zip", "beta.zip"} {
		if _, err := installLocalRomFS(e, src, n); err != nil {
			t.Fatal(err)
		}
	}
	if err := reorderNightly(e, "beta", -1); err != nil {
		t.Fatal(err)
	}
	ms, err := managedMods(e)
	if err != nil || ms[0].Rel != "beta" || ms[1].Rel != "alpha" {
		t.Fatal(ms, err)
	}
}
func TestNightlyReorderRefusesUnknown(t *testing.T) {
	e, _ := directFixture(t)
	r := e.Profile.ModsDirectory
	nightPut(t, filepath.Join(r, "alpha", "romfs", "a.zs"), "x")
	nightPut(t, filepath.Join(r, "alpha", "mod.json"), `{"id":"external/alpha"}`)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "a.zs"), "x")
	if _, err := installLocalRomFS(e, src, "beta.zip"); err != nil {
		t.Fatal(err)
	}
	if err := reorderNightly(e, "beta", -1); err == nil {
		t.Fatal("registered unknown package")
	}
	if exists(filepath.Join(e.Profile.Directory, "mods.json")) {
		t.Fatal("list written")
	}
}
func TestLibraryFolderArchive(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nice", "romfs")
	nightPut(t, filepath.Join(root, "a.zs"), "test")
	p, cleanup, err := folderArchive(root)
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	d := t.TempDir()
	if err := extractZip(p, d); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(d, "romfs", "a.zs")) {
		t.Fatal("romfs wrapper missing")
	}
}
