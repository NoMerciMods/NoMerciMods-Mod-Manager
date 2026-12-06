package main

import (
	"path/filepath"
	"testing"
)

func TestSettingsOneChoicePerPhysicalInstallation(t *testing.T) {
	r := t.TempDir()
	d1 := nightFixture(t, r, "one", "nightly-908-694ae582")
	d2 := nightFixture(t, r, "two", "3.2.0")
	nightPut(t, filepath.Join(r, "profiles", "default", "profile.json"), `{"name":"Original Game"}`)
	nightPut(t, filepath.Join(r, "profiles", "p-12345678", "profile.json"), `{"name":"New Game"}`)
	es := entries(detect([]string{r}, accept))
	if len(es) != 4 {
		t.Fatalf("expected logical entries, got %d", len(es))
	}
	out := installationEntries(es)
	if len(out) != 2 {
		t.Fatalf("expected two installations, got %d", len(out))
	}
	found := map[string]bool{}
	for _, e := range out {
		if e.Profile == nil || e.Profile.ID != "default" {
			t.Fatalf("not physical profile: %+v", e)
		}
		if e.Build.Label != "Longshot "+e.Build.Version {
			t.Fatalf("unexpected label: %s", e.Build.Label)
		}
		found[e.Build.Directory] = true
	}
	if !found[d1] || !found[d2] {
		t.Fatal("lost a distinct build sharing the data root")
	}
}
func TestSettingsHidesProfileSpecificBuilds(t *testing.T) {
	r := t.TempDir()
	d := nightFixture(t, r, "one", "nightly-908-694ae582")
	nightPut(t, filepath.Join(r, "profiles", "default", "profile.json"), `{"name":"Original Game"}`)
	nightPut(t, filepath.Join(r, "profiles", "p-12345678", "profile.json"), `{"name":"New Game"}`)
	b := detect([]string{r}, accept)[0]
	other := b
	other.Directory = filepath.Join(filepath.Dir(d), "p-12345678")
	other.Executable = filepath.Join(other.Directory, "longshot.exe")
	es := entries([]Build{other, b})
	out := installationEntries(es)
	if len(out) != 1 || out[0].Build.Directory != d || out[0].Profile == nil || out[0].Profile.ID != "default" {
		t.Fatalf("wrong physical build: %+v", out)
	}
	only := installationEntries(entries([]Build{other}))
	if len(only) != 1 || only[0].Profile != nil {
		t.Fatal("offered non-default build as launchable")
	}
}
func TestSettingsKeepsSeparateInstallationsWithSameVersion(t *testing.T) {
	r1, r2 := t.TempDir(), t.TempDir()
	for _, r := range []string{r1, r2} {
		nightFixture(t, r, "one", "3.2.0")
		nightPut(t, filepath.Join(r, "profiles", "default", "profile.json"), `{"name":"Original Game"}`)
	}
	out := installationEntries(entries(detect([]string{r1, r2}, accept)))
	if len(out) != 2 || out[0].Build.Label == out[1].Build.Label {
		t.Fatalf("merged distinct installations: %+v", out)
	}
}
