package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRCEmulatorCheatLifecycle(t *testing.T) {
	target := emFixture(t)
	src := filepath.Join(t.TempDir(), "CheatPack")
	code := "[Example]\n80000030\n20000000\n"
	file := filepath.Join("cheats", cheatBuild[:16]+".txt")
	put(t, filepath.Join(src, file), code)
	n, e := target.install(src, nil)
	if e != nil || n != "CheatPack" {
		t.Fatal(n, e)
	}
	get := func() Mod {
		t.Helper()
		m, e := scan(target)
		if e != nil || len(m) != 1 || !m[0].Managed || m[0].Kind != "Runtime cheats" {
			t.Fatal(m, e)
		}
		return m[0]
	}
	m := get()
	if !m.Enabled {
		t.Fatal(m)
	}
	if e = target.toggle(m); e != nil {
		t.Fatal(e)
	}
	m = get()
	if m.Enabled {
		t.Fatal(m)
	}
	if b, e := os.ReadFile(filepath.Join(target.modPath(m), file)); e != nil || string(b) != code {
		t.Fatal(string(b), e)
	}
	if e = target.toggle(m); e != nil {
		t.Fatal(e)
	}
	b, e := target.archive(get())
	if e != nil {
		t.Fatal(e)
	}
	if e = target.restore(b); e != nil {
		t.Fatal(e)
	}
	if !get().Enabled {
		t.Fatal("restore lost state")
	}
}
func TestRCEmulatorCheatRejected(t *testing.T) {
	for _, tc := range []struct{ file, data string }{
		{"cheats/not-a-build.txt", "[Test]\n20000000\n"},
		{"cheats/0000000000000000.txt", "{Master}\n20000000\n"},
		{"cheats/0000000000000000.txt", "[Test]\ninvalid\n"},
		{"cheats/folder/0000000000000000.txt", "[Test]\n20000000\n"},
		{"cheats/0000000000000000.exe", "[Test]\n20000000\n"},
	} {
		t.Run(tc.file+tc.data, func(t *testing.T) {
			p := t.TempDir()
			put(t, filepath.Join(p, tc.file), tc.data)
			if validateEmulatorPackage(p) == nil {
				t.Fatal("unsafe package accepted")
			}
		})
	}
}
func TestRCVersionedEmulatorFolders(t *testing.T) {
	for _, tc := range []struct{ file, family string }{{"Fritchii-v1.2.3.exe", "Fritchii"}, {"Eglantine_2.4-rc1.exe", "Eglantine"}, {"Eden-2.1-qt.exe", "Eden"}, {"Orchid-1.4-setup.exe", ""}, {"EdenInstaller.exe", ""}} {
		if f := emulatorExecutableFamily(tc.file); f != tc.family {
			t.Fatal(tc, f)
		}
	}
	r := t.TempDir()
	d := filepath.Join(r, "Fritchii-v1.2", "load", ootTitleID)
	if e := os.MkdirAll(d, 0755); e != nil {
		t.Fatal(e)
	}
	a := emulatorTargets([]string{r})
	if len(a) != 1 || targetLabel(a[0]) != "Fritchii" {
		t.Fatal(a)
	}
}
func TestRCCustomModDirectory(t *testing.T) {
	t.Setenv("HOS_MODS", "")
	r := t.TempDir()
	exe := filepath.Join(r, "hookshot.exe")
	put(t, exe, "fixture")
	custom := filepath.Join(r, "Custom Mods")
	if e := os.Mkdir(custom, 0755); e != nil {
		t.Fatal(e)
	}
	env := filepath.Join(r, "hookshot_env.txt")
	put(t, env, "HOS_MODS="+custom+"\n")
	target, e := resolveTarget(r, "Hookshot")
	if e != nil || target.Mods != custom {
		t.Fatal(target, e)
	}
	if target.backupRoot() == filepath.Join(r, backupDir) {
		t.Fatal("custom archives not isolated")
	}
	src := filepath.Join(t.TempDir(), "VisualMod")
	put(t, filepath.Join(src, "romfs", "asset"), "x")
	if _, e = target.install(src, nil); e != nil {
		t.Fatal(e)
	}
	if !exists(filepath.Join(custom, "VisualMod", "romfs", "asset")) || exists(filepath.Join(r, "mods")) {
		t.Fatal("wrong target")
	}
	put(t, env, "HOS_MODS="+t.TempDir()+"\n")
	if _, e = resolveTarget(r, "Hookshot"); e == nil {
		t.Fatal("external override accepted")
	}
	put(t, env, "HOS_MODS=mods\n")
	if _, e = resolveTarget(r, "Hookshot"); e == nil {
		t.Fatal("ambiguous relative override accepted")
	}
	put(t, env, "HOS_MODS="+custom+"\n")
	put(t, filepath.Join(custom, "romfs", "asset"), "x")
	if _, e = resolveTarget(r, "Hookshot"); e == nil {
		t.Fatal("payload root accepted")
	}
}
func TestRCPersistentCatalog(t *testing.T) {
	config := filepath.Join(t.TempDir(), "settings.json")
	now := time.Now()
	k := gbCatalogKey{"Newest", 1, ""}
	rows := []gbMod{{ID: 1, Name: "Sample", Files: []gbFile{{URL: "https://files.gamebanana.com/a.zip"}}}}
	storeCatalogPage(config, k, rows, now)
	got, ok := loadCatalogPage(config, k, now.Add(time.Hour))
	if !ok || len(got) != 1 || got[0].Name != "Sample" || len(got[0].Files) != 0 || len(rows[0].Files) != 1 {
		t.Fatal(got, ok)
	}
	if _, ok = loadCatalogPage(config, k, now.Add(8*24*time.Hour)); ok {
		t.Fatal("expired cache")
	}
	if _, ok = loadCatalogPage(config, k, now.Add(-time.Hour)); ok {
		t.Fatal("future cache")
	}
	for _, other := range []gbCatalogKey{{"Newest", 2, ""}, {"MostLiked", 1, ""}, {"Newest", 1, "private search"}} {
		if _, ok = loadCatalogPage(config, other, now); ok {
			t.Fatal(other)
		}
	}
	if catalogDiskPath(config, gbCatalogKey{"Newest", 1, "private search"}) != "" {
		t.Fatal("persisting search")
	}
	p := catalogDiskPath(config, k)
	put(t, p, "invalid json")
	if _, ok = loadCatalogPage(config, k, now); ok {
		t.Fatal("invalid cache")
	}
}
func TestRCFreeSpace(t *testing.T) {
	if validateFreeSpace(0, 1) == nil || validateFreeSpace(1<<30, -1) == nil || validateFreeSpace(20<<20, 19<<20) == nil {
		t.Fatal("unsafe space allowed")
	}
	if validateFreeSpace(32<<20, 16<<20) != nil {
		t.Fatal("space rejected")
	}
}
func TestRCNamedNativeSaveAccount(t *testing.T) {
	r := t.TempDir()
	t.Setenv("APPDATA", r)
	t.Setenv("LOCALAPPDATA", r)
	root := filepath.Join(t.TempDir(), "Triforce")
	put(t, filepath.Join(root, "triforce.exe"), "fixture")
	p := filepath.Join(r, "Triforce", "save", fixtureAccount)
	l := portableFixture(t, p, "one")
	target, e := resolveTarget(root, "Triforce")
	if e != nil {
		t.Fatal(e)
	}
	got := portableCandidates(target)
	if len(got) != 1 || got[0] != l {
		t.Fatal(got)
	}
	next, e := l.create("Another adventure", "")
	if e != nil {
		t.Fatal(e)
	}
	if e = l.switchTo(next); e != nil {
		t.Fatal(e)
	}
	if e = l.switchTo("default"); e != nil {
		t.Fatal(e)
	}
	if readMarker(t, l.Live) != "one" {
		t.Fatal("save changed")
	}
	if _, e = portableLocationFor(filepath.Join(r, "unrelated", "save", fixtureAccount)); e == nil {
		t.Fatal("unknown account accepted")
	}
}
func TestRCMakoHookshotDiscovery(t *testing.T) {
	r := t.TempDir()
	p := filepath.Join(r, "Mako 3.4", "hookshot.exe")
	put(t, p, "fixture")
	got := nativeTargets([]string{r}, accept)
	if len(got) != 1 || got[0].Platform != "Hookshot" || !strings.Contains(targetLabel(got[0]), "Mako") {
		t.Fatal(got)
	}
}

func TestRCEmulatorZipVariant(t *testing.T) {
	target := emFixture(t)
	src := filepath.Join(t.TempDir(), "Mixed")
	put(t, filepath.Join(src, "romfs", "asset"), "data")
	put(t, filepath.Join(src, "cheats", cheatBuild[:16]+".txt"), "[Test]\n20000000\n")
	a, cleanup, _, e := prepareVariantFor(src, nil, "Emulator")
	if e != nil {
		t.Fatal(e)
	}
	defer cleanup()
	if e = inspectGBPackage(a, "Emulator"); e != nil {
		t.Fatal(e)
	}
	n, e := target.install(a, nil)
	if e != nil {
		t.Fatal(e)
	}
	if !exists(filepath.Join(target.Mods, n, "romfs", "asset")) || !exists(filepath.Join(target.Mods, n, "cheats", cheatBuild[:16]+".txt")) {
		t.Fatal("mixed payload lost")
	}
}
