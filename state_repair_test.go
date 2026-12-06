package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAutoplayerPatchStateFallback(t *testing.T) {
	e, _ := directFixture(t)
	root := filepath.Join(e.Profile.ModsDirectory, "local~nomercimods_ocarina_autoplayer")
	nightPut(t, filepath.Join(root, "mod.json"), `{"id":"local/nomercimods_ocarina_autoplayer","name":"Ocarina Autoplayer"}`)
	nightPut(t, filepath.Join(root, "exefs", "patch.ips"), "PATCH")
	nightPut(t, filepath.Join(root, "romfs", "Mals", "text.zs"), "text")
	path := filepath.Join(e.Profile.Directory, "mods.json")
	nightPut(t, path, `{"mods":[{"id":"local/nomercimods_ocarina_autoplayer","enabled":true,"custom":7},{"id":"local/other","enabled":true}],"unknown":"keep"}`)
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || !ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if err = patchStateFallback(e, ms[0], "disable"); err != nil {
		t.Fatal(err)
	}
	ms, err = managedMods(e)
	if err != nil || ms[0].Enabled || !codeChangePending(e) {
		t.Fatal(ms, err)
	}
	b, _ := os.ReadFile(path)
	if !strings.Contains(string(b), `"local/local~nomercimods_ocarina_autoplayer"`) || !strings.Contains(string(b), `"custom": 7`) || !strings.Contains(string(b), `"unknown": "keep"`) {
		t.Fatal(string(b))
	}
	if err = patchStateFallback(e, ms[0], "enable"); err != nil {
		t.Fatal(err)
	}
	ms, err = managedMods(e)
	if err != nil || !ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if b, err = os.ReadFile(filepath.Join(root, "exefs", "patch.ips")); err != nil || string(b) != "PATCH" {
		t.Fatal("patch modified")
	}
}
func TestPatchStateRejectsModules(t *testing.T) {
	e, _ := directFixture(t)
	root := filepath.Join(e.Profile.ModsDirectory, "code")
	nightPut(t, filepath.Join(root, "mod.json"), `{"id":"local/code"}`)
	nightPut(t, filepath.Join(root, "exefs", "subsdk9"), "code")
	ms, _ := managedMods(e)
	if err := patchStateFallback(e, ms[0], "enable"); err == nil || exists(filepath.Join(e.Profile.Directory, "mods.json")) || codeChangePending(e) {
		t.Fatal("unsupported code changed")
	}
}
func TestRebuildProtocol(t *testing.T) {
	_, d := directFixture(t)
	for _, p := range []int{1, 2, 3} {
		for _, cur := range []bool{true, false} {
			raw, _ := json.Marshal(map[string]any{"type": "info", "protocol": p, "profile": map[string]any{"dir": d.ProfileDir, "exists": true}, "build": map[string]any{"up_to_date": cur}})
			got, up, err := rebuildInfo(raw, d.ProfileDir)
			if p == 3 {
				if err == nil {
					t.Fatal("accepted unknown protocol")
				}
				continue
			}
			if err != nil || got != p || up != cur {
				t.Fatal(got, up, err)
			}
			op := "update"
			if p == 2 {
				op = "build"
			}
			if !reflect.DeepEqual(rebuildArgs(p, d.ProfileDir), []string{op, "--profile", d.ProfileDir, "--output", "json"}) {
				t.Fatal("wrong args")
			}
			if _, _, err = rebuildInfo(raw, filepath.Join(d.ProfileDir, "wrong")); err == nil {
				t.Fatal("wrong profile accepted")
			}
		}
	}
}
