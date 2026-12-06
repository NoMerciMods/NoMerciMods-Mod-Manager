package main

import (
	"os"
	"path/filepath"
	"testing"
)

func nightPut(t *testing.T, p, s string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(s), 0644); e != nil {
		t.Fatal(e)
	}
}
func nightFixture(t *testing.T, r, id, version string) string {
	d := filepath.Join(r, "versions", id, "builds", "default")
	nightPut(t, filepath.Join(d, "longshot.exe"), "fixture")
	nightPut(t, filepath.Join(d, "longshot_build.json"), `{"builder":"nightly-905-b22bfce2","features":["profile","launcher_startup","organized_build","managed_profile_id"]}`)
	nightPut(t, filepath.Join(d, "longshot_version.txt"), "version="+version+"\n")
	nightPut(t, filepath.Join(d, "data", "image.bin"), "fixture")
	nightPut(t, filepath.Join(d, "data", "longshot_romfs.idx"), "fixture")
	return d
}
func accept(string) bool { return true }
func TestNightly(t *testing.T) {
	r := t.TempDir()
	d := nightFixture(t, r, "random-directory", "nightly-905-b22bfce2")
	p := filepath.Join(r, "profiles", "default")
	nightPut(t, filepath.Join(p, "profile.json"), `{"name":"Default"}`)
	os.MkdirAll(filepath.Join(p, "mods"), 0755)
	b := detect([]string{r, r}, accept)
	if len(b) != 1 || b[0].Directory != d || len(b[0].Profiles) != 1 || b[0].Profiles[0].ModsDirectory != filepath.Join(p, "mods") || !b[0].DetectionOnly {
		t.Fatalf("%+v", b)
	}
}
func TestSeparateCopies(t *testing.T) {
	r := t.TempDir()
	nightFixture(t, r, "one", "nightly-905-b22bfce2")
	nightFixture(t, r, "two", "nightly-905-b22bfce2")
	b := detect([]string{r}, accept)
	if len(b) != 2 || b[1].Label != "Longshot nightly-905-b22bfce2 #2" {
		t.Fatalf("%+v", b)
	}
}
func TestRejectIncomplete(t *testing.T) {
	r := t.TempDir()
	d := nightFixture(t, r, "one", "nightly-905-b22bfce2")
	os.Remove(filepath.Join(d, "data", "image.bin"))
	if len(detect([]string{r}, accept)) != 0 {
		t.Fatal("accepted incomplete")
	}
}
func TestRejectLauncher(t *testing.T) {
	r := t.TempDir()
	nightFixture(t, r, "one", "nightly-905-b22bfce2")
	if len(detect([]string{r}, peGame)) != 0 {
		t.Fatal("accepted non-PE")
	}
}
func TestManagedStable(t *testing.T) {
	r := t.TempDir()
	nightFixture(t, r, "one", "3.2.0")
	if len(detect([]string{r}, accept)) != 1 {
		t.Fatal("missing managed stable")
	}
}
func TestNoProfileGuess(t *testing.T) {
	r := t.TempDir()
	nightFixture(t, r, "one", "nightly-905-b22bfce2")
	b := detect([]string{r}, accept)
	if len(b) != 1 || len(b[0].Profiles) != 0 {
		t.Fatal("guessed profile")
	}
}
func TestIgnoreReferences(t *testing.T) {
	r := t.TempDir()
	nightPut(t, filepath.Join(r, "longshot.exe"), "fixture")
	if len(detect([]string{r}, accept)) != 0 {
		t.Fatal("accepted unrelated file")
	}
}
