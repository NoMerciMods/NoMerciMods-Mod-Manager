package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeleteSaveIsolationAndMirror(t *testing.T) {
	e, _ := directFixture(t)
	acct := "5a3c9e1f0b7d24680000000000000001"
	root := filepath.Join(e.Profile.Directory, "saves")
	a := filepath.Join(root, "save", acct, "slot_00")
	b := filepath.Join(root, "save", acct, "slot_01")
	mirror := filepath.Join(root, "save.work", acct, "slot_00")
	nightPut(t, filepath.Join(a, "progress.sav"), "target")
	nightPut(t, filepath.Join(b, "progress.sav"), "other")
	nightPut(t, filepath.Join(mirror, "progress.sav"), "different")
	rows, err := listSaveSlots(e)
	if err != nil {
		t.Fatal(err)
	}
	var s saveSlot
	for _, r := range rows {
		if r.Slot == "slot_00" {
			s = r
		}
	}
	if err = deleteSavedSlot(e, s); err == nil || !exists(a) || !exists(mirror) {
		t.Fatal("divergent mirror accepted", err)
	}
	nightPut(t, filepath.Join(mirror, "progress.sav"), "target")
	bad := s
	bad.Dir = b
	if err = deleteSavedSlot(e, bad); err == nil {
		t.Fatal("wrong path accepted")
	}
	bad = s
	bad.ProgressSize++
	if err = deleteSavedSlot(e, bad); err == nil {
		t.Fatal("stale accepted")
	}
	if err = renameSavedGame(e, &s, "test alias"); err != nil {
		t.Fatal(err)
	}
	if err = deleteSavedSlot(e, s); err != nil {
		t.Fatal(err)
	}
	if exists(a) || exists(mirror) || !exists(b) {
		t.Fatal("deletion not isolated")
	}
	got, _ := os.ReadFile(filepath.Join(b, "progress.sav"))
	if string(got) != "other" {
		t.Fatal("other slot changed")
	}
	aliases, err := saveAliases(e.Profile.Directory)
	if err != nil || len(aliases) != 0 {
		t.Fatal(aliases, err)
	}
}
func TestResetOnlyCurrentModeAndBinding(t *testing.T) {
	raw := []byte("layout_preset=3\npad_a=3\npad_x=1\nkey_a=83\nkey_move_up=87\nother=keep\n")
	c, err := parseControllerConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	n := c
	n.resetBinding(0, true)
	b, err := renderControllerConfig(raw, n)
	if err != nil || strings.Contains(string(b), "key_a=") || !strings.Contains(string(b), "pad_a=3") || !strings.Contains(string(b), "key_move_up=87") {
		t.Fatal(string(b), err)
	}
	n = c
	n.resetMode(true)
	b, err = renderControllerConfig(raw, n)
	if err != nil || strings.Contains(string(b), "key_") || !strings.Contains(string(b), "pad_x=1") {
		t.Fatal(string(b), err)
	}
	n = c
	n.resetBinding(0, false)
	b, err = renderControllerConfig(raw, n)
	if err != nil || !strings.Contains(string(b), "pad_a=1") || !strings.Contains(string(b), "pad_x=1") || !strings.Contains(string(b), "key_a=83") {
		t.Fatal(string(b), err)
	}
	n = c
	n.resetMode(false)
	b, err = renderControllerConfig(raw, n)
	if err != nil || strings.Contains(string(b), "pad_") || !strings.Contains(string(b), "key_a=83") {
		t.Fatal(string(b), err)
	}
}
