package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewDecode(t *testing.T) {
	im := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	im.Set(0, 0, color.NRGBA{R: 255, A: 255})
	var b bytes.Buffer
	png.Encode(&b, im)
	p, e := previewDecode(b.Bytes())
	if e != nil || p.W != 2 || p.H != 1 || p.Data[2] != 255 {
		t.Fatal(p, e)
	}
	if _, e = previewDecode([]byte("bad")); e == nil {
		t.Fatal("accepted bad image")
	}
}
func TestPreviewURL(t *testing.T) {
	i := gbImage{Base: "https://images.gamebanana.com/img/ss/mods", File: "a.png", Small: "a_220.png"}
	if i.location(false) != "https://images.gamebanana.com/img/ss/mods/a_220.png" {
		t.Fatal(i.location(false))
	}
	i.Base = "https://evil.example"
	if i.location(false) != "" {
		t.Fatal("unsafe host")
	}
}
func TestNightlyUnregisteredVisible(t *testing.T) {
	e, _ := directFixture(t)
	nightPut(t, filepath.Join(e.Profile.ModsDirectory, "unregistered", "romfs", "Mals", "x"), "x")
	m, err := managedMods(e)
	if err != nil || len(m) != 1 || m[0].State != "IMPORT REQUIRED" || m[0].Enabled || m[0].Managed {
		t.Fatal(m, err)
	}
}
func TestNightlyArchiveVisible(t *testing.T) {
	e, _ := directFixture(t)
	os.MkdirAll(e.Profile.ModsDirectory, 0755)
	f, err := os.Create(filepath.Join(e.Profile.ModsDirectory, "pack.lsmod"))
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for n, v := range map[string]string{"mod.json": `{"id":"local/test","name":"Test","version":"1.0"}`, "romfs/Mals/a": "test"} {
		p, _ := w.Create(n)
		p.Write([]byte(v))
	}
	w.Close()
	f.Close()
	m, err := managedMods(e)
	if err != nil || len(m) != 1 || m[0].Name != "Test" || !m[0].Enabled || m[0].Version != "1.0" {
		t.Fatal(m, err)
	}
}
func TestUnknownDownloadsNotZero(t *testing.T) {
	if (gbMod{}).downloadLabel() != "Downloads unavailable" {
		t.Fatal("missing data displayed as zero")
	}
	n := 0
	if (gbMod{Downloads: &n}).downloadLabel() != "0 downloads" {
		t.Fatal("zero not shown")
	}
}
