package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeVersionDiscovery(t *testing.T) {
	r := t.TempDir()
	a := filepath.Join(r, "Games", "Longshot v3.1.1", "rc", "bin", "longshot.exe")
	b := filepath.Join(r, "Games", "Longshot v3.0.0-rc.5", "bin", "longshot.exe")
	c := filepath.Join(r, "Downloads", "another copy", "Longshot", "longshot.exe")
	d := filepath.Join(r, "Games", "Hookshot", "bin", "hookshot.exe")
	bad := filepath.Join(r, "Games", "bad", "longshot.exe")
	for _, p := range []string{a, b, c, d, bad, filepath.Join(r, "Games", "LongshotLauncher.exe"), filepath.Join(r, "Games", "Longshot v3.2", "mods", "fake", "longshot.exe")} {
		put(t, p, "fixture")
	}
	put(t, filepath.Join(filepath.Dir(a), "longshot_version.txt"), "version=v3.1.1\n")
	put(t, filepath.Join(filepath.Dir(b), "longshot_version.txt"), "version=3.0.0-rc.5\n")
	managed := nightFixture(t, filepath.Join(r, "Games", "Longshot", "data"), "id", "nightly-908-694ae582")
	// Also exclude incomplete managed metadata and portable Nightly executables.
	incomplete := filepath.Join(r, "Games", "Longshot", "versions", "old", "builds", "default", "longshot.exe")
	put(t, incomplete, "fixture")
	portable := filepath.Join(r, "Games", "Nightly Portable", "longshot.exe")
	put(t, portable, "fixture")
	put(t, filepath.Join(filepath.Dir(portable), "longshot_version.txt"), "version=nightly-908-694ae582\n")
	put(t, filepath.Join(r, "Games", "Longshot", "data", "profiles", "default", "profile.json"), `{"name":"Default"}`)
	out, discovered := nativeDiscovery([]string{r, filepath.Join(r, "Games"), r}, func(p string) bool { return p != bad })
	if len(detect(discovered, accept)) != 1 {
		t.Fatal("portable managed root not detected", discovered)
	}
	if len(out) != 4 {
		t.Fatalf("want 4 got %+v", out)
	}
	byExe := map[string]Target{}
	for _, v := range out {
		byExe[v.Exe] = v
	}
	for _, p := range []string{a, b, c, d} {
		if byExe[p].Exe != p {
			t.Fatal("missing", p)
		}
	}
	if byExe[a].Mods != filepath.Join(filepath.Dir(filepath.Dir(a)), "mods") {
		t.Fatal(byExe[a])
	}
	if targetLabel(byExe[a]) != "Longshot v3.1.1" || targetLabel(byExe[b]) != "Longshot 3.0.0-rc.5" {
		t.Fatal(out)
	}
	if len(detect([]string{filepath.Join(r, "Games", "Longshot", "data")}, accept)) != 1 {
		t.Fatal("managed detection regressed", managed)
	}
	if exists(byExe[a].Mods) {
		t.Fatal("discovery created mods folder")
	}
}
func TestNativeRootRC(t *testing.T) {
	r := t.TempDir()
	exe := filepath.Join(r, "Longshot 2.0", "rc", "longshot.exe")
	put(t, exe, "fixture")
	put(t, filepath.Join(r, "Longshot 2.0", "mods", "test", "romfs", "file"), "x")
	v, ok := nativeTargetForExe(exe, "Longshot", accept)
	if !ok || v.Root != filepath.Join(r, "Longshot 2.0") || !strings.Contains(targetLabel(v), "2.0") {
		t.Fatal(v, ok)
	}
}
