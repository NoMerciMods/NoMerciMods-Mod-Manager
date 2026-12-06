package main

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestTarArchiveValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		typ  byte
		ok   bool
	}{{"mod/romfs/a.bin", tar.TypeReg, true}, {"../escape", tar.TypeReg, false}, {"C:/bad", tar.TypeReg, false}, {"mod/CON.txt", tar.TypeReg, false}, {"mod/a", tar.TypeSymlink, false}, {"mod/a:stream", tar.TypeReg, false}} {
		t.Run(tc.name, func(t *testing.T) {
			var b bytes.Buffer
			tw := tar.NewWriter(&b)
			h := &tar.Header{Name: tc.name, Typeflag: tc.typ, Mode: 0600}
			if tc.typ == tar.TypeReg {
				h.Size = 3
			} else {
				h.Linkname = "outside"
			}
			if err := tw.WriteHeader(h); err != nil {
				t.Fatal(err)
			}
			if h.Size > 0 {
				tw.Write([]byte("abc"))
			}
			tw.Close()
			d := t.TempDir()
			err := unpackTarStream(&b, d)
			if (err == nil) != tc.ok {
				t.Fatalf("%v", err)
			}
			if tc.ok {
				p, e := os.ReadFile(filepath.Join(d, tc.name))
				if e != nil || string(p) != "abc" {
					t.Fatal(e)
				}
			}
		})
	}
}
func TestArchiveFormats(t *testing.T) {
	for _, n := range []string{"mod.zip", "mod.RAR", "mod.7z", "mod.lsmod"} {
		if !supportedArchive(n) {
			t.Fatal(n)
		}
	}
	if supportedArchive("a.exe") {
		t.Fatal("exe accepted")
	}
	for _, tc := range []struct {
		n  string
		b  []byte
		ok bool
	}{{"m.rar", []byte{'R', 'a', 'r', '!', 26, 7, 1, 0}, true}, {"m.7z", []byte{'7', 'z', 188, 175, 39, 28, 0, 4}, true}, {"m.rar", []byte("not a rar"), false}} {
		p := filepath.Join(t.TempDir(), tc.n)
		os.WriteFile(p, tc.b, 0600)
		if (checkArchiveMagic(p) == nil) != tc.ok {
			t.Fatal(tc.n)
		}
	}
}
