package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func put(t *testing.T, p, s string) {
	t.Helper()
	if e := os.MkdirAll(filepath.Dir(p), 0755); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(p, []byte(s), 0644); e != nil {
		t.Fatal(e)
	}
}
func fixture(t *testing.T) Target {
	t.Helper()
	d := t.TempDir()
	put(t, filepath.Join(d, "longshot.exe"), "fixture not executable")
	p, e := resolveTarget(d, "Longshot")
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func packageDir(t *testing.T, name, value string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	put(t, filepath.Join(p, "romfs", "Pack", "Actor", "Test.pack.zs"), value)
	return p
}
func zipFile(t *testing.T, entries map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "mod.zip")
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for k, v := range entries {
		w, e := z.Create(k)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write([]byte(v)); e != nil {
			t.Fatal(e)
		}
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = f.Close(); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestInstallToggleConflictBackupRestore(t *testing.T) {
	g := fixture(t)
	a := packageDir(t, "Alpha", "old")
	b := packageDir(t, "Beta", "other")
	if _, e := g.install(a, nil); e != nil {
		t.Fatal(e)
	}
	if _, e := g.install(b, nil); e != nil {
		t.Fatal(e)
	}
	ms, e := scan(g)
	if e != nil || len(ms) != 2 || len(conflicts(ms)) != 1 {
		t.Fatalf("%+v %v", ms, e)
	}
	if e = g.toggle(ms[0]); e != nil {
		t.Fatal(e)
	}
	ms, e = scan(g)
	if e != nil || len(conflicts(ms)) != 0 {
		t.Fatal(ms, e)
	}
	var off Mod
	for _, m := range ms {
		if !m.Enabled {
			off = m
		}
	}
	if e = g.toggle(off); e != nil {
		t.Fatal(e)
	}
	ms, e = scan(g)
	if e != nil || len(conflicts(ms)) != 1 {
		t.Fatal(ms, e)
	}
	backup, e := g.archive(ms[0])
	if e != nil {
		t.Fatal(e)
	}
	if exists(filepath.Join(g.Mods, ms[0].Rel)) {
		t.Fatal("still installed")
	}
	bs, e := g.backups()
	if e != nil || len(bs) != 1 {
		t.Fatal(bs, e)
	}
	if e = g.restore(backup); e != nil {
		t.Fatal(e)
	}
	ms, e = scan(g)
	if e != nil || len(ms) != 2 {
		t.Fatal(ms, e)
	}
}
func TestUpdatePreservesOldAndRejectsBad(t *testing.T) {
	g := fixture(t)
	p := packageDir(t, "Alpha", "old")
	if _, e := g.install(p, nil); e != nil {
		t.Fatal(e)
	}
	ms, _ := scan(g)
	bad := zipFile(t, map[string]string{"romfs/a": "new", "setup.cmd": "do not run"})
	if _, e := g.install(bad, &ms[0]); e == nil {
		t.Fatal("bad update accepted")
	}
	dest := filepath.Join(g.Mods, "Alpha", "romfs", "Pack", "Actor", "Test.pack.zs")
	b, _ := os.ReadFile(dest)
	if string(b) != "old" {
		t.Fatal(string(b))
	}
	if _, e := g.install(packageDir(t, "new", "new"), &ms[0]); e != nil {
		t.Fatal(e)
	}
	b, _ = os.ReadFile(dest)
	if string(b) != "new" {
		t.Fatal(string(b))
	}
	bs, e := g.backups()
	if e != nil || len(bs) != 1 {
		t.Fatal(bs, e)
	}
	if e = g.restore(bs[0]); e == nil {
		t.Fatal("overwrote existing mod")
	}
	old, _ := os.ReadFile(filepath.Join(g.backupRoot(), bs[0].ID, "mod", "romfs", "Pack", "Actor", "Test.pack.zs"))
	if string(old) != "old" {
		t.Fatal(string(old))
	}
}
func TestZIPImportAndUnsafePaths(t *testing.T) {
	g := fixture(t)
	p := zipFile(t, map[string]string{"Wrapper/romfs/Pack/a.zs": "ok", "Wrapper/readme.txt": "docs"})
	if n, e := g.install(p, nil); e != nil || n != "Wrapper" {
		t.Fatal(n, e)
	}
	for _, n := range []string{"../escape", "/absolute", "C:/x", "romfs/CON.txt", "romfs/file. ", "romfs/a:stream", "romfs/../x", "romfs\\..\\x"} {
		t.Run(n, func(t *testing.T) {
			p := zipFile(t, map[string]string{n: "unsafe"})
			if _, e := g.install(p, nil); e == nil {
				t.Fatal("accepted unsafe archive")
			}
		})
	}
	if _, e := g.install(zipFile(t, map[string]string{"a/romfs/a": "a", "b/romfs/b": "b"}), nil); e == nil {
		t.Fatal("multiple payloads accepted")
	}
}
func TestLoaderJSONPreservesFieldsAndOrder(t *testing.T) {
	g := fixture(t)
	for _, n := range []string{"A", "B", "C"} {
		if _, e := g.install(packageDir(t, n, n), nil); e != nil {
			t.Fatal(e)
		}
	}
	p := filepath.Join(g.Root, "user", "mods.json")
	put(t, p, `{"mods":[{"id":"local/B","enabled":false,"extra":42},{"id":"local/A","enabled":true}],"cheats":{"x":true},"future":"keep"}`)
	ms, e := scan(g)
	if e != nil || ms[0].Rel != "B" || ms[0].Enabled {
		t.Fatal(ms, e)
	}
	if e = g.toggle(ms[0]); e != nil {
		t.Fatal(e)
	}
	ms, e = scan(g)
	if e != nil || !ms[0].Enabled {
		t.Fatal(ms, e)
	}
	if e = g.reorder(ms, 0, 1); e != nil {
		t.Fatal(e)
	}
	ms, e = scan(g)
	if e != nil || ms[0].Rel != "A" || ms[1].Rel != "B" {
		t.Fatal(ms, e)
	}
	b, _ := os.ReadFile(p)
	var doc map[string]json.RawMessage
	if json.Unmarshal(b, &doc) != nil || string(doc["future"]) != `"keep"` || !strings.Contains(string(b), `"extra": 42`) || !strings.Contains(string(b), `"cheats"`) {
		t.Fatal(string(b))
	}
}
func TestUnsupportedAndNested(t *testing.T) {
	g := fixture(t)
	put(t, filepath.Join(g.Mods, "contents", "title", "Nested", "romfs", "a"), "x")
	put(t, filepath.Join(g.Mods, "Code", "romfs", "a"), "x")
	put(t, filepath.Join(g.Mods, "Code", "exefs", "a.ips"), "x")
	ms, e := scan(g)
	if e != nil || len(ms) != 2 {
		t.Fatal(ms, e)
	}
	for _, m := range ms {
		if m.Managed {
			t.Fatal("unsupported marked manageable", m)
		}
	}
	p := packageDir(t, "bad", "x")
	put(t, filepath.Join(p, "plugin.dll"), "x")
	if _, e = g.install(p, nil); e == nil {
		t.Fatal("code accepted")
	}
}
func TestDuplicateDoesNotOverwrite(t *testing.T) {
	g := fixture(t)
	if _, e := g.install(packageDir(t, "A", "old"), nil); e != nil {
		t.Fatal(e)
	}
	if _, e := g.install(packageDir(t, "A", "new"), nil); e == nil {
		t.Fatal("duplicate accepted")
	}
	b, _ := os.ReadFile(filepath.Join(g.Mods, "A", "romfs", "Pack", "Actor", "Test.pack.zs"))
	if string(b) != "old" {
		t.Fatal(string(b))
	}
}
