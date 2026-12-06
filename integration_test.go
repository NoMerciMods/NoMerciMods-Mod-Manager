package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestManagedSelectionAndMods(t *testing.T) {
	e, _ := directFixture(t)
	p := e.Profile.Directory
	nightPut(t, filepath.Join(p, "mods", "local~nomercimods_ocarina_autoplayer", "mod.json"), `{"id":"local/nomercimods_ocarina_autoplayer","name":"Ocarina Autoplayer"}`)
	nightPut(t, filepath.Join(p, "mods", "local~nomercimods_ocarina_autoplayer", "romfs", "Mals", "text.zs"), "text")
	nightPut(t, filepath.Join(p, "mods.json"), `{"mods":[{"id":"local/nomercimods_ocarina_autoplayer","enabled":true}]}`)
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || !ms[0].Enabled || ms[0].Name != "Ocarina Autoplayer" {
		t.Fatal(ms, err)
	}
	if managedTarget(e).Mods != e.Profile.ModsDirectory {
		t.Fatal("wrong target")
	}
	if managedModID(e, ms[0]) != "local/nomercimods_ocarina_autoplayer" {
		t.Fatal("wrong id")
	}
}
func TestCodeChangeMarker(t *testing.T) {
	e, _ := directFixture(t)
	if codeChangePending(e) {
		t.Fatal("unexpected pending")
	}
	if err := markCodeChange(e); err != nil {
		t.Fatal(err)
	}
	if !codeChangePending(e) {
		t.Fatal("missing warning")
	}
	n := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(e.Build.Directory, "longshot_build.json"), n, n); err != nil {
		t.Fatal(err)
	}
	if codeChangePending(e) {
		t.Fatal("fresh build still pending")
	}
}
