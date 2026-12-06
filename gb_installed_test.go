package main

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestGBInstallState(t *testing.T) {
	m := gbMod{ID: 42, Name: "No Hand Holding - Enemies", Version: "1.2.0"}
	v := Mod{Name: "no-hand-holding-enemies-v110", Rel: "no-hand-holding-enemies-v110", Version: "1.0.0"}
	rs := gbReceipts{}
	a, _, _ := gbState(m, nil, rs)
	if a != "Install" {
		t.Fatal(a)
	}
	a, _, _ = gbState(m, []Mod{v}, rs)
	if a != "Installed" {
		t.Fatal(a)
	}
	rs[v.Rel] = gbReceipt{ID: 42, Version: "1.1.0", Rel: v.Rel}
	a, _, _ = gbState(m, []Mod{v}, rs)
	if a != "Update" {
		t.Fatal(a)
	}
	m.Version = "1.0.0"
	a, _, _ = gbState(m, []Mod{v}, rs)
	if a != "Installed" {
		t.Fatal(a)
	}
	a, _, _ = gbState(m, nil, rs)
	if a != "Install" {
		t.Fatal(a)
	}
}
func TestGBVersions(t *testing.T) {
	for _, x := range []struct {
		a, b string
		want bool
	}{{"1.10", "1.9", true}, {"v1.2.0", "1.2", false}, {"1.0", "2.0", false}, {"", "1.0", false}, {"1.1-beta", "1.0", false}} {
		if newerGB(x.a, x.b) != x.want {
			t.Fatal(x)
		}
	}
}
func TestGBReceiptPersistence(t *testing.T) {
	p := t.TempDir()
	r := gbReceipt{ID: 42, Version: "1.2", Rel: "Test"}
	if err := saveGBReceipt(p, r); err != nil {
		t.Fatal(err)
	}
	rs, e := readGBReceipts(p)
	if e != nil || rs[r.Rel] != r {
		t.Fatal(rs, e)
	}
	rs, e = readGBReceipts(t.TempDir())
	if e != nil || len(rs) != 0 {
		t.Fatal("profile leak")
	}
}
func TestGBUpdateLocal(t *testing.T) {
	e, _ := directFixture(t)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "x.zs"), "old")
	if _, er := installLocalRomFS(e, src, "plain.zip"); er != nil {
		t.Fatal(er)
	}
	mods, er := managedMods(e)
	if er != nil || len(mods) != 1 {
		t.Fatal(mods, er)
	}
	if er = localRomFSAction(e, mods[0], "disable"); er != nil {
		t.Fatal(er)
	}
	z := filepath.Join(t.TempDir(), "new.zip")
	f, _ := os.Create(z)
	w := zip.NewWriter(f)
	a, _ := w.Create("romfs/x.zs")
	a.Write([]byte("new"))
	w.Close()
	f.Close()
	if er = updateLocalGB(e, z, mods[0], "2.0.0"); er != nil {
		t.Fatal(er)
	}
	ms, er := managedMods(e)
	if er != nil || len(ms) != 1 || ms[0].Enabled || ms[0].Version != "2.0.0" {
		t.Fatal(ms, er)
	}
	b, _ := os.ReadFile(filepath.Join(e.Profile.ModsDirectory, ms[0].Rel, "romfs", "x.zs"))
	if string(b) != "new" {
		t.Fatal(string(b))
	}
}

func TestNightlyEmulatorModule(t *testing.T) {
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "exefs", "patch.ips"), "p")
	if err := checkNightlyCodeModules(src); err != nil {
		t.Fatal(err)
	}
	nightPut(t, filepath.Join(src, "exefs", "subsdk9"), "code")
	if err := checkNightlyCodeModules(src); err == nil {
		t.Fatal("unsupported module accepted")
	}
}
func TestGBUpdateRejectsCodeAndPreservesOld(t *testing.T) {
	e, _ := directFixture(t)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "x.zs"), "old")
	if _, er := installLocalRomFS(e, src, "plain.zip"); er != nil {
		t.Fatal(er)
	}
	mods, er := managedMods(e)
	if er != nil || len(mods) != 1 {
		t.Fatal(mods, er)
	}
	z := filepath.Join(t.TempDir(), "mixed.zip")
	f, _ := os.Create(z)
	w := zip.NewWriter(f)
	a, _ := w.Create("romfs/x.zs")
	a.Write([]byte("new"))
	a, _ = w.Create("exefs/subsdk9")
	a.Write([]byte("code"))
	w.Close()
	f.Close()
	if er = updateLocalGB(e, z, mods[0], "2.0.0"); er == nil {
		t.Fatal("code accepted")
	}
	b, _ := os.ReadFile(filepath.Join(e.Profile.ModsDirectory, mods[0].Rel, "romfs", "x.zs"))
	if string(b) != "old" {
		t.Fatal(string(b))
	}
}
