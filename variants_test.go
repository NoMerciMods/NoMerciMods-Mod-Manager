package main

import (
	"archive/zip"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func variantZip(t *testing.T, p string, files map[string]string) {
	t.Helper()
	f, e := os.Create(p)
	if e != nil {
		t.Fatal(e)
	}
	z := zip.NewWriter(f)
	for n, v := range files {
		w, e := z.Create(n)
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
}
func TestNestedVariantSelection(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "mods.zip")
	variantZip(t, p, map[string]string{"Easy/romfs/a": "easy", "Hard/romfs/a": "hard", "Normal/romfs/a": "normal"})
	out, cleanup, single, e := prepareVariantFor(p, func(v []packageVariant) int {
		if len(v) != 3 {
			t.Fatal(v)
		}
		for i, x := range v {
			if strings.HasSuffix(x.Label, "Hard") {
				return i
			}
		}
		return -1
	}, "Longshot Nightly")
	defer cleanup()
	if e != nil || single {
		t.Fatal(e, single)
	}
	dst := filepath.Join(d, "out")
	if e = os.Mkdir(dst, 0700); e != nil {
		t.Fatal(e)
	}
	if e = unpackArchive(out, dst); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(dst, "romfs", "a"))
	if e != nil || string(b) != "hard" {
		t.Fatal(string(b), e)
	}
}
func TestArchiveWithinArchive(t *testing.T) {
	d := t.TempDir()
	a := filepath.Join(d, "A.zip")
	b := filepath.Join(d, "B.zip")
	variantZip(t, a, map[string]string{"romfs/a": "a"})
	variantZip(t, b, map[string]string{"romfs/a": "b"})
	aa, _ := os.ReadFile(a)
	bb, _ := os.ReadFile(b)
	p := filepath.Join(d, "pack.zip")
	variantZip(t, p, map[string]string{"versions/A.zip": string(aa), "versions/B.zip": string(bb)})
	out, c, _, e := prepareVariantFor(p, func(v []packageVariant) int { return 1 }, "Longshot Nightly")
	defer c()
	if e != nil {
		t.Fatal(e)
	}
	dst := filepath.Join(d, "out")
	os.Mkdir(dst, 0700)
	if e = unpackArchive(out, dst); e != nil {
		t.Fatal(e)
	}
	data, _ := os.ReadFile(filepath.Join(dst, "romfs/a"))
	if string(data) != "b" {
		t.Fatal(string(data))
	}
}
func TestVariantCancel(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "p.zip")
	variantZip(t, p, map[string]string{"A/romfs/a": "a", "B/romfs/a": "b"})
	out, c, _, e := prepareVariantFor(p, func([]packageVariant) int { return -1 }, "Longshot Nightly")
	defer c()
	if out != "" || !errors.Is(e, errVariantCancelled) {
		t.Fatal(out, e)
	}
}
func TestVariantPlatformCompatibility(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "p.zip")
	variantZip(t, p, map[string]string{"A/exefs/subsdk9": "code", "B/romfs/a": "b"})
	out, c, single, e := prepareVariantFor(p, func(v []packageVariant) int {
		if len(v) != 2 || v[0].Unavailable == "" || v[1].Unavailable != "" {
			t.Fatal(v)
		}
		return 1
	}, "Longshot Nightly")
	defer c()
	if e != nil || !single || out == p {
		t.Fatal(out, e, single)
	}
	variantZip(t, p, map[string]string{"exefs/subsdk9": "code"})
	_, c, _, e = prepareVariantFor(p, nil, "Longshot Nightly")
	defer c()
	if !errors.Is(e, errPackageUnavailable) {
		t.Fatal(e)
	}
}
func TestVariantRomFSArchiveOpaque(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "p.zip")
	variantZip(t, p, map[string]string{"romfs/a.zip": "not a zip but game resource"})
	out, c, s, e := prepareVariantFor(p, nil, "Longshot Nightly")
	defer c()
	if e != nil || !s || out != p {
		t.Fatal(out, e, s)
	}
}
func TestVariantNoPayload(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "p.zip")
	variantZip(t, p, map[string]string{"readme.txt": "instructions"})
	_, c, _, e := prepareVariantFor(p, nil, "Longshot Nightly")
	defer c()
	if !errors.Is(e, errNoVariant) {
		t.Fatal(e)
	}
}
func TestVariantUnsafeNested(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "p.zip")
	variantZip(t, p, map[string]string{"../escape/romfs/a": "bad"})
	_, c, _, e := prepareVariantFor(p, nil, "Longshot Nightly")
	defer c()
	if e == nil {
		t.Fatal("accepted unsafe archive")
	}
}
func TestGBFileSafety(t *testing.T) {
	url := "https://gamebanana.com/dl/123"
	for _, tc := range []struct {
		name, url, platform string
		size                int64
		want                bool
	}{
		{"ok.zip", url, "Longshot Nightly", 0, true},
		{"setup.exe", url, "Longshot Nightly", 0, false},
		{"m.lsmod", url, "Emulator", 0, false},
		{"m.lsmod", url, "Longshot Nightly", 0, true},
		{"m.zip", "https://other.example/file", "Longshot Nightly", 0, false},
		{"../m.zip", url, "Longshot Nightly", 0, false},
		{"m.zip", url, "Longshot Nightly", (4 << 30) + 1, false},
	} {
		if got := availableFile(gbFile{Name: tc.name, URL: tc.url, Size: tc.size}, tc.platform); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestLocalFolderVariants(t *testing.T) {
	d := t.TempDir()
	put(t, filepath.Join(d, "wrapper", "one", "romfs", "a"), "one")
	put(t, filepath.Join(d, "wrapper", "two", "romfs", "a"), "two")
	out, c, _, e := prepareVariantFor(d, func(v []packageVariant) int {
		if len(v) != 2 {
			t.Fatal(v)
		}
		return 1
	}, "Longshot Nightly")
	defer c()
	if e != nil {
		t.Fatal(e)
	}
	dst := t.TempDir()
	if e = unpackArchive(out, dst); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(dst, "romfs", "a"))
	if e != nil || string(b) != "two" {
		t.Fatal(string(b), e)
	}
}

func TestAvailabilityUpdatePolicy(t *testing.T) {
	m := Mod{Managed: true, Kind: "RomFS"}
	if gbUpdateSupported(m, "Longshot Nightly") || !gbUpdateSupported(m, "Emulator") {
		t.Fatal("wrong update policy")
	}
	m.LocalFallback = true
	if !gbUpdateSupported(m, "Longshot Nightly") {
		t.Fatal("safe local update not allowed")
	}
	m.Kind = "ExeFS / rebuild may be required"
	if gbUpdateSupported(m, "Longshot Nightly") {
		t.Fatal("code update should not claim supported")
	}
}
