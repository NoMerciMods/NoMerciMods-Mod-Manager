package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func autoplayerFixture(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	nightPut(t, filepath.Join(d, "mod.json"), `{"id":"local/nomercimods_ocarina_autoplayer","name":"Ocarina Autoplayer","version":"1.0.0","game":{"builds":["`+cheatBuild+`"]},"permissions":["exefs","romfs.provide"]}`)
	nightPut(t, filepath.Join(d, "exefs", cheatBuild+".ips"), "IPS32\x00\x00\x00\x01\x00\x01\x01EEOF")
	nightPut(t, filepath.Join(d, "romfs", "Mals", "test.zs"), "test resource")
	nightPut(t, filepath.Join(d, "romfs", "Pack", "test.zs"), "test resource 2")
	return d
}
func TestAutoplayerDirectLifecycle(t *testing.T) {
	e, d := directFixture(t)
	src := autoplayerFixture(t)
	lp := filepath.Join(d.ProfileDir, "mods.json")
	original := `{"mods":[{"id":"local/other","enabled":true,"permissions":["romfs.provide"],"opaque":42},{"id":"local/nomercimods_ocarina_autoplayer","enabled":false,"granted":["exefs"],"accepted":"old"}],"cheats":{"other":true},"trust":{"other":"keep"}}`
	nightPut(t, lp, original)
	exe, _ := os.ReadFile(d.Exe)
	if !autoplayerPatchManifest(src) {
		t.Fatal("wrong route")
	}
	want, err := inspectAutoplayerPatch(src)
	if err != nil {
		t.Fatal(err)
	}
	for cycle := 0; cycle < 3; cycle++ {
		if err = stageAutoplayerPatch(e, src); err != nil {
			t.Fatal(err)
		}
		if err = stageAutoplayerPatch(e, src); err == nil {
			t.Fatal("duplicate accepted")
		}
		dest := filepath.Join(e.Profile.ModsDirectory, autoplayerFolder)
		got, err := inspectAutoplayerPatch(dest)
		if err != nil {
			t.Fatal(err)
		}
		for f, b := range want {
			if !bytes.Equal(b, got[f]) {
				t.Fatal("payload changed", f)
			}
		}
		ms, err := managedMods(e)
		if err != nil || len(ms) != 1 || !ms[0].Enabled || ms[0].NativeID != autoplayerID {
			t.Fatal(ms, err)
		}
		m := ms[0]
		for _, op := range []string{"disable", "enable"} {
			if err = autoplayerPatchAction(e, m, op); err != nil {
				t.Fatal(err)
			}
			ms, err = managedMods(e)
			if err != nil || ms[0].Enabled != (op == "enable") {
				t.Fatal(ms, err)
			}
		}
		if err = autoplayerPatchAction(e, m, "remove"); err != nil {
			t.Fatal(err)
		}
		if exists(dest) {
			t.Fatal("still installed")
		}
		b, _ := os.ReadFile(lp)
		var l struct {
			Mods  []map[string]json.RawMessage
			Trust map[string]string
		}
		if json.Unmarshal(b, &l) != nil || len(l.Mods) != 3 || l.Trust["other"] != "keep" {
			t.Fatal(string(b))
		}
		if string(l.Mods[0]["id"]) != `"local/other"` || string(l.Mods[0]["opaque"]) != "42" || string(l.Mods[1]["accepted"]) != `"old"` || string(l.Mods[1]["enabled"]) != "false" || string(l.Mods[2]["enabled"]) != "false" {
			t.Fatal(string(b))
		}
		if !needsBuilderVerification(e) {
			t.Fatal("missing code marker")
		}
	}
	after, _ := os.ReadFile(d.Exe)
	if !bytes.Equal(exe, after) {
		t.Fatal("executable changed")
	}
}
func TestAutoplayerFreshRegistration(t *testing.T) {
	e, d := directFixture(t)
	if err := stageAutoplayerPatch(e, autoplayerFixture(t)); err != nil {
		t.Fatal(err)
	}
	l, err := readList(Target{Platform: "Longshot Nightly", Root: d.ProfileDir, Mods: e.Profile.ModsDirectory})
	if err != nil || len(l.Items) != 1 || string(l.Items[0]["id"]) != `"local/local~nomercimods_ocarina_autoplayer"` || string(l.Items[0]["enabled"]) != "true" {
		t.Fatal(l, err)
	}
}
func TestAutoplayerRejectsUnsafe(t *testing.T) {
	for _, tc := range []struct{ path, data string }{
		{"exefs/" + cheatBuild + ".ips", "invalid"}, {"exefs/subsdk9", "binary"}, {"exefs/wrong.ips", "IPS32"}, {"romfs/script.exe", "bad"}, {"mod.json", `{"id":"local/nomercimods_ocarina_autoplayer","permissions":["net:*"]}`}, {"mod.json", `{"id":"local/nomercimods_ocarina_autoplayer","game":{"builds":["wrong"]}}`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			e, _ := directFixture(t)
			src := autoplayerFixture(t)
			nightPut(t, filepath.Join(src, filepath.FromSlash(tc.path)), tc.data)
			if err := stageAutoplayerPatch(e, src); err == nil {
				t.Fatal("accepted")
			}
			if exists(changeMarker(e)) || exists(e.Profile.ModsDirectory) {
				t.Fatal("changed profile")
			}
		})
	}
}
func TestAutoplayerRejectsBadListAndOldBuild(t *testing.T) {
	e, d := directFixture(t)
	src := autoplayerFixture(t)
	lp := filepath.Join(d.ProfileDir, "mods.json")
	nightPut(t, lp, "bad")
	if err := stageAutoplayerPatch(e, src); err == nil {
		t.Fatal("accepted malformed list")
	}
	if exists(changeMarker(e)) || exists(e.Profile.ModsDirectory) {
		t.Fatal("changed profile")
	}
	os.Remove(lp)
	e.Build.Version = "nightly-590-abcdef1"
	if err := stageAutoplayerPatch(e, src); err == nil {
		t.Fatal("accepted old build")
	}
}
func TestAutoplayerClassicIPS(t *testing.T) {
	if !validAutoplayerIPS([]byte("PATCH\x00\x00\x01\x00\x01\x01EOF")) {
		t.Fatal("valid IPS rejected")
	}
	if validAutoplayerIPS([]byte("PATCHEOF")) {
		t.Fatal("empty IPS accepted")
	}
}
