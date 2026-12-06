package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestMissingModTooling(t *testing.T) {
	if !missingModTooling(125, []byte("error: mod tooling not built in to this builder")) {
		t.Fatal("missing fallback")
	}
	if missingModTooling(1, []byte("mod tooling not built in to this builder")) || missingModTooling(125, []byte("permission denied")) {
		t.Fatal("incorrect fallback")
	}
}
func TestLocalRomFSFallback(t *testing.T) {
	e, _ := directFixture(t)
	p := e.Profile.Directory
	root := e.Profile.ModsDirectory
	list := []byte(`{"mods":[{"id":"local/other","enabled":false}],"other":42}`)
	nightPut(t, filepath.Join(p, "mods.json"), string(list))
	nightPut(t, filepath.Join(root, "other", "mod.json"), `{"id":"local/other","name":"Other"}`)
	nightPut(t, filepath.Join(root, "other", "romfs", "old.zs"), "old")
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "Pack", "enemy.zs"), "test")
	if _, err := installLocalRomFS(e, src, "no-hand-holding-enemies-v110.zip"); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "no-hand-holding-enemies-v110")
	raw, err := os.ReadFile(filepath.Join(dest, "mod.json"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := parseManifest(raw)
	if err != nil || m.ID != "local/no-hand-holding-enemies-v110" {
		t.Fatal(m, err)
	}
	b, _ := os.ReadFile(filepath.Join(dest, "romfs", "Pack", "enemy.zs"))
	if string(b) != "test" {
		t.Fatal("payload lost")
	}
	b, _ = os.ReadFile(filepath.Join(p, "mods.json"))
	if !bytes.Equal(b, list) {
		t.Fatal("list changed")
	}
	if _, err = installLocalRomFS(e, src, "no-hand-holding-enemies-v110.zip"); err == nil {
		t.Fatal("duplicate accepted")
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 2 {
		t.Fatal(ms, err)
	}
	if codeChangePending(e) {
		t.Fatal("RomFS import marked for rebuild")
	}
}
func TestLocalRomFSRejectsCode(t *testing.T) {
	for _, f := range []string{"exefs/test.ips", "cheats/test.txt", "mod.json", "romfs/a.dll", "dist/main.js"} {
		t.Run(f, func(t *testing.T) {
			e, _ := directFixture(t)
			src := t.TempDir()
			nightPut(t, filepath.Join(src, "romfs", "data.zs"), "x")
			nightPut(t, filepath.Join(src, filepath.FromSlash(f)), "x")
			if _, err := installLocalRomFS(e, src, "test.zip"); err == nil {
				t.Fatal("code accepted")
			}
		})
	}
}
func TestLocalRomFSWrongProfile(t *testing.T) {
	e, _ := directFixture(t)
	e.Profile.ModsDirectory = t.TempDir()
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "test.zs"), "x")
	if _, err := installLocalRomFS(e, src, "test.zip"); err == nil {
		t.Fatal("wrong path accepted")
	}
}
func TestFallbackActions(t *testing.T) {
	e, _ := directFixture(t)
	src := t.TempDir()
	nightPut(t, filepath.Join(src, "romfs", "x.zs"), "x")
	if _, err := installLocalRomFS(e, src, "plain.zip"); err != nil {
		t.Fatal(err)
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 {
		t.Fatal(ms, err)
	}
	m := ms[0]
	if err := localRomFSAction(e, m, "disable"); err != nil {
		t.Fatal(err)
	}
	ms, err = managedMods(e)
	if err != nil || ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if err := localRomFSAction(e, m, "enable"); err != nil {
		t.Fatal(err)
	}
	ms, err = managedMods(e)
	if err != nil || !ms[0].Enabled {
		t.Fatal(ms, err)
	}
	if err := localRomFSAction(e, m, "remove"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(e.Profile.ModsDirectory, m.Rel)) {
		t.Fatal("not removed")
	}
}
