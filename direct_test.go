package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func directFixture(t *testing.T) (entry, directTarget) {
	r := t.TempDir()
	d := nightFixture(t, r, "c626f8683dfe4a79", "nightly-908-694ae582")
	p := filepath.Join(r, "profiles", "default")
	nightPut(t, filepath.Join(p, "profile.json"), `{"name":"Default"}`)
	return entries(detect([]string{r}, accept))[0], directTarget{filepath.Join(d, "longshot.exe"), d, "default", p}
}
func TestDirectNoLauncherMetadata(t *testing.T) {
	e, want := directFixture(t)
	got, err := targetFor(e, accept)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
}
func TestDirectIgnoresMalformedLauncherMetadata(t *testing.T) {
	e, want := directFixture(t)
	nightPut(t, filepath.Join(filepath.Dir(filepath.Dir(want.Dir)), "launcher-instance.json"), "not json")
	got, err := targetFor(e, accept)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
}
func TestDirectMissingGame(t *testing.T) {
	e, want := directFixture(t)
	os.Remove(want.Exe)
	if _, err := targetFor(e, accept); err == nil {
		t.Fatal("accepted missing game")
	}
}
func TestDirectWrongGame(t *testing.T) {
	e, want := directFixture(t)
	e.Build.Executable = filepath.Join(filepath.Dir(filepath.Dir(want.Dir)), "Longshot.exe")
	if _, err := targetFor(e, accept); err == nil {
		t.Fatal("accepted builder")
	}
}
func TestDirectWrongProfile(t *testing.T) {
	e, _ := directFixture(t)
	e.Profile.Directory = t.TempDir()
	if _, err := targetFor(e, accept); err == nil {
		t.Fatal("accepted wrong profile")
	}
}
func TestDirectNoProfile(t *testing.T) {
	e, _ := directFixture(t)
	e.Profile = nil
	if _, err := targetFor(e, accept); err == nil {
		t.Fatal("accepted missing profile")
	}
}
func TestDirectBadID(t *testing.T) {
	e, _ := directFixture(t)
	e.Profile.ID = "../default"
	if _, err := targetFor(e, accept); err == nil {
		t.Fatal("accepted traversal")
	}
}
func TestDirectCorruptProfile(t *testing.T) {
	e, want := directFixture(t)
	nightPut(t, filepath.Join(want.ProfileDir, "profile.json"), "invalid")
	if _, err := targetFor(e, accept); err == nil {
		t.Fatal("accepted invalid profile")
	}
}
func TestDirectMissingAssets(t *testing.T) {
	e, want := directFixture(t)
	os.Remove(filepath.Join(want.Dir, "data", "image.bin"))
	if _, err := targetFor(e, accept); err == nil {
		t.Fatal("accepted missing assets")
	}
}
func TestDirectOtherProfile(t *testing.T) {
	e, want := directFixture(t)
	p := filepath.Join(e.Build.DataRoot, "profiles", "p-1234abcd")
	nightPut(t, filepath.Join(p, "profile.json"), `{}`)
	e.Profile = &Profile{ID: "p-1234abcd", Directory: p}
	want.ProfileID = e.Profile.ID
	want.ProfileDir = p
	got, err := targetFor(e, accept)
	if err != nil || got != want {
		t.Fatal(got, err)
	}
}
func TestGameEnv(t *testing.T) {
	_, target := directFixture(t)
	in := []string{"Path=abc", "SystemRoot=C:\\Windows", "longshot_profile=wrong", "LONGSHOT_NO_UPDATE_CHECK=0", "RX_DEBUG=1", "A64_X=1", "HOS_SAVE_DIR=wrong", "hos_mods=wrong", "HOS_MODS=also-wrong", "LONGSHOT_SANDBOX=0", "Other=a=b"}
	got := gameEnv(in, target)
	want := []string{"Path=abc", "SystemRoot=C:\\Windows", "Other=a=b", "LONGSHOT_PROFILE=" + target.ProfileDir, "HOS_MODS=" + filepath.Join(target.ProfileDir, "mods"), "LONGSHOT_NO_UPDATE_CHECK=1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	if in[2] != "longshot_profile=wrong" {
		t.Fatal("input modified")
	}
}

func TestGameEnvAlternateProfile(t *testing.T) {
	e, _ := directFixture(t)
	p := filepath.Join(e.Build.DataRoot, "profiles", "p-1234abcd")
	nightPut(t, filepath.Join(p, "profile.json"), `{}`)
	e.Profile = &Profile{ID: "p-1234abcd", Directory: p}
	target, err := targetFor(e, accept)
	if err != nil {
		t.Fatal(err)
	}
	got := gameEnv([]string{"HOS_MODS=wrong"}, target)
	want := []string{"LONGSHOT_PROFILE=" + p, "HOS_MODS=" + filepath.Join(p, "mods"), "LONGSHOT_NO_UPDATE_CHECK=1"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	if _, err := os.Stat(filepath.Join(p, "mods")); !os.IsNotExist(err) {
		t.Fatal("launch environment must not create or change mod folders", err)
	}
}
