package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func cheatFixture(t *testing.T) string {
	t.Helper()
	s := t.TempDir()
	nightPut(t, filepath.Join(s, "cheats", cheatBuild[:16]+".txt"), "[Test]\n80000030\n20000000\n")
	return s
}
func TestRuntimeCheatLifecycle(t *testing.T) {
	e, d := directFixture(t)
	src := cheatFixture(t)
	mf := `{"id":"local/test-cheat","name":"Test Cheat","version":"1.2.3","game":{"builds":["` + cheatBuild + `"]},"permissions":["exefs"]}`
	nightPut(t, filepath.Join(src, "mod.json"), mf)
	listPath := filepath.Join(d.ProfileDir, "mods.json")
	original := `{"mods":[{"id":"local/other","enabled":false,"accepted":"existing-hash","permissions":{"x":true}}],"cheats":{"local/other/One":true},"trust":{"other":"keep"}}`
	nightPut(t, listPath, original)
	// No builder is required by this route.
	_ = os.Remove(filepath.Join(filepath.Dir(filepath.Dir(d.Dir)), "Longshot.exe"))
	if _, err := installRuntimeCheats(e, src, "trainer.zip", ""); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(d.ProfileDir, "mods", "test-cheat")
	b, _ := os.ReadFile(filepath.Join(dest, "mod.json"))
	if string(b) != mf {
		t.Fatal("manifest changed")
	}
	b, _ = os.ReadFile(listPath)
	if string(b) != original {
		t.Fatal("trust/list changed on install")
	}
	if exists(changeMarker(e)) {
		t.Fatal("unexpected rebuild marker")
	}
	if !strings.Contains(strings.Join(gameEnv(nil, d), "\n"), "HOS_MODS="+filepath.Dir(dest)) {
		t.Fatal("wrong runtime mod root")
	}
	if _, err := installRuntimeCheats(e, src, "trainer.zip", ""); err == nil {
		t.Fatal("duplicate accepted")
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || ms[0].Kind != runtimeCheatKind || !ms[0].Enabled || !ms[0].LocalFallback {
		t.Fatal(ms, err)
	}
	m := ms[0]
	if err = validateLocalCheats(e, m); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"disable", "enable"} {
		if err = localContentAction(e, m, op); err != nil {
			t.Fatal(err)
		}
		ms, err = managedMods(e)
		if err != nil || ms[0].Enabled != (op == "enable") {
			t.Fatal(ms, err)
		}
		b, _ = os.ReadFile(listPath)
		for _, s := range []string{"existing-hash", "permissions", "local/other/One", "trust", "keep"} {
			if !bytes.Contains(b, []byte(s)) {
				t.Fatal("lost " + s)
			}
		}
	}
	if err = localContentAction(e, m, "remove"); err != nil {
		t.Fatal(err)
	}
	if exists(dest) || exists(changeMarker(e)) {
		t.Fatal("remove failed or rebuild marker created")
	}
}
func TestRuntimeCheatRejectsUnsupported(t *testing.T) {
	for _, tc := range []struct{ name, path, data string }{
		{"wrong build", "cheats/0000000000000000.txt", "[Other]\n20000000\n"},
		{"patch", "exefs/test.ips", "patch"}, {"script", "run.ps1", "bad"}, {"manifest runtime", "mod.json", `{"id":"local/cheat","runtime":"js"}`},
		{"native id", "mod.json", `{"id":"other/cheat"}`}, {"wrong game", "mod.json", `{"id":"local/cheat","game":{"builds":["bad"]}}`},
		{"trust field", "mod.json", `{"id":"local/cheat","accepted":"fake"}`}, {"permission", "mod.json", `{"id":"local/cheat","permissions":["net:*"]}`},
		{"master", "cheats/" + cheatBuild[:16] + ".txt", "{Master}\n20000000\n"}, {"bad format", "cheats/" + cheatBuild[:16] + ".txt", "[Test]\ninvalid\n"},
		{"mixed romfs", "romfs/file.zs", "data"}, {"fake receipt", runtimeCheatMarker, "1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := directFixture(t)
			src := cheatFixture(t)
			nightPut(t, filepath.Join(src, filepath.FromSlash(tc.path)), tc.data)
			if _, err := installRuntimeCheats(e, src, "cheat.zip", ""); err == nil {
				t.Fatal("unsupported accepted")
			}
			if exists(changeMarker(e)) || exists(e.Profile.ModsDirectory) {
				t.Fatal("changed profile")
			}
		})
	}
}
func TestRuntimeCheatLegacyAndOldVersion(t *testing.T) {
	e, _ := directFixture(t)
	src := cheatFixture(t)
	e.Build.Version = "nightly-590-abcdef1"
	if _, err := installRuntimeCheats(e, src, "old.zip", ""); err == nil {
		t.Fatal("old build accepted")
	}
	e.Build.Version = "nightly-908-694ae582"
	if _, err := installRuntimeCheats(e, src, "new.zip", "v1.2.0"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(e.Profile.ModsDirectory, "new", "mod.json"))
	if !bytes.Contains(b, []byte(`"version": "1.2.0"`)) {
		t.Fatal(string(b))
	}
}
func TestRuntimeCheatActualTrainer(t *testing.T) {
	archive := os.Getenv("NMM_TRAINER_FIXTURE")
	if archive == "" {
		t.Skip("optional exact trainer archive not supplied")
	}
	e, _ := directFixture(t)
	p, cleanup, _, err := prepareVariantFor(archive, nil, "Longshot Nightly")
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	stage := t.TempDir()
	if err = unpackArchive(p, stage); err != nil {
		t.Fatal(err)
	}
	rr := modRoots(stage)
	if len(rr) != 1 {
		t.Fatal(rr)
	}
	if _, err = installRuntimeCheats(e, rr[0], filepath.Base(p), ""); err != nil {
		t.Fatal(err)
	}
	ms, err := managedMods(e)
	if err != nil || len(ms) != 1 || ms[0].Name != "NoMerciMods Trainer" || ms[0].Version != "0.1.2" || ms[0].Kind != runtimeCheatKind {
		t.Fatal(ms, err)
	}
	for _, f := range []string{"mod.json", "README.txt", filepath.Join("cheats", cheatBuild[:16]+".txt")} {
		a, err := os.ReadFile(filepath.Join(rr[0], f))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(e.Profile.ModsDirectory, ms[0].Rel, f))
		if err != nil || !bytes.Equal(a, b) {
			t.Fatal(f, err)
		}
	}
	if exists(changeMarker(e)) {
		t.Fatal("rebuild marked")
	}
}
