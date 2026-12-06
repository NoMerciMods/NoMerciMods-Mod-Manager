package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSavedGamesIsolation(t *testing.T) {
	e, _ := directFixture(t)
	p := e.Profile.Directory
	raw := []byte(`{"format":1,"name":"Default","game":"D:/test.nup","mods":[{"id":"example"}],"start_slot":3,"save_names":{"slot_00":"old"}}`)
	if err := os.WriteFile(filepath.Join(p, "profile.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	acct := "5a3c9e1f0b7d24680000000000000001"
	slot := filepath.Join(p, "saves", "save", acct, "slot_00")
	if err := os.MkdirAll(slot, 0700); err != nil {
		t.Fatal(err)
	}
	orig := []byte("original progress")
	if err := os.WriteFile(filepath.Join(slot, "progress.sav"), orig, 0600); err != nil {
		t.Fatal(err)
	}
	var pic bytes.Buffer
	pic.WriteString("KokiriForest_Child\x00")
	if err := jpeg.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 20, 12)), nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(slot, "caption.sav"), pic.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(p, "saves", "save-work", acct, "slot_01")
	if err := os.MkdirAll(work, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "progress.sav"), []byte("uncommitted"), 0600); err != nil {
		t.Fatal(err)
	}
	rows, err := listSaveSlots(e)
	if err != nil || len(rows) != 1 || rows[0].Picture == nil || rows[0].Scene != "KokiriForest_Child" {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
	if err := renameSavedGame(e, &rows[0], "Before forest temple"); err != nil {
		t.Fatal(err)
	}
	rows, err = listSaveSlots(e)
	if err != nil || rows[0].Name != "Before forest temple" {
		t.Fatal(rows, err)
	}
	q, err := createSaveProfile(e, "Second adventure")
	if err != nil {
		t.Fatal(err)
	}
	if q.Profile.ID == e.Profile.ID || q.Profile.Directory == p {
		t.Fatal("not isolated")
	}
	if slots, err := listSaveSlots(q); err != nil || len(slots) != 0 {
		t.Fatal(slots, err)
	}
	fresh, err := os.ReadFile(filepath.Join(q.Profile.Directory, "profile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]json.RawMessage
	if json.Unmarshal(fresh, &m) != nil || string(m["mods"]) != "[]" || m["start_slot"] != nil || m["save_names"] != nil {
		t.Fatal(string(fresh))
	}
	if _, err := targetFor(q, func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if !needsBuilderVerification(q) {
		t.Fatal("new profile bypasses builder verification")
	}
	if err := renameSavedGame(q, nil, "Different name"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "save.zip")
	if err := exportSavedGame(e, &rows[0], dest); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(dest)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 2 {
		t.Fatal(len(z.File))
	}
	for _, f := range z.File {
		if f.Name != acct+"/slot_00/progress.sav" && f.Name != acct+"/slot_00/caption.sav" {
			t.Fatal(f.Name)
		}
	}
	if err := exportSavedGame(e, &rows[0], dest); err == nil {
		t.Fatal("overwrote export")
	}
	actual, _ := os.ReadFile(filepath.Join(slot, "progress.sav"))
	if !bytes.Equal(orig, actual) {
		t.Fatal("original save changed")
	}
	actual, _ = os.ReadFile(filepath.Join(p, "profile.json"))
	if !bytes.Equal(raw, actual) {
		t.Fatal("original profile changed")
	}
}
func TestSaveRejectLinkedPaths(t *testing.T) {
	e, _ := directFixture(t)
	p := e.Profile.Directory
	other := t.TempDir()
	if err := os.Symlink(other, filepath.Join(p, "saves")); err != nil {
		t.Skip(err)
	}
	if err := os.Mkdir(filepath.Join(other, "save"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := listSaveSlots(e); err == nil {
		t.Fatal("followed link")
	}
	if err := exportSavedGame(e, nil, filepath.Join(t.TempDir(), "save.zip")); err == nil {
		t.Fatal("exported link")
	}
}
func TestSaveOrderingAndMissingCaption(t *testing.T) {
	e, _ := directFixture(t)
	root := filepath.Join(e.Profile.Directory, "saves", "save", "5a3c9e1f0b7d24680000000000000001")
	for i, n := range []string{"slot_00", "slot_01"} {
		p := filepath.Join(root, n)
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(p, "progress.sav")
		if err := os.WriteFile(f, []byte("progress"), 0600); err != nil {
			t.Fatal(err)
		}
		d := time.Unix(int64(i)+100, 0)
		if err := os.Chtimes(f, d, d); err != nil {
			t.Fatal(err)
		}
	}
	r, err := listSaveSlots(e)
	if err != nil || len(r) != 2 || r[0].Slot != "slot_01" || r[0].Picture != nil {
		t.Fatal(r, err)
	}
}
