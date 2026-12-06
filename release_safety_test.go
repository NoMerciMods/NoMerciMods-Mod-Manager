package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestReleaseZipWindowsAliases(t *testing.T) {
	for _, entries := range []map[string]string{
		{"romfs/Pack/a": "a", "romfs/pack/b": "b"},
		{"romfs/Pack": "file", "romfs/Pack/a": "nested"},
		{"romfs/CON .txt": "alias"},
	} {
		for _, extract := range []func(string, string) error{unpackZip, extractZip} {
			p := zipFile(t, entries)
			if err := extract(p, t.TempDir()); err == nil {
				t.Fatal("accepted conflicting or unsafe paths", entries)
			}
		}
	}
}
func TestReleaseExternalLoaderEdit(t *testing.T) {
	g := fixture(t)
	p := filepath.Join(g.Root, "mods.json")
	put(t, p, `{"mods":[{"id":"local/A","enabled":true}]}`)
	l, e := readList(g)
	if e != nil {
		t.Fatal(e)
	}
	l.set("A", false)
	const replacement = `{"mods":[{"id":"local/A","enabled":true}],"external":"keep"}`
	put(t, p, replacement)
	if e = l.write(g); e == nil {
		t.Fatal("external edit overwritten")
	}
	b, _ := os.ReadFile(p)
	if string(b) != replacement {
		t.Fatal(string(b))
	}
}
func TestReleaseStaleOrderAndBounds(t *testing.T) {
	g := fixture(t)
	for _, n := range []string{"A", "B"} {
		if _, e := g.install(packageDir(t, n, n), nil); e != nil {
			t.Fatal(e)
		}
	}
	p := filepath.Join(g.Root, "mods.json")
	put(t, p, `{"mods":[{"id":"local/A","enabled":true},{"id":"local/B","enabled":true}]}`)
	ms, e := scan(g)
	if e != nil {
		t.Fatal(e)
	}
	for _, v := range [][2]int{{-1, 1}, {2, -1}, {0, 0}, {0, 99}} {
		if g.reorder(ms, v[0], v[1]) == nil {
			t.Fatal("accepted invalid move", v)
		}
	}
	const other = `{"mods":[{"id":"local/B","enabled":true},{"id":"local/A","enabled":false}]}`
	put(t, p, other)
	if g.reorder(ms, 0, 1) == nil {
		t.Fatal("accepted stale ordering")
	}
	b, _ := os.ReadFile(p)
	if string(b) != other {
		t.Fatal(string(b))
	}
}
func TestReleaseLinkedSettingsAncestor(t *testing.T) {
	g := fixture(t)
	outside := t.TempDir()
	put(t, filepath.Join(outside, "user", "mods.json"), `{"mods":[]}`)
	if err := os.Symlink(outside, filepath.Join(g.Root, "bin")); err != nil {
		t.Skip(err)
	}
	if _, err := readList(g); err == nil {
		t.Fatal("accepted linked intermediate folder")
	}
}
func TestReleaseMarkerCannotWriteThroughLink(t *testing.T) {
	e, _ := directFixture(t)
	outside := filepath.Join(t.TempDir(), "outside")
	put(t, outside, "unchanged")
	if err := os.Symlink(outside, changeMarker(e)); err != nil {
		t.Skip(err)
	}
	if markCodeChange(e) == nil {
		t.Fatal("accepted linked marker")
	}
	b, _ := os.ReadFile(outside)
	if string(b) != "unchanged" {
		t.Fatal(string(b))
	}
}
func TestReleaseVerificationNotJustTimestamp(t *testing.T) {
	e, _ := directFixture(t)
	if needsBuilderVerification(e) {
		t.Fatal("unexpected marker")
	}
	if err := markCodeChange(e); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(e.Build.Directory, "longshot_build.json"), now, now); err != nil {
		t.Fatal(err)
	}
	if !needsBuilderVerification(e) {
		t.Fatal("unrelated newer timestamp bypassed verification")
	}
}
func TestReleaseBuilderLogBound(t *testing.T) {
	var b builderLog
	prefix := []byte("{\"type\":\"info\"}\n")
	b.Write(prefix)
	for i := 0; i < 10; i++ {
		b.Write(bytes.Repeat([]byte("x"), 1<<20))
	}
	b.Write([]byte("last diagnostic"))
	out := b.Bytes()
	if len(out) > 2<<20+8193 || !bytes.HasPrefix(out, prefix) || !bytes.HasSuffix(out, []byte("last diagnostic")) {
		t.Fatal(len(out))
	}
}
func TestReleaseInterruptedDownload(t *testing.T) {
	var out bytes.Buffer
	if _, err := copyGB(&out, bytes.NewReader([]byte("short")), 10, nil); err == nil {
		t.Fatal("accepted truncated response")
	}
	out.Reset()
	if _, err := copyGBLimited(&out, bytes.NewReader([]byte("over-limit")), -1, nil, 3); err == nil {
		t.Fatal("accepted oversized response")
	}
}
func TestReleaseUnrelatedFilesAndSaves(t *testing.T) {
	g := fixture(t)
	save := filepath.Join(g.Root, "user", "saves", "slot_00", "save.bin")
	put(t, save, "SENTINEL")
	unrelated := filepath.Join(g.Root, "settings.ini")
	put(t, unrelated, "SENTINEL")
	if _, e := g.install(packageDir(t, "A", "old"), nil); e != nil {
		t.Fatal(e)
	}
	ms, _ := scan(g)
	if _, e := g.install(packageDir(t, "A", "new"), &ms[0]); e != nil {
		t.Fatal(e)
	}
	ms, _ = scan(g)
	if e := g.toggle(ms[0]); e != nil {
		t.Fatal(e)
	}
	ms, _ = scan(g)
	b, e := g.archive(ms[0])
	if e != nil {
		t.Fatal(e)
	}
	if e = g.restore(b); e != nil {
		t.Fatal(e)
	}
	for _, p := range []string{save, unrelated, g.Exe} {
		v, e := os.ReadFile(p)
		want := "SENTINEL"
		if p == g.Exe {
			want = "fixture not executable"
		}
		if e != nil || string(v) != want {
			t.Fatal(p, e, string(v))
		}
	}
}
func BenchmarkReleaseLibraryScan(b *testing.B) {
	root := b.TempDir()
	os.WriteFile(filepath.Join(root, "longshot.exe"), []byte("fixture"), 0600)
	g, e := resolveTarget(root, "Longshot")
	if e != nil {
		b.Fatal(e)
	}
	for i := 0; i < 100; i++ {
		p := filepath.Join(g.Mods, fmt.Sprintf("mod-%03d", i), "romfs", "Pack")
		if e = os.MkdirAll(p, 0700); e != nil {
			b.Fatal(e)
		}
		for j := 0; j < 50; j++ {
			if e = os.WriteFile(filepath.Join(p, fmt.Sprintf("file-%03d.zs", j)), []byte("fixture"), 0600); e != nil {
				b.Fatal(e)
			}
		}
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ms, e := scan(g)
		if e != nil || len(ms) != 100 {
			b.Fatal(len(ms), e)
		}
		_ = conflicts(ms)
	}
}
