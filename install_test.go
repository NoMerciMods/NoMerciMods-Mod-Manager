package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func zipFixture(t *testing.T, names ...string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "mod.zip")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for _, n := range names {
		w, e := z.Create(n)
		if e != nil {
			t.Fatal(e)
		}
		w.Write([]byte("sample"))
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	f.Close()
	return p
}
func TestImportZIP(t *testing.T) {
	d := t.TempDir()
	if e := unpackZip(zipFixture(t, "Mod/romfs/Mals/test.sarc.zs", "Mod/exefs/test.ips"), d); e != nil {
		t.Fatal(e)
	}
	r := modRoots(d)
	if len(r) != 1 || filepath.Base(r[0]) != "Mod" {
		t.Fatal(r)
	}
}
func TestUnsafeZIP(t *testing.T) {
	for _, n := range []string{"../evil", "/evil", "C:/evil", "mod/../evil", "mod/evil:stream", "mod/CON.txt", "mod/evil.", "mod\\evil"} {
		t.Run(n, func(t *testing.T) {
			if e := unpackZip(zipFixture(t, n), t.TempDir()); e == nil {
				t.Fatal("accepted", n)
			}
		})
	}
}
func TestDuplicateZIP(t *testing.T) {
	if e := unpackZip(zipFixture(t, "a/file", "a/FILE"), t.TempDir()); e == nil {
		t.Fatal("accepted duplicate")
	}
}
func TestNativeZIP(t *testing.T) {
	d := t.TempDir()
	if e := unpackZip(zipFixture(t, "mod.json", "romfs/test"), d); e != nil {
		t.Fatal(e)
	}
	if r := modRoots(d); len(r) != 1 || r[0] != d {
		t.Fatal(r)
	}
}
func TestVariantZIP(t *testing.T) {
	d := t.TempDir()
	if e := unpackZip(zipFixture(t, "v1/romfs/test", "v2/romfs/test"), d); e != nil {
		t.Fatal(e)
	}
	if r := modRoots(d); len(r) != 2 {
		t.Fatal(r)
	}
}
func TestImportArgs(t *testing.T) {
	for _, n := range []bool{false, true} {
		op := "import"
		if n {
			op = "add"
		}
		if !reflect.DeepEqual(importArgs("profile", "source", n), []string{"mod", op, "source", "--profile", "profile"}) {
			t.Fatal(n)
		}
	}
}
func TestVerifyProfile(t *testing.T) {
	d := t.TempDir()
	raw, _ := json.Marshal(map[string]any{"type": "info", "profile": map[string]any{"dir": d, "exists": true}})
	if e := verifyProfileInfo(raw, d); e != nil {
		t.Fatal(e)
	}
	if e := verifyProfileInfo(raw, t.TempDir()); e == nil {
		t.Fatal("wrong profile")
	}
	if e := verifyProfileInfo([]byte("{}"), d); e == nil {
		t.Fatal("bad info")
	}
}
func TestInstalledMods(t *testing.T) {
	d := t.TempDir()
	nightPut(t, filepath.Join(d, "mods", "local~test", "mod.json"), `{"id":"local/test","name":"Test"}`)
	nightPut(t, filepath.Join(d, "mods", "local~test", "exefs", "a.ips"), "patch")
	nightPut(t, filepath.Join(d, "mods.json"), `{"mods":[{"id":"local/test","enabled":true,"unknown":1}]}`)
	r := installedMods(d)
	if len(r) != 1 || r[0].State != "Enabled in list" || !r[0].Code {
		t.Fatal(r)
	}
}
func TestBuilderLocation(t *testing.T) {
	_, v := directFixture(t)
	if _, e := builderFor(v, accept); e == nil {
		t.Fatal("accepted missing builder")
	}
	p := filepath.Join(filepath.Dir(filepath.Dir(v.Dir)), "Longshot.exe")
	nightPut(t, p, "builder")
	if r, e := builderFor(v, accept); r != p || e != nil {
		t.Fatal(r, e)
	}
}
